#Requires -Version 7.4
# Requires Git, Go, GNU windres and Inno Setup 6.
param([Parameter(Mandatory)][string]$SigningKey,[string]$Compiler='ISCC.exe',[string]$Windres='windres.exe')
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location (Split-Path $PSScriptRoot -Parent)
. "$PSScriptRoot/packages.ps1"
$version=(Get-Content VERSION -Raw).Trim()
if($version -notmatch '^\d+\.\d+\.\d+$'){throw 'Expected major.minor.patch'}
if(git status --porcelain){throw 'Commit the source before building'}
$commit=git rev-parse HEAD
if ((git cat-file -t "refs/tags/v$version") -ne 'tag'){throw 'Create an annotated release tag'}
if ((git rev-parse "v$version^{commit}") -ne $commit){throw 'Tag the committed version before building'}
$SigningKey=(Resolve-Path -LiteralPath $SigningKey).Path
$notes=(Get-Content -LiteralPath CHANGELOG.md -Raw -Encoding UTF8) -split '(?m)^# RCFRP v'
if ($notes.Count -lt 2 -or !$notes[1].StartsWith("$version`n") -and !$notes[1].StartsWith("$version`r`n")){throw 'Latest changelog section does not match VERSION'}
$notes=$notes[1].Substring($version.Length).Trim()
$resource='cmd/rcfrp/rsrc_windows_amd64.syso'
if (Test-Path -LiteralPath $resource){throw 'Unexpected local resource override'}
$name="RCFRP-v$version"
$release='dist/release'
if(Test-Path $release){throw 'Preserve the previous release and use a clean checkout'}
New-Item -ItemType Directory $release | Out-Null
$env:CGO_ENABLED='0'
$env:GOOS='windows'
$env:GOARCH='amd64'
go mod verify
go vet -tags noweb ./...
go build -trimpath -tags noweb -ldflags '-s -w' -o dist/rcfrps.exe ./cmd/rcfrps
$env:SMART_TEST_FRPS=(Resolve-Path dist/rcfrps.exe).Path
go test -tags noweb -count=1 -v ./... | Tee-Object dist/tests.log
try {
 & $Windres --target=pe-x86-64 "-DFILE_VERSION=$($version.Replace('.',',')),0" "-DVERSION_TEXT=\`"$version\`"" -i packaging/app.rc -o $resource
 go build -trimpath -tags noweb -ldflags '-s -w -H=windowsgui' -o dist/RCFRP.exe ./cmd/rcfrp
} finally {
 if(Test-Path -LiteralPath $resource){Remove-Item -LiteralPath $resource}
}
if((Get-Item dist/RCFRP.exe).VersionInfo.ProductVersion -ne $version){throw 'Executable version mismatch'}
& $Compiler /Q "/DReleaseVersion=$version" packaging/setup.iss
if(!(Test-Path "$release/$name-Windows-x64-Setup.exe")){throw 'Missing installer'}
New-RCFRPPortableArchive -Path "$release/$name-Windows-x64.zip"
$env:GOOS='linux'
foreach($arch in 'amd64','arm64'){
 $env:GOARCH=$arch
 go build -trimpath -tags noweb -ldflags '-s -w' -o dist/rcfrps ./cmd/rcfrps
 go build -trimpath -tags noweb -ldflags '-s -w' -o dist/rcfrp ./cmd/rcfrp
 New-RCFRPPortableArchive -Linux -Path "$release/$name-Linux-$arch.tar.gz"
}
$env:GOOS='windows'
$env:GOARCH='amd64'
git archive --format=zip --prefix="$name/" -o "$release/$name-source.zip" HEAD
$files=@(Get-ChildItem $release -File | Sort-Object Name | ForEach-Object{
 [ordered]@{name=$_.Name;bytes=$_.Length;sha256=(Get-FileHash $_.FullName).Hash.ToLowerInvariant();url="https://github.com/RulerCor/RCFRP/releases/download/v$version/$($_.Name)"}
})
if($files.Count -ne 5){throw 'Unexpected asset count'}
[ordered]@{schema=1;product='RCFRP';version=$version;tag="v$version";commit=$commit;upstream='frp v0.72.1';go=(go version);profileSchema=1;networkSchema=1;protocol=1;notes=$notes;assets=$files} | ConvertTo-Json -Depth 5 | Set-Content "$release/manifest.json" -Encoding utf8NoBOM
go run ./cmd/sign $SigningKey internal/update/release.pub "$release/manifest.json"
go run ./cmd/verify $release
Set-Content -LiteralPath dist/release-notes.md -Value $notes -Encoding utf8NoBOM
Get-ChildItem $release -File | Sort-Object Name | ForEach-Object{"$((Get-FileHash $_.FullName).Hash.ToLowerInvariant())  $($_.Name)"} | Set-Content "$release/SHA256SUMS.txt" -Encoding ascii
Test-RCFRPReleaseIndex $release
if(git status --porcelain){throw 'Source changed during build'}
Write-Host "Built v$version at $commit"
