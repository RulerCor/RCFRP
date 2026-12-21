#Requires -Version 7.4
# SPDX-License-Identifier: LicenseRef-MITNC-1.0
param([switch]$TestHost)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
 $framework=Join-Path $env:WINDIR 'Microsoft.NET/Framework64/v4.0.30319'
 $csc=Join-Path $framework 'csc.exe'
 if(!(Test-Path -LiteralPath $csc)){throw 'Install .NET Framework 4.8 with WPF on Windows x64.'}
 $references=@('System','System.Core','System.Xaml','System.Xml','System.Web.Extensions','System.Drawing','WPF/WindowsBase','WPF/PresentationCore','WPF/PresentationFramework','WPF/System.Xaml') | ForEach-Object {
  $file=Join-Path $framework "$_.dll"
  if(Test-Path -LiteralPath $file){"/reference:$file"}
 }
 $options=@('/nologo','/noconfig','/codepage:65001','/langversion:5','/platform:x64','/optimize+','/warn:4','/warnaserror+','/win32manifest:desktop/RCFRP.manifest','/win32icon:cmd/rcfrp/icon.ico','/resource:desktop/Theme.xaml,Theme','/resource:cmd/rcfrp/icon.ico,Icon','/resource:VERSION,Version')
 $files=@(Get-ChildItem -LiteralPath desktop -Filter '*.cs' -File|Sort-Object Name|ForEach-Object FullName)
 if($TestHost){
  New-Item -ItemType Directory -Force -Path dist | Out-Null
  $options+=@('/target:exe','/define:DESKTOP_TESTS','/main:RCFRP.Tests','/out:dist/Desktop.Tests.exe')
  $files+=@(Get-ChildItem -LiteralPath desktop/tests -Filter '*.cs' -File|Sort-Object Name|ForEach-Object FullName)
 } else {
  $options+=@('/target:winexe','/main:RCFRP.Program','/out:cmd/rcfrp/RCFRP.Desktop.exe')
 }
 & $csc @options @references @files
} finally { Pop-Location }
