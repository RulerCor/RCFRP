# Requires PowerShell 7, Git, Go and Inno Setup 6.
param([string]$Compiler='ISCC.exe')
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location (Split-Path $PSScriptRoot -Parent)
$version=(Get-Content VERSION -Raw).Trim()
if($version -notmatch '^\d+\.\d+\.\d+$'){throw 'Expected major.minor.patch'}
if(git status --porcelain){throw 'Commit the source before building'}
$commit=git rev-parse HEAD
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
go build -trimpath -tags noweb -ldflags '-s -w -H=windowsgui' -o dist/RCFRP.exe ./cmd/rcfrp
& $Compiler /Q "/DReleaseVersion=$version" packaging/setup.iss
if(!(Test-Path "$release/$name-Windows-x64-Setup.exe")){throw 'Missing installer'}
Compress-Archive -LiteralPath dist/RCFRP.exe,LICENSE,NOTICE,README.md,packaging/stop.cmd -DestinationPath "$release/$name-Windows-x64.zip"
$env:GOOS='linux'
foreach($arch in 'amd64','arm64'){
 $env:GOARCH=$arch
 go build -trimpath -tags noweb -ldflags '-s -w' -o dist/rcfrps ./cmd/rcfrps
 go build -trimpath -tags noweb -ldflags '-s -w' -o dist/rcfrp ./cmd/rcfrp
 tar.exe -czf "$release/$name-Linux-$arch.tar.gz" LICENSE NOTICE README.md -C dist rcfrp rcfrps
}
git archive --format=zip --prefix="$name/" -o "$release/$name-source.zip" HEAD
$files=@(Get-ChildItem $release -File | Sort-Object Name | ForEach-Object{
 [ordered]@{name=$_.Name;bytes=$_.Length;sha256=(Get-FileHash $_.FullName).Hash.ToLowerInvariant();url="https://github.com/RulerCor/RCFRP/releases/download/v$version/$($_.Name)"}
})
if($files.Count -ne 5){throw 'Unexpected asset count'}
[ordered]@{schema=1;product='RCFRP';version=$version;tag="v$version";commit=$commit;upstream='frp v0.72.1';go=(go version);profileSchema=1;networkSchema=1;assets=$files} | ConvertTo-Json -Depth 5 | Set-Content "$release/manifest.json" -Encoding utf8NoBOM
Get-ChildItem $release -File | Sort-Object Name | ForEach-Object{"$((Get-FileHash $_.FullName).Hash.ToLowerInvariant())  $($_.Name)"} | Set-Content "$release/SHA256SUMS.txt" -Encoding ascii
if(git status --porcelain){throw 'Source changed during build'}
Write-Host "Built v$version at $commit"
