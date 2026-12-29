param([ValidateSet('start','start-bots','status','stop')][string]$Action)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
Set-Location $root
$dir = "$root\.scratch\stack"
$bin = "$root\.scratch\bin"
New-Item -ItemType Directory -Force $dir | Out-Null
$env:GIN_MODE = 'release'
$env:EXCHANGE_INTERNAL_TRADING = '1'
$services = 'member','account','exchange_api','market','matching','social','settlement','simulation'
$bots = @{
    eth = '-symbol ETH/USDT -maker 4 -taker 5 -price 3000 -amount 5 -test-pair acc29eth'
    sol = '-symbol SOL/USDT -maker 6 -taker 7 -price 150 -amount 50 -test-pair acc29sol'
}
$names = @('web') + $services + @('kafka','redis')
$redis = 'D:\Code\redis'

function Get-ManagedProcess($name) {
    if (!(Test-Path "$dir\$name.json")) { return }
    $r = Get-Content "$dir\$name.json" -Raw | ConvertFrom-Json
    $p = Get-Process -Id $r.id -ErrorAction SilentlyContinue
    if ($p -and $p.Path -eq $r.path -and $p.StartTime.ToFileTimeUtc().ToString() -eq $r.time) { $p }
}

function Start-Component($name,$exe,$arguments='',$cwd=$root) {
    $opts = @{
        FilePath=$exe; WorkingDirectory=$cwd; WindowStyle='Hidden'; PassThru=$true
        RedirectStandardError="$dir\$name.err"; RedirectStandardOutput="$dir\$name.log"
    }
    if ($arguments) { $opts.ArgumentList = $arguments }
    $p = Start-Process @opts
    @{id=$p.Id; path=$p.Path; time=$p.StartTime.ToFileTimeUtc().ToString()} |
        ConvertTo-Json | Set-Content "$dir\$name.json"
}

function Test-Port($port) {
    [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port -contains $port
}

function Wait-Component($name,$port,$url='') {
    for ($i=0; $i -lt 120; $i++) {
        if (!(Get-ManagedProcess $name)) { throw "$name exited. See $dir\$name.err" }
        if ($url) {
            try { Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 $url | Out-Null; return } catch {}
        } elseif (Test-Port $port) { return }
        Start-Sleep -Milliseconds 500
    }
    throw "$name timeout on $port"
}

function Stop-Component($name) {
    $p = Get-ManagedProcess $name
    if (!$p) { return }
    if ($name -eq 'redis') { & "$redis\redis-cli.exe" -p 9876 shutdown save }
    else { Stop-Process -InputObject $p }
    if (!$p.WaitForExit(10000)) { throw "$name did not exit" }
}

function Stop-Stack {
    foreach ($name in $bots.Keys) { Stop-Component $name }
    foreach ($name in $bots.Keys) {
        if (Test-Path "$dir\$name.json") {
            $params = $bots[$name].Split(' ')
            & "$bin\tradebot.exe" -cancel-only @params
            if ($LASTEXITCODE) { throw "Check $name orders before stopping settlement" }
            Remove-Item -LiteralPath "$dir\$name.json"
        }
    }
    foreach ($name in $names) {
        Stop-Component $name
        if (Test-Path "$dir\$name.json") { Remove-Item -LiteralPath "$dir\$name.json" }
    }
    Write-Host 'Local stack stopped'
}

if ($Action -eq 'stop') { Stop-Stack; return }
foreach ($name in $names + @('eth','sol')) {
    $p = Get-ManagedProcess $name
    if ($Action -eq 'status') {
        if ($p) { Write-Host "$name running PID $($p.Id)" } else { Write-Host "$name unmanaged or stopped" }
    } elseif (Test-Path "$dir\$name.json") { throw 'Run make stop before starting a new stack' }
}
if ($Action -eq 'status') { return }
foreach ($port in 5432,27017) { if (!(Test-Port $port)) { throw "PostgreSQL or MongoDB missing on $port" } }
foreach ($port in @(4173) + (6001..6007)) { if (Test-Port $port) { throw "Port $port is busy" } }
try {
    if (!(Test-Port 9876)) {
        Start-Component redis "$redis\redis-server.exe" 'redis.windows.conf --bind 127.0.0.1 --port 9876' $redis
        Wait-Component redis 9876
    }
    if (!(Test-Port 9092)) {
        Start-Component kafka java '-Xmx1G -cp "libs/*" kafka.Kafka config/server.properties --override listeners=PLAINTEXT://127.0.0.1:9092,CONTROLLER://127.0.0.1:9093' 'D:\Code\kafka'
        Wait-Component kafka 9092
    }
    foreach ($name in $services) { Start-Component $name "$bin\$name.exe" }
    foreach ($port in 6001..6007) { Wait-Component $services[($port-6001)] $port "http://127.0.0.1:$port/health" }
    Start-Component web node 'node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 4173 --strictPort' "$root\exchange-web"
    Wait-Component web 4173 'http://127.0.0.1:4173/api/v1/market/instruments'
    if ($Action -eq 'start-bots') {
        foreach ($name in $bots.Keys) { Start-Component $name "$bin\tradebot.exe" $bots[$name] }
    }
    Start-Sleep 1
    foreach ($name in $names + @('eth','sol')) {
        if ((Test-Path "$dir\$name.json") -and !(Get-ManagedProcess $name)) { throw "Check $dir\$name.err" }
    }
    Write-Host "http://127.0.0.1:4173  Logs: $dir"
} catch {
    Write-Warning $_
    Stop-Stack
    throw
}
