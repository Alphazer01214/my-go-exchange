param([ValidateSet('start','start-test','start-bots','status','stop')][string]$Action)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
Set-Location $root
$dir = "$root\.local\stack"
$bin = "$root\dist"
New-Item -ItemType Directory -Force $dir | Out-Null
$env:GIN_MODE = 'release'
$env:EXCHANGE_INTERNAL_TRADING = '1'
$services = 'member','account','exchange_api','market','matching','social','settlement','simulation','admin'
$bots = @{ tradebot = '-mode run' }
if ($Action -eq 'start-bots' -or $Action -eq 'start-test') {
    $env:EXCHANGE_LOCAL_LOW_LATENCY = '1'
}
$names = @('web','admin-web') + $services + @('kafka','redis')
$redis = 'D:\Code\redis'

function Get-ManagedProcess($name) {
    if (!(Test-Path "$dir\$name.json")) { return }
    $r = Get-Content "$dir\$name.json" -Raw | ConvertFrom-Json
    $p = Get-Process -Id $r.id -ErrorAction SilentlyContinue
    # A 32-bit PowerShell cannot read Path for a 64-bit child. Check the
    # creation time as well as PID and name to guard against PID reuse.
    if (!$p -or !$p.StartTime -or $p.StartTime.ToFileTimeUtc().ToString() -ne $r.time) { return }
    if ($p.ProcessName -ne [IO.Path]::GetFileNameWithoutExtension($r.path)) { return }
    if ($p.Path -and $p.Path -ne $r.path) { return }
    $p
}

function Start-Component($name,$exe,$arguments='',$cwd=$root) {
    $opts = @{
        FilePath=(Get-Command $exe -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
        WorkingDirectory=$cwd; WindowStyle='Hidden'; PassThru=$true
        RedirectStandardError="$dir\$name.err"; RedirectStandardOutput="$dir\$name.log"
    }
    if ($arguments) { $opts.ArgumentList = $arguments }
    $p = Start-Process @opts
    try {
        if ($p.HasExited) { throw "$name exited ($($p.ExitCode)). See $dir\$name.err" }
        @{id=$p.Id; path=$opts.FilePath; time=$p.StartTime.ToFileTimeUtc().ToString()} |
            ConvertTo-Json | Set-Content -LiteralPath "$dir\$name.json"
    } catch {
        if (!$p.HasExited) { Stop-Process -InputObject $p }
        throw
    }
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

function Test-TradingStarted($name) {
    $log = "$dir\$name.err"
    if (Test-Path -LiteralPath $log) {
        return Select-String -LiteralPath $log -Quiet -Pattern 'starting [0-9]+ users ramp='
    }
    return $false
}

function Wait-Tradebot($name) {
    while ($true) {
        if (!(Get-ManagedProcess $name)) {
            $reason = Get-Content -LiteralPath "$dir\$name.err" -Tail 1
            throw "$name exited during initialization. $reason (see $dir\$name.err)"
        }
        if (Test-TradingStarted $name) { return }
        Start-Sleep -Milliseconds 500
    }
}

function Stop-Stack {
    foreach ($name in $bots.Keys) { Stop-Component $name }
    foreach ($name in $bots.Keys) {
        if (Test-Path "$dir\$name.json") {
            if (Test-TradingStarted $name) {
                & "$bin\tradebot.exe" -mode cancel
                if ($LASTEXITCODE) { throw "Check $name orders before stopping settlement" }
            }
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
foreach ($name in $names + @('tradebot')) {
    $p = Get-ManagedProcess $name
    if ($Action -eq 'status') {
        if ($p) { Write-Host "$name running PID $($p.Id)" } else { Write-Host "$name unmanaged or stopped" }
    } elseif (Test-Path "$dir\$name.json") { throw 'Run make stop before starting a new stack' }
}
if ($Action -eq 'status') { return }
$pgPort = if ($env:EXCHANGE_PG_PORT) { [int]$env:EXCHANGE_PG_PORT } else { 5432 }
foreach ($port in $pgPort,27017) { if (!(Test-Port $port)) { throw "PostgreSQL or MongoDB missing on $port" } }
foreach ($port in @(4173,4174,6009) + (6001..6007)) { if (Test-Port $port) { throw "Port $port is busy" } }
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
    Wait-Component admin 6009 'http://127.0.0.1:6009/health'
    Start-Component web node 'node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 4173 --strictPort' "$root\exchange-web"
    Wait-Component web 4173 'http://127.0.0.1:4173/api/v1/market/instruments'
    Start-Component admin-web node 'node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 4174 --strictPort' "$root\exchange-admin"
    Wait-Component admin-web 4174 'http://127.0.0.1:4174/'
    if ($Action -eq 'start-bots') {
        foreach ($name in $bots.Keys) {
            Start-Component $name "$bin\tradebot.exe" $bots[$name]
            Write-Host "Preparing tradebot accounts. Progress: $dir\$name.err"
            Wait-Tradebot $name
        }
    }
    Start-Sleep 1
    foreach ($name in $names + @('tradebot')) {
        if ((Test-Path "$dir\$name.json") -and !(Get-ManagedProcess $name)) { throw "Check $dir\$name.err" }
    }
    Write-Host "http://127.0.0.1:4173  Admin: http://127.0.0.1:4174  Admin API: http://127.0.0.1:6009/api/v1/admin  Logs: $dir"
} catch {
    Write-Warning $_
    Stop-Stack
    throw
}
