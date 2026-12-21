#Requires -Version 7.4
# SPDX-License-Identifier: LicenseRef-MITNC-1.0
# Build the same single-file desktop program without signing a release.
param([string]$Windres='windres.exe',[string]$Output='dist/dev/RCFRP.exe',[string]$OfficialInvite)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Push-Location (Split-Path $PSScriptRoot -Parent)
$resource='cmd/rcfrp/rsrc_windows_amd64.syso'
$old=@($env:GOOS,$env:GOARCH,$env:CGO_ENABLED)
try {
 . "$PSScriptRoot/packages.ps1"
 $flags=Get-RCFRPClientLinkFlags $OfficialInvite
 if(Test-Path -LiteralPath $resource){throw 'Unexpected local resource override'}
 $version=(Get-Content VERSION -Raw).Trim()
 if($version -notmatch '^\d+\.\d+\.\d+$'){throw 'Expected major.minor.patch'}
 & "$PSScriptRoot/desktop.ps1"
 $env:CGO_ENABLED='0'
 $env:GOOS='windows'
 $env:GOARCH='amd64'
 try {
  & $Windres --target=pe-x86-64 "-DFILE_VERSION=$($version.Replace('.',',')),0" "-DVERSION_TEXT=\`"$version\`"" -i packaging/app.rc -o $resource
  go build -trimpath -tags 'noweb,desktop' -ldflags "$flags -H=windowsgui" -o $Output ./cmd/rcfrp
 } finally {
  if(Test-Path -LiteralPath $resource){Remove-Item -LiteralPath $resource}
 }
 if((Get-Item -LiteralPath $Output).VersionInfo.ProductVersion -ne $version){throw 'Executable version mismatch'}
} finally {
 $env:GOOS,$env:GOARCH,$env:CGO_ENABLED=$old
 Pop-Location
}
