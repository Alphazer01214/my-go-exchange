param([string]$Username = 'admin')
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
Set-Location $root
$OutputEncoding = New-Object System.Text.UTF8Encoding($false)
$secret = Read-Host 'Choose the initial administrator password (12-72 UTF-8 bytes)' -AsSecureString
$credential = New-Object System.Management.Automation.PSCredential($Username, $secret)
try {
    $credential.GetNetworkCredential().Password | & "$root\dist\admin.exe" -init-admin $Username
    if ($LASTEXITCODE) { throw 'Administrator initialization failed' }
} finally {
    $secret.Dispose()
}
