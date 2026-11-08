"""
使用 Python 和 Pillow 生成 Tauri 需要的各种图标尺寸
需要先安装: pip install Pillow
"""
from PIL import Image
import os

# 源文件路径
source_image = os.path.join("src-tauri", "icons", "source.png")
icon_dir = os.path.join("src-tauri", "icons")

# 确保源文件存在
if not os.path.exists(source_image):
    print(f"错误: 找不到源文件 {source_image}")
    exit(1)

print("正在生成图标...")

# 打开源图片
img = Image.open(source_image)

# 生成各种尺寸的 PNG 图标
sizes = {
    "32x32.png": 32,
    "128x128.png": 128,
    "128x128@2x.png": 256,
    "icon.png": 512,
}

for filename, size in sizes.items():
    resized = img.resize((size, size), Image.LANCZOS)
    output_path = os.path.join(icon_dir, filename)
    resized.save(output_path, "PNG")
    print(f"已生成: {filename}")

# 生成 ICO 文件 (包含多个尺寸)
ico_path = os.path.join(icon_dir, "icon.ico")
ico_sizes = [(16, 16), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]
img.save(ico_path, format="ICO", sizes=ico_sizes)
print(f"已生成: icon.ico")

# 生成 ICNS (macOS)
icns_path = os.path.join(icon_dir, "icon.icns")
img.save(icns_path, format="ICNS")
print(f"已生成: icon.icns")

print("\n图标生成完成!")
print("\n已生成的文件:")
for f in os.listdir(icon_dir):
    if f.startswith("32x") or f.startswith("128x") or f.startswith("icon."):
        file_path = os.path.join(icon_dir, f)
        size = os.path.getsize(file_path)
        print(f"  {f}: {size:,} bytes")
