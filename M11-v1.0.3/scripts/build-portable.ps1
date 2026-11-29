param(
    [Parameter(Mandatory)][string]$Go,
    [Parameter(Mandatory)][string]$OutputDirectory,
    [string]$MyGo
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Go = (Resolve-Path -LiteralPath $Go).Path
if ($MyGo) { $MyGo = (Resolve-Path -LiteralPath $MyGo).Path }
$repo = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$output = [IO.Path]::GetFullPath($OutputDirectory, (Get-Location).ProviderPath)
if (Test-Path -LiteralPath $output) {
    throw "Choose a new output directory: $output"
}

$version = (Get-Content -LiteralPath (Join-Path $repo 'mygo.json') -Raw | ConvertFrom-Json).version
if ($version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Invalid release version: $version"
}

$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:GOAMD64 = 'v1'
$env:GOWORK = 'off'
$env:GOFLAGS = ''
$env:GOTOOLCHAIN = 'local'
$buildFlags = @('build', '-mod=readonly', '-modfile=release.mod', '-trimpath')

New-Item -ItemType Directory -Path $output | Out-Null
$iconObject = Join-Path $repo ('mygo_windows_brand_' + [guid]::NewGuid().ToString('N') + '_windows_amd64.syso')
$icon = Join-Path $repo '../M11-v1.0.0-brand-installer/Rhine-M11.ico'
Push-Location -LiteralPath $repo
try {
    $updateFlags = if ($MyGo) { & $MyGo update-flags } else { & $Go run '-mod=readonly' '-modfile=release.mod' github.com/egoist/mygo/cmd/mygo update-flags }
    if (-not $updateFlags) { throw 'The release needs a GitHub update feed and public key.' }
    if ($MyGo) {
        & $MyGo windows-icon -ico $icon -o $iconObject
    } else {
        & $Go run '-mod=readonly' '-modfile=release.mod' github.com/egoist/mygo/cmd/mygo windows-icon -ico $icon -o $iconObject
    }
    & $Go @buildFlags '-tags=mygo_noinspector' "-ldflags=-s -w -H=windowsgui -X main.releaseVersion=$version $updateFlags" -o (Join-Path $output 'Rhine-M11.exe') .
    & $Go @buildFlags '-ldflags=-s -w' -o (Join-Path $output 'rhine-mcp.exe') ./cmd/rhine-mcp
} finally {
    Pop-Location
    if (Test-Path -LiteralPath $iconObject) { Remove-Item -LiteralPath $iconObject }
}
