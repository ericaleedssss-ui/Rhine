param(
    [Parameter(Mandatory)][string]$Go,
    [Parameter(Mandatory)][string]$OutputDirectory
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Go = (Resolve-Path -LiteralPath $Go).Path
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
Push-Location -LiteralPath $repo
try {
    & $Go @buildFlags '-tags=mygo_noinspector' "-ldflags=-s -w -H=windowsgui -X main.releaseVersion=$version" -o (Join-Path $output 'Rhine-M11.exe') .
    & $Go @buildFlags '-ldflags=-s -w' -o (Join-Path $output 'rhine-mcp.exe') ./cmd/rhine-mcp
} finally {
    Pop-Location
}
