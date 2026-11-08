#!/usr/bin/env python3
"""
OCR Sidecar for DataNexus
通过 stdin 接收 base64 编码的 PNG 图像，使用 RapidOCR 识别文字，
将结果 JSON（字符串列表）输出到 stdout。

输入格式：一行 base64 字符串（PNG bytes）
输出格式：JSON 字符串数组，每个元素为一行识别文字
"""

import sys
import base64
import json

# Windows 下强制 stdout/stderr 使用 UTF-8，避免 GBK 编码报错
if sys.platform == "win32":
    import io
    sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8")
    sys.stderr = io.TextIOWrapper(sys.stderr.buffer, encoding="utf-8")

# 顶部导入，确保 PyInstaller --collect-all 和直接运行都能正确找到依赖
try:
    from rapidocr_onnxruntime import RapidOCR
except ImportError as e:
    print(json.dumps({"error": f"rapidocr_onnxruntime 导入失败: {e}\n请执行: pip install rapidocr-onnxruntime"}),
          file=sys.stderr, flush=True)
    sys.exit(1)


def main():
    # 读取 stdin 中的 base64 字符串
    b64_data = sys.stdin.readline().strip()
    if not b64_data:
        print(json.dumps([]), flush=True)
        return

    # base64 解码为 PNG bytes
    try:
        png_bytes = base64.b64decode(b64_data)
    except Exception as e:
        print(json.dumps({"error": f"base64 decode failed: {e}"}), file=sys.stderr, flush=True)
        sys.exit(1)

    # 使用 RapidOCR 识别
    try:
        ocr = RapidOCR()
        result, _ = ocr(png_bytes)
    except Exception as e:
        print(json.dumps({"error": f"OCR failed: {e}"}), file=sys.stderr, flush=True)
        sys.exit(1)

    # 提取文字列表
    texts = []
    if result:
        for item in result:
            # item 格式: [bbox, text, confidence]
            if len(item) >= 2:
                texts.append(str(item[1]))

    # 输出 JSON 到 stdout
    print(json.dumps(texts, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    main()
