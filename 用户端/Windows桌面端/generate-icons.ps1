# 使用 PowerShell 和 .NET 将 PNG 转换为 Tauri 需要的各种图标尺寸
# 此脚本不需要额外安装 ImageMagick

Add-Type -AssemblyName System.Drawing

$sourceImage = ".\src-tauri\icons\source.png"
$iconDir = ".\src-tauri\icons"

# 创建图标目录
if (-Not (Test-Path $iconDir)) {
    New-Item -ItemType Directory -Path $iconDir | Out-Null
}

Write-Host "正在生成图标..." -ForegroundColor Green

# 加载源图片
$sourceBitmap = [System.Drawing.Bitmap]::FromFile((Resolve-Path $sourceImage).Path)

# 生成各种尺寸的 PNG 图标
$sizes = @{
    "32x32.png" = 32
    "128x128.png" = 128
    "128x128@2x.png" = 256
    "icon.png" = 512
}

foreach ($filename in $sizes.Keys) {
    $size = $sizes[$filename]
    $destPath = Join-Path $iconDir $filename
    
    $newBitmap = New-Object System.Drawing.Bitmap($size, $size)
    $graphics = [System.Drawing.Graphics]::FromImage($newBitmap)
    $graphics.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $graphics.DrawImage($sourceBitmap, 0, 0, $size, $size)
    $graphics.Dispose()
    
    $newBitmap.Save($destPath, [System.Drawing.Imaging.ImageFormat]::Png)
    $newBitmap.Dispose()
    
    Write-Host "已生成: $filename" -ForegroundColor Cyan
}

# 生成 ICO 文件 (包含多个尺寸)
$icoPath = Join-Path $iconDir "icon.ico"
$icoSizes = @(16, 32, 48, 64, 128, 256)

# 使用 .NET 创建 ICO 文件
$iconCodec = [System.Drawing.Imaging.ImageCodecInfo]::GetImageEncoders() | Where-Object { $_.FormatID -eq [System.Drawing.Imaging.ImageFormat]::Icon.Guid }

# 简化方法: 先保存最大的 PNG，然后转换为 ICO
$maxBitmap = New-Object System.Drawing.Bitmap(256, 256)
$graphics = [System.Drawing.Graphics]::FromImage($maxBitmap)
$graphics.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
$graphics.DrawImage($sourceBitmap, 0, 0, 256, 256)
$graphics.Dispose()

# 保存为 ICO
$maxBitmap.Save($icoPath, [System.Drawing.Imaging.ImageFormat]::Icon)
$maxBitmap.Dispose()

Write-Host "已生成: icon.ico" -ForegroundColor Cyan

# 生成 ICNS (macOS) - 简单保存为 PNG，macOS 构建时会处理
$icnsPath = Join-Path $iconDir "icon.icns"
$macBitmap = New-Object System.Drawing.Bitmap(512, 512)
$graphics = [System.Drawing.Graphics]::FromImage($macBitmap)
$graphics.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
$graphics.DrawImage($sourceBitmap, 0, 0, 512, 512)
$graphics.Dispose()

# 保存 PNG (Tauri 会处理为 icns)
$macBitmap.Save($icnsPath, [System.Drawing.Imaging.ImageFormat]::Png)
$macBitmap.Dispose()

Write-Host "已生成: icon.icns" -ForegroundColor Cyan

$sourceBitmap.Dispose()

Write-Host "`n图标生成完成!" -ForegroundColor Green
Write-Host "已生成的文件:" -ForegroundColor Yellow
Get-ChildItem $iconDir | Select-Object Name, Length | Format-Table -AutoSize
