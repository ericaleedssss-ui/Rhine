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

function Write-ButtonBitmap([string]$Path, [string]$Caption, [string]$Style) {
    $width, $height, $size, $diameter = switch ($Style) {
        primary { 440, 76, 28, 76 }
        secondary { 180, 46, 23, 28 }
        default { 220, 46, 22, 0 }
    }
    $bitmap = [Drawing.Bitmap]::new($width, $height, [Drawing.Imaging.PixelFormat]::Format24bppRgb)
    $canvas = [Drawing.Graphics]::FromImage($bitmap)
    $weight = if ($Style -eq 'primary') { [Drawing.FontStyle]::Bold } else { [Drawing.FontStyle]::Regular }
    $font = [Drawing.Font]::new('Microsoft YaHei UI', $size, $weight, [Drawing.GraphicsUnit]::Pixel)
    $format = [Drawing.StringFormat]::new()
    $format.Alignment = $format.LineAlignment = [Drawing.StringAlignment]::Center
    $pill = [Drawing.Drawing2D.GraphicsPath]::new()
    $bounds = [Drawing.RectangleF]::new(0, 0, $width, $height)
    $orange = [Drawing.Drawing2D.LinearGradientBrush]::new($bounds, [Drawing.Color]::FromArgb(255, 127, 82),
        [Drawing.Color]::FromArgb(255, 107, 61), [Drawing.Drawing2D.LinearGradientMode]::Horizontal)
    $neutral = [Drawing.SolidBrush]::new([Drawing.Color]::FromArgb(235, 228, 219))
    $inkColor = if ($Style -eq 'primary') { [Drawing.Color]::FromArgb(28, 29, 33) } else { [Drawing.Color]::FromArgb(86, 75, 68) }
    $ink = [Drawing.SolidBrush]::new($inkColor)
    $chevron = [Drawing.Pen]::new($inkColor, 2)
    $chevron.StartCap = $chevron.EndCap = [Drawing.Drawing2D.LineCap]::Round
    try {
        $canvas.Clear([Drawing.Color]::FromArgb(250, 247, 242))
        $canvas.SmoothingMode = [Drawing.Drawing2D.SmoothingMode]::AntiAlias
        $canvas.TextRenderingHint = [Drawing.Text.TextRenderingHint]::AntiAliasGridFit
        if ($diameter) {
            $pill.AddArc(0, 0, $diameter, $diameter, 180, 90)
            $pill.AddArc(($width - $diameter), 0, $diameter, $diameter, 270, 90)
            $pill.AddArc(($width - $diameter), ($height - $diameter), $diameter, $diameter, 0, 90)
            $pill.AddArc(0, ($height - $diameter), $diameter, $diameter, 90, 90)
            $pill.CloseFigure()
            $fill = if ($Style -eq 'primary') { $orange } else { $neutral }
            $canvas.FillPath($fill, $pill)
        }
        if ($Style -in 'open', 'closed') {
            $bounds.Width -= 30
            $edge, $tip = if ($Style -eq 'open') { 26, 20 } else { 20, 26 }
            $canvas.DrawLines($chevron, [Drawing.Point[]]@(
                [Drawing.Point]::new(151, $edge), [Drawing.Point]::new(157, $tip), [Drawing.Point]::new(163, $edge)
            ))
        }
        $canvas.DrawString($Caption, $font, $ink, $bounds, $format)
        $bitmap.Save($Path, [Drawing.Imaging.ImageFormat]::Bmp)
    } finally {
        foreach ($object in @($chevron, $ink, $neutral, $orange, $pill, $format, $font, $canvas, $bitmap)) { $object.Dispose() }
    }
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
    $icon = Join-Path $portable 'Rhine-M11.ico'
    Write-ButtonBitmap (Join-Path $work 'install.bmp') '立即安装' 'primary'
    Write-ButtonBitmap (Join-Path $work 'finish.bmp') '打开 Rhine' 'primary'
    Write-ButtonBitmap (Join-Path $work 'options-open.bmp') '安装选项' 'open'
    Write-ButtonBitmap (Join-Path $work 'options-closed.bmp') '安装选项' 'closed'
    Write-ButtonBitmap (Join-Path $work 'browse.bmp') '浏览…' 'secondary'
    Write-ButtonBitmap (Join-Path $work 'done.bmp') '完成' 'link'
    & $Makensis /V3 /WX "/DRHINE_VERSION=$($manifest.version)" "/DRHINE_OUTPUT=$(ConvertTo-NsisPath $staged)" "/DRHINE_ICON=$(ConvertTo-NsisPath $icon)" "/DRHINE_PAYLOAD=$(ConvertTo-NsisPath $payload)" "/DRHINE_ART=$(ConvertTo-NsisPath $work)" (Join-Path $PSScriptRoot 'Rhine-M11.nsi')
    Move-Item -LiteralPath $staged -Destination $output
} finally {
    foreach ($name in @('payload.nsh', 'Rhine-M11-Installer.exe', 'install.bmp', 'finish.bmp', 'options-open.bmp', 'options-closed.bmp', 'browse.bmp', 'done.bmp')) {
        $path = Join-Path $work $name
        if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path }
    }
    Remove-Item -LiteralPath $work
}

