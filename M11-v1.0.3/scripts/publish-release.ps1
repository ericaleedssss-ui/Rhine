param(
    [Parameter(Mandatory)][string]$Gh,
    [Parameter(Mandatory)][string]$ReleaseDirectory
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Gh = (Resolve-Path -LiteralPath $Gh).Path
$release = (Resolve-Path -LiteralPath $ReleaseDirectory).Path
$repoRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$config = Get-Content -LiteralPath (Join-Path $repoRoot 'mygo.json') -Raw | ConvertFrom-Json
$repo = $config.updates.github
$version = $config.version
$tag = "v$version"
$stem = "Rhine-M11-$tag"
$manifestName = 'update-windows-amd64.json'
$manifest = Get-Content -LiteralPath (Join-Path $release $manifestName) -Raw | ConvertFrom-Json
if ($manifest.version -ne $version -or -not $manifest.signature -or -not $manifest.manifestSignature -or -not $manifest.notes) {
    throw "Expected the signed update manifest and notes for $tag."
}

$names = @($manifestName, "$stem-Setup-x64.exe", "$stem-windows-x64.zip", "$stem-source.zip")
$canonicalPrefix = "https://github.com/$repo/releases/download/$tag/"
foreach ($pkg in (@($manifest) + @($manifest.deltas | Where-Object { $_ }))) {
    if (-not $pkg.URL.StartsWith($canonicalPrefix, [StringComparison]::Ordinal) -or -not $pkg.signature) {
        throw "Invalid signed update package URL: $($pkg.URL)"
    }
    $name = $pkg.URL.Substring($canonicalPrefix.Length)
    if ($name -notmatch '^[a-zA-Z0-9][a-zA-Z0-9.-]+$') { throw "Invalid asset name: $name" }
    if ((Get-Item -LiteralPath (Join-Path $release $name)).Length -ne $pkg.size) { throw "Update package size mismatch: $name" }
    $names += $name
}
$checksumsName = "$stem-SHA256SUMS.txt"
$checksumPath = Join-Path $release $checksumsName
$expected = @{}
foreach ($line in Get-Content -LiteralPath $checksumPath) {
    if ($line -notmatch '^([0-9a-f]{64})  ([a-zA-Z0-9.-]+)$' -or $expected.ContainsKey($Matches[2])) { throw 'Invalid release checksums.' }
    $expected[$Matches[2]] = $Matches[1]
}
if ($expected.Count -ne $names.Count) { throw 'The checksums list does not match the release manifest.' }
foreach ($name in $names) {
    $actual = (Get-FileHash -LiteralPath (Join-Path $release $name)).Hash
    if ($expected[$name] -ne $actual) { throw "Checksum mismatch: $name" }
}
$expected[$checksumsName] = (Get-FileHash -LiteralPath $checksumPath).Hash.ToLowerInvariant()
$assets = ($names + $checksumsName) | ForEach-Object { Join-Path $release $_ }

# The tag must already exist. A published release is left in place by this script.
& $Gh api "repos/$repo/git/ref/tags/$tag" --silent
$draft = (& $Gh api --paginate --slurp "repos/$repo/releases?per_page=100" | ConvertFrom-Json -Depth 20 -NoEnumerate) |
    ForEach-Object { $_ } | ForEach-Object { $_ } | Where-Object { $_.tag_name -eq $tag }
if ($draft -and -not $draft.draft) { throw "$tag is already published on GitHub." }
if (-not $draft) {
    $notes = [IO.Path]::GetTempFileName()
    try {
        Set-Content -LiteralPath $notes -Value $manifest.notes -Encoding utf8
        & $Gh release create $tag --repo $repo --verify-tag --draft --title "Rhine M11 $tag" --notes-file $notes
    } finally {
        Remove-Item -LiteralPath $notes
    }
}
& $Gh release upload $tag @assets --repo $repo --clobber
$verified = & $Gh api --paginate --slurp "repos/$repo/releases?per_page=100" | ConvertFrom-Json -Depth 20 -NoEnumerate |
    ForEach-Object { $_ } | ForEach-Object { $_ } | Where-Object { $_.tag_name -eq $tag }
if (-not $verified.draft -or $verified.assets.Count -ne $expected.Count) { throw 'GitHub draft has an unexpected asset list.' }
foreach ($asset in $verified.assets) {
    if ($asset.state -ne 'uploaded' -or $asset.digest -ne ('sha256:' + $expected[$asset.name])) {
        throw "GitHub checksum verification failed: $($asset.name)"
    }
}
Write-Output $verified.html_url
