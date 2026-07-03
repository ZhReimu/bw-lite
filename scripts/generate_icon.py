#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
bw-lite 图标派生脚本

以 build/appicon.png (1024×1024 RGBA) 为唯一输入，
派生出各平台所需的图标文件：

  internal/app/icon.png                  (512×512)  Go embed 用，托盘图标
  build/windows/icon.ico                 (多尺寸)   Windows 可执行文件图标
  build/darwin/icons.icns                (多尺寸)   macOS .app bundle 图标

设计原则：
  - 单一事实源：用户只需维护 build/appicon.png
  - 不重新设计图标，只做尺寸/格式转换
  - 保持透明背景（RGBA 模式）
  - 多尺寸使用 Lanczos 高质量降采样

使用方式：
  python3 scripts/generate_icon.py

前置条件：
  build/appicon.png 必须存在且为 1024×1024 RGBA PNG
"""

import os
import sys
from PIL import Image

# 项目根目录
PROJECT_ROOT = os.path.expanduser("~/bw-lite")

# 输入源（单一事实源）
SOURCE_ICON = os.path.join(PROJECT_ROOT, "build/appicon.png")

# 输出目标
OUTPUT_ICON_PNG = os.path.join(PROJECT_ROOT, "internal/app/icon.png")
OUTPUT_ICO = os.path.join(PROJECT_ROOT, "build/windows/icon.ico")
OUTPUT_ICNS = os.path.join(PROJECT_ROOT, "build/darwin/icons.icns")

# ICO 包含的尺寸（Windows 标准 + 应用图标常用尺寸）
ICO_SIZES = [(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]


def load_source():
    """加载源图标，校验尺寸和模式"""
    if not os.path.exists(SOURCE_ICON):
        print(f"错误: 源图标不存在: {SOURCE_ICON}", file=sys.stderr)
        sys.exit(1)

    img = Image.open(SOURCE_ICON)
    print(f"源图标: {SOURCE_ICON}")
    print(f"  尺寸: {img.size}, 模式: {img.mode}")

    if img.size != (1024, 1024):
        print(f"警告: 源图标尺寸不是 1024×1024，当前为 {img.size}", file=sys.stderr)
        print("      建议提供 1024×1024 的源图标以获得最佳质量", file=sys.stderr)

    # 强制转换为 RGBA（确保透明通道）
    if img.mode != "RGBA":
        print(f"  转换模式: {img.mode} → RGBA")
        img = img.convert("RGBA")

    return img


def resize_to(img, size):
    """高质量缩放到指定尺寸（Lanczos 降采样）"""
    if img.size == (size, size):
        return img.copy()
    return img.resize((size, size), Image.LANCZOS)


def generate_icon_png(source):
    """生成 internal/app/icon.png (512×512)"""
    print("\n生成 internal/app/icon.png (512×512)...")
    icon_512 = resize_to(source, 512)
    icon_512.save(OUTPUT_ICON_PNG, "PNG", optimize=True)
    print(f"  ✓ {OUTPUT_ICON_PNG}")


def generate_ico(source):
    """生成 build/windows/icon.ico (多尺寸)"""
    print(f"\n生成 build/windows/icon.ico (尺寸: {[s[0] for s in ICO_SIZES]})...")
    # PIL 保存 ICO：传入一张大图 + sizes 列表，PIL 自动缩放到各尺寸
    # 用 256×256 作为基准（ICO 最大标准尺寸）
    icon_256 = resize_to(source, 256)
    icon_256.save(
        OUTPUT_ICO,
        format="ICO",
        sizes=ICO_SIZES,
    )
    print(f"  ✓ {OUTPUT_ICO}")


def generate_icns(source):
    """生成 build/darwin/icons.icns (多尺寸)"""
    print("\n生成 build/darwin/icons.icns...")
    # PIL 保存 ICNS：传入一张 1024×1024 大图，PIL 自动生成所有标准尺寸
    # PIL 要求输入尺寸必须是 ICNS 支持的尺寸之一（512 或 1024）
    if source.size != (1024, 1024):
        icon_1024 = resize_to(source, 1024)
    else:
        icon_1024 = source
    icon_1024.save(
        OUTPUT_ICNS,
        format="ICNS",
    )
    print(f"  ✓ {OUTPUT_ICNS}")


def main():
    os.chdir(PROJECT_ROOT)

    # 1. 加载源图标
    source = load_source()

    # 2. 派生各平台图标
    generate_icon_png(source)
    generate_ico(source)
    generate_icns(source)

    print("\n所有派生图标已生成完毕。")
    print("\n提示: 若要修改图标，只需更新 build/appicon.png，然后重新运行本脚本:")
    print("  python3 scripts/generate_icon.py")


if __name__ == "__main__":
    main()
