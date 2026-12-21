# PowerShell 7.4+ with System.Formats.Tar. Package only explicitly named files.
function New-RCFRPPortableArchive {
    param([string]$Path, [switch]$Linux)
    $files=[ordered]@{
        'LICENSE'='LICENSE'
        'LICENSE.frp'='LICENSE.frp'
        'NOTICE'='NOTICE'
        'README.md'='README.md'
        'docs/deployment.md'='docs/deployment.md'
        'docs/organization.md'='docs/organization.md'
        'docs/updates.md'='docs/updates.md'
        'docs/build.md'='docs/build.md'
        'CHANGELOG.md'='CHANGELOG.md'
    }
    $stamp=[DateTimeOffset]::FromUnixTimeSeconds([long](git log -1 --format=%ct))
    if($Linux){
        $files['scripts/rollout.sh']='scripts/rollout.sh'
        $files['rcfrp']='dist/rcfrp'
        $files['rcfrps']='dist/rcfrps'
    } else {
        $files['RCFRP.exe']='dist/RCFRP.exe'
        $files['stop.cmd']='packaging/stop.cmd'
    }
    $stream=[IO.File]::Open($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path),[IO.FileMode]::CreateNew,[IO.FileAccess]::Write)
    try {
        if($Linux){
            $gzip=[IO.Compression.GZipStream]::new($stream,[IO.Compression.CompressionLevel]::Optimal,$true)
            $archive=[System.Formats.Tar.TarWriter]::new($gzip,[System.Formats.Tar.TarEntryFormat]::Ustar,$true)
        } else {
            $archive=[IO.Compression.ZipArchive]::new($stream,[IO.Compression.ZipArchiveMode]::Create,$true)
        }
        foreach($name in $files.Keys){
            $source=[IO.File]::OpenRead((Resolve-Path -LiteralPath $files[$name]).Path)
            try {
                if($Linux){
                    $entry=[System.Formats.Tar.UstarTarEntry]::new([System.Formats.Tar.TarEntryType]::RegularFile,$name)
                    # 0755 for programs and scripts, 0644 for documentation.
                    $entry.Mode=if($name -in 'rcfrp','rcfrps','scripts/rollout.sh'){[IO.UnixFileMode]493}else{[IO.UnixFileMode]420}
                    $entry.ModificationTime=$stamp
                    $entry.DataStream=$source
                    $archive.WriteEntry($entry)
                } else {
                    $entry=$archive.CreateEntry($name)
                    $entry.LastWriteTime=$stamp
                    $dest=$entry.Open()
                    try { $source.CopyTo($dest) } finally { $dest.Dispose() }
                }
            } finally { $source.Dispose() }
        }
    } finally {
        if($archive){ $archive.Dispose() }
        if($gzip){ $gzip.Dispose() }
        $stream.Dispose()
    }
}

function Test-RCFRPReleaseIndex {
    param([string]$Path)
    $files=@(Get-ChildItem -LiteralPath $Path -File -Force)
    $checks=@(Get-Content -LiteralPath (Join-Path $Path 'SHA256SUMS.txt'))
    if($checks.Count -ne 7 -or $files.Count -ne 8){throw 'Incorrect release file count'}
    $seen=@{}
    foreach($check in $checks){
        if($check -cnotmatch '^([0-9a-f]{64})  ([A-Za-z0-9_.-]+)$'){throw 'Bad checksum record'}
        $hash=$Matches[1]
        $name=$Matches[2]
        if($seen[$name] -or $name -eq 'SHA256SUMS.txt' -or $name -in '.','..' -or (Get-FileHash -LiteralPath (Join-Path $Path $name)).Hash -ne $hash){throw 'Release checksum mismatch'}
        $seen[$name]=$true
    }
    foreach($file in $files){
        if($file.Name -ne 'SHA256SUMS.txt' -and !$seen[$file.Name]){throw 'Unindexed release file'}
    }
}
function Get-RCFRPClientLinkFlags([string]$OfficialInvite) {
    $flags='-s -w'
    if($OfficialInvite){
        $file=(Resolve-Path -LiteralPath $OfficialInvite).Path
        $invite=Get-Content -LiteralPath $file -Raw -Encoding utf8 | ConvertFrom-Json
        if($invite.Schema -ne 1 -or !$invite.Nodes.Count){throw 'Expected the public identity invitation'}
        $raw=[IO.File]::ReadAllBytes($file)
        $flags+=" -X main.officialInvitation=$([Convert]::ToBase64String($raw))"
    }
    return $flags
}
