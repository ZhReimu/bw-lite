#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""bw-lite 图标派生脚本。

唯一图像源：build/appicon.svg

低分辨率 Windows 图标不要从 1024px 位图缩小，而是逐尺寸直接渲染 SVG。
这样 16/20/24/32px 的 ICO 子图由矢量源生成，托盘显示会更清晰。

输出文件：
  build/appicon.png                       (1024x1024)  主图标源
  internal/app/icon.png                   (512x512)    Go embed 图标资源
  internal/app/tray_icon.png              (32x32)      非 Windows 托盘 PNG
  internal/app/tray_icon.ico              (多尺寸)     Windows 托盘图标
  build/windows/icon.ico                  (多尺寸)     Windows 可执行文件图标
  build/darwin/icons.icns                 (多尺寸)     macOS .app bundle 图标
"""

import os
from io import BytesIO

import cairosvg
from PIL import Image

PROJECT_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))

SOURCE_SVG = os.path.join(PROJECT_ROOT, "build/appicon.svg")
OUTPUT_APPICON = os.path.join(PROJECT_ROOT, "build/appicon.png")
OUTPUT_ICON_PNG = os.path.join(PROJECT_ROOT, "internal/app/icon.png")
OUTPUT_TRAY_PNG = os.path.join(PROJECT_ROOT, "internal/app/tray_icon.png")
OUTPUT_TRAY_ICO = os.path.join(PROJECT_ROOT, "internal/app/tray_icon.ico")
OUTPUT_ICO = os.path.join(PROJECT_ROOT, "build/windows/icon.ico")
OUTPUT_ICNS = os.path.join(PROJECT_ROOT, "build/darwin/icons.icns")

# Windows small icon 常见 DPI 会请求 16/20/24/32/40px；标准 ICO 最大子图为 256px。
ICO_SIZES = (16, 20, 24, 32, 40, 48, 64, 128, 256)


def render_svg(size_px: int) -> Image.Image:
    png_bytes = cairosvg.svg2png(
        url=SOURCE_SVG,
        output_width=size_px,
        output_height=size_px,
    )
    return Image.open(BytesIO(png_bytes)).convert("RGBA")


def save_png(path: str, size_px: int) -> None:
    render_svg(size_px).save(path, "PNG", optimize=True)


def save_ico(path: str) -> None:
    images = [render_svg(size) for size in ICO_SIZES]
    largest = images[-1]
    largest.save(
        path,
        format="ICO",
        sizes=[(size, size) for size in ICO_SIZES],
        append_images=images[:-1],
    )


def main() -> None:
    os.chdir(PROJECT_ROOT)

    print("=" * 60)
    print("bw-lite 图标生成")
    print("=" * 60)
    print(f"矢量源：{SOURCE_SVG}")

    print("\n生成 build/appicon.png (1024x1024)...")
    save_png(OUTPUT_APPICON, 1024)
    print(f"  OK {OUTPUT_APPICON}")

    print("\n生成 internal/app/icon.png (512x512)...")
    save_png(OUTPUT_ICON_PNG, 512)
    print(f"  OK {OUTPUT_ICON_PNG}")

    print("\n生成 internal/app/tray_icon.png (32x32, 非 Windows 托盘 PNG)...")
    save_png(OUTPUT_TRAY_PNG, 32)
    print(f"  OK {OUTPUT_TRAY_PNG}")

    print(f"\n生成 internal/app/tray_icon.ico (尺寸: {list(ICO_SIZES)})...")
    save_ico(OUTPUT_TRAY_ICO)
    print(f"  OK {OUTPUT_TRAY_ICO}")

    print(f"\n生成 build/windows/icon.ico (尺寸: {list(ICO_SIZES)})...")
    save_ico(OUTPUT_ICO)
    print(f"  OK {OUTPUT_ICO}")

    print("\n生成 build/darwin/icons.icns...")
    render_svg(1024).save(OUTPUT_ICNS, format="ICNS")
    print(f"  OK {OUTPUT_ICNS}")

    print("\n" + "=" * 60)
    print("所有图标已生成完毕")
    print("=" * 60)


if __name__ == "__main__":
    main()
