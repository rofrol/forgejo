# Copyright 2026 The Forgejo Authors. All rights reserved.
# SPDX-License-Identifier: GPL-3.0-or-later

# Stops and removes a service installed with service-wrapper.exe. Data and programs stay. Run as administrator.
[CmdletBinding()]
param(
    [string]$Name = 'forgejo',
    [string]$InstallDir = (Join-Path $env:ProgramFiles 'Forgejo')
)
$ErrorActionPreference = 'Stop'
Stop-Service -Name $Name
& (Join-Path $InstallDir 'service-wrapper.exe') uninstall -config (Join-Path $InstallDir "$Name.json")
if ($LASTEXITCODE -ne 0) { throw "uninstall failed with exit code $LASTEXITCODE" }
Write-Host "Removed the service $Name. Files in $InstallDir and the data were left in place."
