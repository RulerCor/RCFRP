# Local developer archive. Never upload the archives directory.
param([string]$Destination='archives')
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location (Split-Path $PSScriptRoot -Parent)
. "$PSScriptRoot/packages.ps1"
$manifest=Get-Content dist/release/manifest.json -Raw | ConvertFrom-Json
if((git rev-parse HEAD) -ne $manifest.commit -or (git status --porcelain)){throw 'Archive needs the matching clean source'}
if((git rev-parse --is-shallow-repository) -ne 'false'){throw 'Fetch full history first'}
if((git rev-parse "$($manifest.tag)^{commit}") -ne $manifest.commit){throw 'Archive tag mismatch'}
Test-RCFRPReleaseIndex 'dist/release'
go run ./cmd/verify dist/release | Out-Host
$root=Join-Path $Destination "$($manifest.tag)-$($manifest.commit.Substring(0,10))"
if(Test-Path $root){throw 'Archive already exists'}
New-Item -ItemType Directory $root | Out-Null
foreach($asset in $manifest.assets){
 if((Split-Path $asset.name -Leaf) -ne $asset.name -or (Get-FileHash "dist/release/$($asset.name)").Hash -ne $asset.sha256){throw 'Release verification failed'}
}
git bundle create "$root/history.bundle" HEAD --branches --tags
git bundle verify "$root/history.bundle"
Copy-Item dist/release -Destination $root -Recurse
Copy-Item dist/tests.log,VERSION,CHANGELOG.md,NOTICE,LICENSE,LICENSE.frp -Destination $root
if(Test-Path dist/validation -PathType Container){Copy-Item dist/validation -Destination $root -Recurse}
git log --date=iso --format='%H %ad %s' | Set-Content "$root/commits.txt" -Encoding utf8NoBOM
go list -m all | Set-Content "$root/modules.txt" -Encoding utf8NoBOM
$base=(Resolve-Path $root).Path
$records=Get-ChildItem $base -File -Recurse | Sort-Object FullName | ForEach-Object{
 [ordered]@{path=[IO.Path]::GetRelativePath($base,$_.FullName).Replace('\','/');bytes=$_.Length;sha256=(Get-FileHash $_.FullName).Hash.ToLowerInvariant()}
}
[ordered]@{createdUtc=[DateTime]::UtcNow.ToString('o');commit=$manifest.commit;version=$manifest.version;files=@($records)} | ConvertTo-Json -Depth 5 | Set-Content "$base/archive.json" -Encoding utf8NoBOM
Write-Output $base
