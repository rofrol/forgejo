# Copyright 2026 The Forgejo Authors. All rights reserved.
# SPDX-License-Identifier: GPL-3.0-or-later

# Installs Forgejo as a Windows service, or updates it. Run as administrator; see README.md.
[CmdletBinding()]
param(
    [string]$Name = 'forgejo',
    [string]$InstallDir = (Join-Path $env:ProgramFiles 'Forgejo'),
    [string]$Root = 'C:\forgejo',
    [string]$ForgejoExe = (Join-Path $Root 'bin\forgejo.exe'),
    [string]$WrapperExe,
    [string]$HealthUrl = 'http://127.0.0.1:3000/api/healthz'
)
$ErrorActionPreference = 'Stop'
# Windows PowerShell 5.1 leaves $PSScriptRoot empty in parameter defaults when run with -File.
if (-not $WrapperExe) { $WrapperExe = Join-Path $PSScriptRoot 'service-wrapper.exe' }

$data = Join-Path $Root 'data'
$conf = Join-Path $Root 'conf'
$logs = Join-Path $Root 'log'
$ini = Join-Path $conf 'app.ini'
$exe = Join-Path $InstallDir 'forgejo.exe'
$wrapper = Join-Path $InstallDir 'service-wrapper.exe'
$json = Join-Path $InstallDir "$Name.json"

function Invoke-Checked([string]$File, [string[]]$Arguments) {
    # Windows PowerShell turns redirected stderr into errors, so stderr is not redirected.
    & $File @Arguments | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "$File $($Arguments -join ' ') failed with exit code $LASTEXITCODE" }
}

function Get-ForgejoServer {
    # Hooks run forgejo.exe too; the server is the one whose arguments end with "web".
    Get-CimInstance Win32_Process -Filter "Name='forgejo.exe'" |
        Where-Object { $_.CommandLine -match '\sweb\s*$' -and $_.CommandLine.Contains($ini) }
}

$identity = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (-not $identity.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run this script as administrator.'
}
foreach ($path in $ForgejoExe, $WrapperExe, $ini, $data, $logs) {
    if (-not (Test-Path -LiteralPath $path)) { throw "Missing: $path" }
}

$transcript = Join-Path $logs 'install-service.log'
Start-Transcript -LiteralPath $transcript | Out-Null
try {
    Write-Host '1/5 Stopping the running Forgejo'
    if (Get-Service -Name $Name -ErrorAction SilentlyContinue) {
        Stop-Service -Name $Name
        (Get-Service -Name $Name).WaitForStatus('Stopped', '00:02:00')
    }
    if (Get-ForgejoServer) {
        # Asks the server itself to shut down, so requests in progress can finish.
        $env:HOME = Join-Path $data 'home'
        & $ForgejoExe --config $ini --work-path $data manager shutdown | Out-Host
        $deadline = (Get-Date).AddSeconds(70)
        while ((Get-ForgejoServer) -and (Get-Date) -lt $deadline) { Start-Sleep -Milliseconds 500 }
        Get-ForgejoServer | ForEach-Object {
            Write-Warning "PID $($_.ProcessId) did not stop, ending it"
            Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
        }
    }

    Write-Host "2/5 Copying programs to $InstallDir"
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    Copy-Item -LiteralPath $ForgejoExe -Destination $exe -Force
    Copy-Item -LiteralPath $WrapperExe -Destination $wrapper -Force
    # Drop anything the copies brought along; Program Files lets only administrators write.
    Invoke-Checked icacls.exe @($InstallDir, '/reset', '/T', '/Q')
    $config = [ordered]@{
        name               = $Name
        displayName        = 'Forgejo'
        description        = 'Forgejo Git server'
        command            = $exe
        args               = @('--config', $ini, '--work-path', $data, 'web')
        dir                = $data
        env                = @{ HOME = (Join-Path $data 'home') }
        log                = (Join-Path $logs 'service.log')
        stopTimeoutSeconds = 90
    }
    # No byte order mark: Go's JSON decoder rejects it.
    [IO.File]::WriteAllText($json, ($config | ConvertTo-Json))
    Get-FileHash -LiteralPath $exe, $wrapper | Format-List Path, Hash | Out-Host

    Write-Host "3/5 Registering the service $Name"
    Invoke-Checked $wrapper @('install', '-config', $json)

    Write-Host "4/5 Granting access to NT SERVICE\$Name"
    $account = "NT SERVICE\$Name"
    Invoke-Checked icacls.exe @($data, '/grant', "${account}:(OI)(CI)M", '/Q')
    # The folder itself, not the other files in it: those hold tokens of other accounts.
    Invoke-Checked icacls.exe @($conf, '/grant', "${account}:RX", '/Q')
    Invoke-Checked icacls.exe @($ini, '/grant', "${account}:R", '/Q')
    # Logs: SYSTEM, Administrators, the users who may read the configuration, and the service.
    $acl = Get-Acl -LiteralPath $conf
    Invoke-Checked icacls.exe @($logs, '/inheritance:r', '/grant:r', '*S-1-5-18:(OI)(CI)F', '*S-1-5-32-544:(OI)(CI)F', "${account}:(OI)(CI)M", '/Q')
    foreach ($rule in $acl.GetAccessRules($true, $false, [Security.Principal.SecurityIdentifier])) {
        $sid = $rule.IdentityReference.Value
        if ($sid -like 'S-1-5-21-*') {
            Invoke-Checked icacls.exe @($logs, '/grant', "*${sid}:(OI)(CI)F", '/Q')
        }
    }

    Write-Host '5/5 Starting the service'
    Start-Service -Name $Name
    $deadline = (Get-Date).AddSeconds(60)
    $healthy = $false
    while (-not $healthy -and (Get-Date) -lt $deadline) {
        try { $healthy = (Invoke-WebRequest -UseBasicParsing -Uri $HealthUrl -TimeoutSec 5).StatusCode -eq 200 }
        catch { Start-Sleep -Seconds 1 }
    }
    if (-not $healthy) { throw "No answer from $HealthUrl. See $logs\service.log and $logs\forgejo.log" }
    Get-CimInstance Win32_Service -Filter "Name='$Name'" |
        Format-List Name, State, StartMode, StartName, PathName | Out-Host
    Write-Host "OK: Forgejo runs as a service, $HealthUrl answers." -ForegroundColor Green
}
catch {
    Write-Host "FAILED: $_" -ForegroundColor Red
    Write-Host "Log: $transcript"
    exit 1
}
finally {
    Stop-Transcript | Out-Null
}
