param(
    [Parameter(Mandatory)][string]$Makensis,
    [Parameter(Mandatory)][string]$PortableDirectory,
    [Parameter(Mandatory)][string]$OutputFile,
    [string]$Zig = $env:RHINE_ZIG,
    [string]$IsolatedTestRoot
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Makensis = (Resolve-Path -LiteralPath $Makensis).Path
if (!$Zig) { $Zig = (Get-Command zig.exe -CommandType Application -ErrorAction Stop).Source }
$Zig = (Resolve-Path -LiteralPath $Zig).Path
$portable = (Resolve-Path -LiteralPath $PortableDirectory).Path
$output = [IO.Path]::GetFullPath($OutputFile, (Get-Location).ProviderPath)
if (Test-Path -LiteralPath $output) { throw "Choose a new output filename: $output" }

$manifestPath = Join-Path $portable 'manifest.json'
$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
if ($manifest.version -notmatch '^\d+\.\d+\.\d+$' -or $manifest.platform -ne 'windows/amd64') {
    throw 'Expected a versioned Windows x64 portable release.'
}
$entries = @($manifest.files.path) + 'manifest.json'
if ('Rhine-M11.exe' -cnotin $entries -or 'rhine-mcp.exe' -cnotin $entries -or 'Rhine-M11.ico' -cnotin $entries) {
    throw 'The main app, MCP executable and shell icon are required.'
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

$testDefinitions = @()
$testCompilerFlags = @()
if ($IsolatedTestRoot) {
    $qaRoot = (Resolve-Path -LiteralPath $IsolatedTestRoot).Path
    $qaId = Split-Path $qaRoot -Leaf
    if ($qaId -notmatch '^isolated-[0-9a-f]{8}$' -or ![IO.Path]::GetDirectoryName($output).Equals($qaRoot, [StringComparison]::OrdinalIgnoreCase)) {
        throw 'Use a dedicated isolated-xxxxxxxx directory for both the test root and output.'
    }
    $testDefinitions = @(
        '/DRHINE_TEST'
        "/DKEY=Software\RhineInstallerQA\$qaId"
        "/DRHINE_TEST_TARGET=$(ConvertTo-NsisPath (Join-Path $qaRoot 'install'))"
        "/DDESKTOP_LINK=$(ConvertTo-NsisPath (Join-Path $qaRoot 'desktop.lnk'))"
        "/DMENU_LINK=$(ConvertTo-NsisPath (Join-Path $qaRoot 'start.lnk'))"
        "/DDATA_NAME=Rhine-$qaId"
        "/DDATA_CREDENTIAL=Rhine-$qaId/netease-session"
    )
    $testCompilerFlags = @('-DRHINE_QA')
}

$work = Join-Path ([IO.Path]::GetDirectoryName($output)) ('.rhine-setup-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    $plugin = Join-Path $work 'RhineSkin.dll'
    $compile = @(
        'c++', '-target', 'x86-windows-gnu', '-std=c++20', '-O2', '-shared', '-s', '-o', $plugin
        (Join-Path $PSScriptRoot 'RhineSkin.cpp'), (Join-Path $PSScriptRoot 'RhineFiles.cpp')
        '-luser32', '-lgdi32', '-lgdiplus', '-lcomctl32', '-lole32', '-luuid', '-lshell32', '-ladvapi32'
    )
    & $Zig @compile @testCompilerFlags

    $install = [Collections.Generic.List[string]]::new()
    $publish = [Collections.Generic.List[string]]::new()
    $uninstall = [Collections.Generic.List[string]]::new()
    $dirs = [Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase)
    $sorted = @($entries | Sort-Object -Unique)
    $total = [long]0
    $sizes = @{}
    foreach ($entry in $sorted) {
        $sizes[$entry] = (Get-Item -LiteralPath (Join-Path $portable $entry)).Length
        $total += $sizes[$entry]
    }
    $required = ([double]$total / 1MB).ToString('0.0', [Globalization.CultureInfo]::InvariantCulture) + ' MB'

    $written = [long]0
    $count = 0
    foreach ($entry in $sorted) {
        $item = $entry.Replace('/', '\')
        $dir = [IO.Path]::GetDirectoryName($item)
        $target = if ($dir) { '$RhineStage\' + $dir } else { '$RhineStage' }
        $stagePercent = [math]::Floor(85 * ($written / $total))
        $publishPercent = 85 + [math]::Floor(14 * ($count / $sorted.Count))
        $removePercent = [math]::Floor(98 * ($count / $sorted.Count))
        $install.Add(('  !insertmacro RhineReport {0} "解压: {1}"' -f $stagePercent, $item))
        $install.Add('  !insertmacro RhineCancelCheck staged')
        $install.Add(('  SetOutPath "{0}"' -f $target))
        $install.Add(('  File "{0}"' -f (ConvertTo-NsisPath (Join-Path $portable $item))))
        $install.Add('  IfErrors failed')
        $publish.Add(('  !insertmacro RhineReport {0} "写入: {1}"' -f $publishPercent, $item))
        $publish.Add(('  !insertmacro RhinePublish "$RhineStage\{0}" "$INSTDIR\{0}"' -f $item))
        $uninstall.Add(('  !insertmacro RhineReport {0} "删除: {1}"' -f $removePercent, $item))
        $uninstall.Add(('  Delete "$INSTDIR\{0}"' -f $item))
        while ($dir) {
            [void]$dirs.Add($dir)
            $dir = [IO.Path]::GetDirectoryName($dir)
        }
        $written += $sizes[$entry]
        ++$count
    }
    $uninstall.Add('  IfErrors unfailed')
    foreach ($dir in ($dirs | Sort-Object { $_.Length } -Descending)) {
        # A directory may still contain user files after all payload files are gone.
        $uninstall.Add(('  RMDir "$INSTDIR\{0}"' -f $dir))
        $uninstall.Add('  ClearErrors')
    }

    $payload = Join-Path $work 'payload.nsh'
    (@('!macro InstallRhinePayload') + $install.ToArray() +
     @('!macroend', '!macro PublishRhinePayload') + $publish.ToArray() +
     @('!macroend', '!macro UninstallRhinePayload') + $uninstall.ToArray() + '!macroend') |
        Set-Content -LiteralPath $payload -Encoding utf8BOM
    $staged = Join-Path $work 'Rhine-M11-Installer.exe'
    $icon = Join-Path $portable 'Rhine-M11.ico'
    $logo = Join-Path $work 'logo.png'
    $ico = [IO.File]::ReadAllBytes($icon)
    $entryCount = [BitConverter]::ToUInt16($ico, 4)
    for ($index = 0; $index -lt $entryCount; ++$index) {
        $entry = 6 + 16 * $index
        if ($ico[$entry] -ne 0 -or $ico[$entry + 1] -ne 0) { continue }
        $length = [BitConverter]::ToUInt32($ico, $entry + 8)
        $offset = [BitConverter]::ToUInt32($ico, $entry + 12)
        if ([Convert]::ToHexString($ico, $offset, 8) -ne '89504E470D0A1A0A') { continue }
        [IO.File]::WriteAllBytes($logo, $ico[$offset..($offset + $length - 1)])
        break
    }
    if (!(Test-Path -LiteralPath $logo)) { throw 'Expected a 256 px PNG frame in the Rhine ICO.' }
    $defines = @(
        "/DRHINE_VERSION=$($manifest.version)", "/DRHINE_OUTPUT=$(ConvertTo-NsisPath $staged)"
        "/DRHINE_ICON=$(ConvertTo-NsisPath $icon)", "/DRHINE_PAYLOAD=$(ConvertTo-NsisPath $payload)"
        "/DRHINE_PLUGIN_DIR=$(ConvertTo-NsisPath $work)", "/DRHINE_REQUIRED=$required"
        "/DRHINE_LOGO=$(ConvertTo-NsisPath $logo)"
    )
    & $Makensis /V3 /WX @defines @testDefinitions (Join-Path $PSScriptRoot 'Rhine-M11.nsi')
    Move-Item -LiteralPath $staged -Destination $output
} finally {
    foreach ($file in (Get-ChildItem -LiteralPath $work -File)) {
        Remove-Item -LiteralPath $file.FullName
    }
    Remove-Item -LiteralPath $work
}
