param(
    [Parameter(Mandatory)][string]$Go,
    [Parameter(Mandatory)][string]$Makensis,
    [Parameter(Mandatory)][string]$OutputDirectory,
    [string]$Zig
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Go = (Resolve-Path -LiteralPath $Go).Path
$Makensis = (Resolve-Path -LiteralPath $Makensis).Path
$repo = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$mygoSource = (Resolve-Path -LiteralPath (Join-Path $repo '../mygo-v1.0.0-brand')).Path
$installerSource = (Resolve-Path -LiteralPath (Join-Path $repo '../M11-v1.0.3-warm-installer')).Path
$installerTools = @{}
if ($Zig) { $installerTools.Zig = (Resolve-Path -LiteralPath $Zig).Path }
$output = [IO.Path]::GetFullPath($OutputDirectory, (Get-Location).ProviderPath)
$config = Get-Content -LiteralPath (Join-Path $repo 'mygo.json') -Raw | ConvertFrom-Json
$version = $config.version
if ($version -notmatch '^\d+\.\d+\.\d+$' -or -not $config.updates.github) { throw 'Invalid release configuration.' }

$loadedLocalKey = -not $env:MYGO_UPDATER_PRIVATE_KEY
if ($loadedLocalKey) {
    $keyPath = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Rhine-M11-ReleaseSigning/ed25519.dpapi'
    if (-not (Test-Path -LiteralPath $keyPath)) { throw 'Provide the release signing key in MYGO_UPDATER_PRIVATE_KEY.' }
    $private = [Security.Cryptography.ProtectedData]::Unprotect([IO.File]::ReadAllBytes($keyPath), $null, [Security.Cryptography.DataProtectionScope]::CurrentUser)
    try { $env:MYGO_UPDATER_PRIVATE_KEY = [Text.Encoding]::ASCII.GetString($private).Trim() }
    finally { [Array]::Clear($private, 0, $private.Length) }
}

Push-Location -LiteralPath $repo
try {
    if (Test-Path -LiteralPath $output) { throw "Choose a new output directory: $output" }
    New-Item -ItemType Directory -Path $output | Out-Null
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:GOAMD64 = 'v1'
    $env:GOWORK = 'off'
    $env:GOFLAGS = ''
    $env:GOTOOLCHAIN = 'local'
    $cli = Join-Path $output 'mygo.exe'
    & $Go build '-mod=readonly' '-modfile=release.mod' -o $cli github.com/egoist/mygo/cmd/mygo

    $stem = "Rhine-M11-v$version"
    $portable = Join-Path $output "$stem-windows-x64"
    & (Join-Path $PSScriptRoot 'build-portable.ps1') -Go $Go -MyGo $cli -OutputDirectory $portable

    $resources = Join-Path $portable 'resources'
    New-Item -ItemType Directory -Path $resources | Out-Null
    Copy-Item -LiteralPath (Join-Path $repo 'resources/fonts') -Destination $resources -Recurse
    Copy-Item -LiteralPath (Join-Path $repo 'resources/icon.png') -Destination $resources
    Copy-Item -LiteralPath (Join-Path $installerSource 'Rhine-M11.ico') -Destination $portable
    $pinyin = & $Go list '-mod=readonly' '-modfile=release.mod' -m -f '{{.Dir}}' github.com/mozillazg/go-pinyin
    $documents = @{
        'CHANGELOG.md' = 'CHANGELOG.md'
        'LICENSE-AGPL-3.0.txt' = 'LICENSE'
        'MCP.md' = 'cmd/rhine-mcp/README.md'
        'MyGo-LICENSE.txt' = (Join-Path $mygoSource 'LICENSE')
        'RHINE-LICENSE.txt' = 'icon/RHINE-LICENSE.txt'
        'go-pinyin-LICENSE.txt' = (Join-Path $pinyin 'LICENSE')
    }
    foreach ($name in $documents.Keys) {
        Copy-Item -LiteralPath $documents[$name] -Destination (Join-Path $portable $name)
    }
    @(
        "Rhine M11 v$version · Windows x64"
        ''
        '便携版请完整解压，保持 resources 文件夹与 Rhine-M11.exe 同级。'
        '在设置 → 关于检查更新。更新后重启，同一 Windows 账户继续使用现有登录和设置。'
        '版本说明见 CHANGELOG.md，MCP 配置见 MCP.md。'
    ) | Set-Content -LiteralPath (Join-Path $portable 'README.txt') -Encoding utf8

    $files = foreach ($file in Get-ChildItem -LiteralPath $portable -File -Recurse | Sort-Object FullName) {
        [ordered]@{
            path = [IO.Path]::GetRelativePath($portable, $file.FullName).Replace('\', '/')
            bytes = $file.Length
            sha256 = (Get-FileHash -LiteralPath $file.FullName).Hash
        }
    }
    [ordered]@{ name = 'Rhine M11'; version = $version; platform = 'windows/amd64'; distribution = 'portable'; applicationIdentity = 'Rhine-M11'; files = @($files) } |
        ConvertTo-Json -Depth 4 | Set-Content -LiteralPath (Join-Path $portable 'manifest.json') -Encoding utf8

    $release = Join-Path $output 'release'
    & $cli pack-update -input $portable -output $release
    & (Join-Path $installerSource 'build-installer.ps1') -Makensis $Makensis -PortableDirectory $portable -OutputFile (Join-Path $release "$stem-Setup-x64.exe") @installerTools
    Compress-Archive -Path (Join-Path $portable '*') -DestinationPath (Join-Path $release "$stem-windows-x64.zip")
    $parent = Split-Path -Parent $repo
    & tar.exe -a -cf (Join-Path $release "$stem-source.zip") --exclude .git --exclude .claude --exclude QA --exclude SESSION-HANDOFF.md --exclude node_modules --exclude .mygo --exclude build --exclude dist --exclude '*.dpapi' --exclude 'mygo-update.key' -C $parent (Split-Path -Leaf $repo) (Split-Path -Leaf $mygoSource) (Split-Path -Leaf $installerSource)
    $assets = Get-ChildItem -LiteralPath $release -File | Sort-Object Name
    $assets | ForEach-Object { '{0}  {1}' -f (Get-FileHash -LiteralPath $_.FullName).Hash.ToLowerInvariant(), $_.Name } |
        Set-Content -LiteralPath (Join-Path $release "$stem-SHA256SUMS.txt") -Encoding ascii
} finally {
    Pop-Location
    if ($loadedLocalKey) { Remove-Item Env:MYGO_UPDATER_PRIVATE_KEY }
}
