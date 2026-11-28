param(
    [Parameter(Mandatory)][string]$Makensis,
    [Parameter(Mandatory)][string]$PortableDirectory,
    [Parameter(Mandatory)][string]$OutputFile
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Makensis = (Resolve-Path -LiteralPath $Makensis).Path
$portable = (Resolve-Path -LiteralPath $PortableDirectory).Path
$output = [IO.Path]::GetFullPath($OutputFile, (Get-Location).ProviderPath)
if (Test-Path -LiteralPath $output) { throw "Choose a new output filename: $output" }

$manifestPath = Join-Path $portable 'manifest.json'
$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
if ($manifest.version -notmatch '^\d+\.\d+\.\d+$' -or $manifest.platform -ne 'windows/amd64') {
    throw 'Expected a versioned Windows x64 portable release.'
}
$entries = @($manifest.files.path) + 'manifest.json'
if ('Rhine-M11.exe' -cnotin $entries -or 'rhine-mcp.exe' -cnotin $entries) {
    throw 'The main app and MCP executable are required.'
}
foreach ($item in $manifest.files) {
    if ($item.path -notmatch '^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$' -or $item.path -match '(^|/)\.\.?(/|$)') {
        throw "Invalid payload path: $($item.path)"
    }
    $path = Join-Path $portable $item.path
    if ((Get-Item -LiteralPath $path).Length -ne $item.bytes -or (Get-FileHash -LiteralPath $path).Hash -ne $item.sha256) {
        throw "Payload mismatch: $($item.path)"
    }
}

function ConvertTo-NsisPath([string]$Path) {
    return $Path.Replace('$', '$$').Replace('/', '\')
}

$work = Join-Path ([IO.Path]::GetDirectoryName($output)) ('.rhine-setup-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    $install = [Collections.Generic.List[string]]::new()
    $uninstall = [Collections.Generic.List[string]]::new()
    $dirs = [Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase)
    foreach ($entry in ($entries | Sort-Object -Unique)) {
        $item = $entry.Replace('/', '\')
        $dir = [IO.Path]::GetDirectoryName($item)
        $target = if ($dir) { '$INSTDIR\' + $dir } else { '$INSTDIR' }
        $install.Add('  SetOutPath "{0}"' -f $target)
        $install.Add('  File "{0}"' -f (ConvertTo-NsisPath (Join-Path $portable $item)))
        $uninstall.Add('  Delete "$INSTDIR\{0}"' -f $item)
        while ($dir) {
            [void]$dirs.Add($dir)
            $dir = [IO.Path]::GetDirectoryName($dir)
        }
    }
    foreach ($dir in ($dirs | Sort-Object { $_.Length } -Descending)) {
        $uninstall.Add('  RMDir "$INSTDIR\{0}"' -f $dir)
    }

    $payload = Join-Path $work 'payload.nsh'
    (@('!macro InstallRhinePayload') + $install.ToArray() + @('!macroend', '!macro UninstallRhinePayload') + $uninstall.ToArray() + '!macroend') |
        Set-Content -LiteralPath $payload -Encoding utf8BOM
    $staged = Join-Path $work 'Rhine-M11-Installer.exe'
    $icon = Join-Path $PSScriptRoot 'Rhine-M11.ico'
    & $Makensis /V3 /WX "/DRHINE_VERSION=$($manifest.version)" "/DRHINE_OUTPUT=$(ConvertTo-NsisPath $staged)" "/DRHINE_ICON=$(ConvertTo-NsisPath $icon)" "/DRHINE_PAYLOAD=$(ConvertTo-NsisPath $payload)" (Join-Path $PSScriptRoot 'Rhine-M11.nsi')
    Move-Item -LiteralPath $staged -Destination $output
} finally {
    # Compiler scratch has only two files managed by this script.
    foreach ($name in @('payload.nsh', 'Rhine-M11-Installer.exe')) {
        $path = Join-Path $work $name
        if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path }
    }
    Remove-Item -LiteralPath $work
}

