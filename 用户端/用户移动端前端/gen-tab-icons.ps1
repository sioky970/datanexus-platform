Add-Type -AssemblyName System.Drawing

$fontPath = "d:\工程\电商AI系统\电商AI客户端\static\fonts\uniicons.ttf"
$outDir = "d:\工程\电商AI系统\电商AI客户端\static\tab"

# Copy font to temp path to avoid Chinese path issues
$tempFont = Join-Path $env:TEMP "uniicons.ttf"
Copy-Item -Path $fontPath -Destination $tempFont -Force

$pfc = New-Object System.Drawing.Text.PrivateFontCollection
$pfc.AddFontFile($tempFont)
$fontFamily = $pfc.Families[0]

Write-Host "Loaded font: $($fontFamily.Name)"

# icon mapping: name => [normalUnicode, activeUnicode]
# normal = outline, active = filled
$icons = @(
    @{ name="chat";      normal=0xe65d; active=0xe659 },  # chat / chat-filled
    @{ name="dashboard"; normal=0xe662; active=0xe663 },  # home / home-filled
    @{ name="store";     normal=0xe62f; active=0xe6cd },  # shop / shop-filled
    @{ name="report";    normal=0xe65f; active=0xe660 },  # flag / flag-filled
    @{ name="profile";   normal=0xe699; active=0xe69d }   # person / person-filled
)

$size = 81
$fontSize = 54

$sf = New-Object System.Drawing.StringFormat
$sf.Alignment = [System.Drawing.StringAlignment]::Center
$sf.LineAlignment = [System.Drawing.StringAlignment]::Center
$rect = New-Object System.Drawing.RectangleF(0, 0, $size, $size)

$normalColor = [System.Drawing.Color]::FromArgb(107, 114, 128)   # #6b7280
$activeColor = [System.Drawing.Color]::FromArgb(99, 102, 241)    # #6366f1

# Use temp dir for output then copy back
$tempOutDir = Join-Path $env:TEMP "tab_icons"
if (!(Test-Path $tempOutDir)) { New-Item -ItemType Directory -Path $tempOutDir | Out-Null }

foreach ($item in $icons) {
    $iconName = $item.name

    # --- Normal (outline, gray) ---
    $bmp = New-Object System.Drawing.Bitmap($size, $size)
    $bmp.SetResolution(96, 96)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
    $g.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAliasGridFit
    $g.Clear([System.Drawing.Color]::Transparent)
    $font = New-Object System.Drawing.Font($fontFamily, $fontSize, [System.Drawing.FontStyle]::Regular, [System.Drawing.GraphicsUnit]::Pixel)
    $brush = New-Object System.Drawing.SolidBrush($normalColor)
    $charStr = [char]$item.normal
    $g.DrawString($charStr, $font, $brush, $rect, $sf)
    $g.Dispose()
    $brush.Dispose()
    $font.Dispose()
    $tempFile = Join-Path $tempOutDir "$iconName.png"
    $bmp.Save($tempFile, [System.Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
    $destFile = Join-Path $outDir "$iconName.png"
    Copy-Item -Path $tempFile -Destination $destFile -Force
    Write-Host "Generated: $destFile"

    # --- Active (filled, purple) ---
    $bmp = New-Object System.Drawing.Bitmap($size, $size)
    $bmp.SetResolution(96, 96)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
    $g.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAliasGridFit
    $g.Clear([System.Drawing.Color]::Transparent)
    $font = New-Object System.Drawing.Font($fontFamily, $fontSize, [System.Drawing.FontStyle]::Regular, [System.Drawing.GraphicsUnit]::Pixel)
    $brush = New-Object System.Drawing.SolidBrush($activeColor)
    $charStr = [char]$item.active
    $g.DrawString($charStr, $font, $brush, $rect, $sf)
    $g.Dispose()
    $brush.Dispose()
    $font.Dispose()
    $tempFile = Join-Path $tempOutDir "${iconName}_active.png"
    $bmp.Save($tempFile, [System.Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
    $destFile = Join-Path $outDir "${iconName}_active.png"
    Copy-Item -Path $tempFile -Destination $destFile -Force
    Write-Host "Generated: $destFile"
}

$pfc.Dispose()
Remove-Item $tempFont -Force -ErrorAction SilentlyContinue
Write-Host "`nAll tab icons generated successfully!"
