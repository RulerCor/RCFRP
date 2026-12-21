#Requires -Version 7.4
# SPDX-License-Identifier: LicenseRef-MITNC-1.0
param([string]$Screenshots='dist/validation/ui')
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Push-Location (Split-Path $PSScriptRoot -Parent)
$old=@($env:SMART_TEST_FRPS,$env:RCFRP_DESKTOP_TEST,$env:RCFRP_TEST_ART)
try {
 & "$PSScriptRoot/desktop.ps1" -TestHost
 New-Item -ItemType Directory -Force -Path $Screenshots |Out-Null
 go build -trimpath -tags noweb -o dist/test-rcfrps.exe ./cmd/rcfrps
 $env:SMART_TEST_FRPS=(Resolve-Path 'dist/test-rcfrps.exe').Path
 $env:RCFRP_DESKTOP_TEST=(Resolve-Path 'dist/Desktop.Tests.exe').Path
 $env:RCFRP_TEST_ART=(Resolve-Path -LiteralPath $Screenshots).Path
 go test -tags noweb -count=1 -timeout 170s -v -run '^TestNativeDesktopFlow$' ./cmd/rcfrp
} finally {
 $env:SMART_TEST_FRPS,$env:RCFRP_DESKTOP_TEST,$env:RCFRP_TEST_ART=$old
 Pop-Location
}
