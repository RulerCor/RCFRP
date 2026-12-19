param([Parameter(Mandatory)][string]$Archive)
$ErrorActionPreference='Stop'
$root=(Resolve-Path $Archive).Path
$index=Get-Content -LiteralPath (Join-Path $root 'archive.json') -Raw | ConvertFrom-Json
foreach($entry in $index.files){
 $path=[IO.Path]::GetFullPath((Join-Path $root $entry.path))
 if(!$path.StartsWith($root+[IO.Path]::DirectorySeparatorChar) -or (Get-FileHash -LiteralPath $path).Hash -ne $entry.sha256){throw "Invalid archive file $($entry.path)"}
}
Write-Output "Verified RCFRP $($index.version), $($index.files.Count) files, $($index.commit)"
