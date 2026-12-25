param(
    [string]$PgBin = "D:\Code\PostgreSQL\bin",
    [int]$Port = 55432,
    [switch]$Stop
)
$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
$state = Join-Path $env:LOCALAPPDATA "my-go-exchange\postgres-$Port"
$data = Join-Path $state "data"
$ctl = Join-Path $PgBin "pg_ctl.exe"
if ($Stop) {
    & $ctl -D $data -m fast -w stop
    if ($LASTEXITCODE) { throw "Could not stop development database" }
    return
}
function New-ExchangeDevSecret {
    $bytes = New-Object byte[] 32
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    return [Convert]::ToBase64String($bytes)
}
if (!(Test-Path -LiteralPath $ctl)) { throw "Specify the PostgreSQL bin directory with -PgBin" }
New-Item -ItemType Directory -Path $state -Force | Out-Null
$password = Join-Path $state 'password'
$jwt = Join-Path $state 'jwt'
foreach ($path in $password,$jwt) {
    if (!(Test-Path -LiteralPath $path)) { New-ExchangeDevSecret | Set-Content -Encoding ascii -LiteralPath $path }
}
if (!(Test-Path -LiteralPath (Join-Path $data 'PG_VERSION'))) {
    & (Join-Path $PgBin "initdb.exe") -D $data -U exchange_dev --auth=scram-sha-256 "--pwfile=$password" -E UTF8 --locale=C
    if ($LASTEXITCODE) { throw "initdb failed" }
}
& $ctl -D $data status *> $null
if ($LASTEXITCODE) {
    $argsList = @('-D',"`"$data`"",'-l',"`"$state\postgres.log`"",'-o',"`"-h 127.0.0.1 -p $Port`"",'-w','start')
    $pg = Start-Process -FilePath $ctl -ArgumentList $argsList -WindowStyle Hidden -PassThru
    if (!$pg.WaitForExit(65000) -or $pg.ExitCode -ne 0) { throw "Development database did not start" }
}
$env:EXCHANGE_PG_HOST = '127.0.0.1'
$env:EXCHANGE_PG_PORT = "$Port"
$env:EXCHANGE_PG_USER = 'exchange_dev'
$env:EXCHANGE_PG_DATABASE = 'postgres'
$env:EXCHANGE_PG_PASSWORD = Get-Content -LiteralPath $password -Raw | ForEach-Object { $_.Trim() }
$env:EXCHANGE_JWT_SECRET = Get-Content -LiteralPath $jwt -Raw | ForEach-Object { $_.Trim() }
$prior = $env:PGPASSWORD
try {
    $env:PGPASSWORD = $env:EXCHANGE_PG_PASSWORD
    & (Join-Path $PgBin "psql.exe") -X -q -w -h 127.0.0.1 -p $Port -U exchange_dev -d postgres -1 -v ON_ERROR_STOP=1 -c "SET client_min_messages=warning" -f (Join-Path $root "sql/init.sql") -f (Join-Path $root "sql/social.sql")
    if ($LASTEXITCODE) { throw "Database migration failed" }
} finally { $env:PGPASSWORD = $prior }
Write-Host "Development database ready on 127.0.0.1:$Port for this shell"
