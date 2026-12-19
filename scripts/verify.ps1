param([Parameter(Mandatory)][string]$Archive)
$ErrorActionPreference='Stop'
. "$PSScriptRoot/packages.ps1"
$root=(Resolve-Path $Archive).Path
$index=Get-Content -LiteralPath (Join-Path $root 'archive.json') -Raw | ConvertFrom-Json
$seen=@{}
foreach($entry in $index.files){
 $path=[IO.Path]::GetFullPath((Join-Path $root $entry.path))
 if(!$path.StartsWith($root+[IO.Path]::DirectorySeparatorChar) -or $seen[$path] -or (Get-Item -LiteralPath $path).Length -ne $entry.bytes -or (Get-FileHash -LiteralPath $path).Hash -ne $entry.sha256){throw "Invalid archive file $($entry.path)"}
 $seen[$path]=$true
}
if(@(Get-ChildItem -LiteralPath $root -File -Force -Recurse).Count -ne $seen.Count+1){throw 'Unindexed archive contents'}
if(Test-Path -LiteralPath (Join-Path $root 'release/manifest.json.sig')){Test-RCFRPReleaseIndex (Join-Path $root 'release')}
Write-Output "Verified RCFRP $($index.version), $($index.files.Count) files, $($index.commit)"
