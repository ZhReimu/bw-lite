#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
bw-lite 图标设计与派生脚本

设计理念
========
软件定位：轻量级 Bitwarden SSH Agent —— 从 Vaultwarden 读取 SSH Key，
         暴露给本机 OpenSSH 使用。

视觉概念：SSH 终端提示符 ">" 居于深色圆角矩形底板之上，
         直接呼应 SSH Agent 的核心交互场景（在终端敲 ssh 命令）。

Windows 11 Fluent Design 遵循要点：
  - 几何简洁：仅 1 个底板 + 1 个主体符号
  - 正面平视，无透视、无 3D 斜面
  - 受限调色板：深蓝紫底色 + 纯白主体 + 单一青色强调点
  - 主体占画布 ~65%，四周留呼吸空间
  - 柔和圆角（底板圆角半径 = 边长 × 18.75%，符合 Fluent 标准）
  - 无渐变、无强阴影、无高光，扁平现代
  - 透明背景（RGBA），让系统主题色透出

输出文件
========
  build/appicon.png                       (1024×1024)  主图标源
  internal/app/icon.png                   (512×512)    Go embed，托盘图标
  build/windows/icon.ico                  (多尺寸)     Windows 可执行文件图标
  build/darwin/icons.icns                 (多尺寸)     macOS .app bundle 图标

使用方式
========
  python3 scripts/generate_icon.py

设计稿
======
图标的矢量源定义在本文件 build_svg() 函数中，可视为"图标的源代码"。
修改颜色、形状、比例只需编辑 build_svg()，重新运行本脚本即可。
"""

import os
from io import BytesIO

import cairosvg
from PIL import Image

# 项目根目录
PROJECT_ROOT = os.path.expanduser("~/bw-lite")

# 输出路径
OUTPUT_APPICON = os.path.join(PROJECT_ROOT, "build/appicon.png")
OUTPUT_ICON_PNG = os.path.join(PROJECT_ROOT, "internal/app/icon.png")
OUTPUT_ICO = os.path.join(PROJECT_ROOT, "build/windows/icon.ico")
OUTPUT_ICNS = os.path.join(PROJECT_ROOT, "build/darwin/icons.icns")

# ICO 包含的尺寸（Windows 标准 + 应用图标常用尺寸）
ICO_SIZES = [(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]

# ===== 配色方案 =====
# 深蓝紫底色：稳重、科技感、与 Bitwarden 蓝色基因呼应但更深沉
COLOR_BG = "#1E1B4B"  # #1E1B4B indigo-950 (Tailwind)
# 纯白主体：最高对比度，在小尺寸下依然清晰
COLOR_FG = "#FFFFFF"
# 青色强调点：用于终端光标，是"等待输入"的视觉暗示，呼应 SSH 交互
COLOR_ACCENT = "#22D3EE"  # #22D3EE cyan-400 (Tailwind)


def build_svg(size_px: int) -> str:
    """
    生成指定像素尺寸的 SVG 字符串。

    设计布局（基于 100×100 viewBox，按 size_px 缩放）：
      - 底板：圆角矩形，居中，占画布 75% (即 75×75)，圆角半径 14
              位置 (12.5, 12.5) → (87.5, 87.5)
      - 主体符号：SSH 终端提示符 ">"，由两段折线构成
                  位于底板左上 1/3 处，约占底板宽度的 35%
      - 光标：青色短横线，紧跟 ">" 之后，暗示"等待输入"
    """
    return f'''<svg xmlns="http://www.w3.org/2000/svg"
  width="{size_px}" height="{size_px}" viewBox="0 0 100 100">
  <!-- 透明背景（不绘制矩形，让 alpha=0 透出） -->

  <!-- 底板：圆角矩形，深蓝紫 -->
  <!-- 占画布 75%，居中，圆角半径 14（占边长 18.67%，符合 Fluent 标准） -->
  <rect x="12.5" y="12.5" width="75" height="75" rx="14" ry="14"
        fill="{COLOR_BG}" />

  <!-- 主体：SSH 终端提示符 ">" -->
  <!-- 位于底板左上 1/3 区域，占底板宽度约 30% -->
  <!-- 起点 (28, 38) → 转折 (45, 50) → 终点 (28, 62) -->
  <!-- stroke-linecap="round" stroke-linejoin="round" 让端点圆滑 -->
  <polyline points="28,38 45,50 28,62"
            fill="none" stroke="{COLOR_FG}" stroke-width="6"
            stroke-linecap="round" stroke-linejoin="round" />

  <!-- 光标：青色短横线，紧跟 ">" 之后，暗示"等待输入" -->
  <!-- 位于 ">" 转折点右侧，垂直居中 -->
  <line x1="55" y1="50" x2="68" y2="50"
        stroke="{COLOR_ACCENT}" stroke-width="6"
        stroke-linecap="round" />
</svg>'''


def render_png(size_px: int) -> Image.Image:
    """用 cairosvg 将 SVG 渲染为指定尺寸的 RGBA PNG"""
    svg_str = build_svg(size_px)
    png_bytes = cairosvg.svg2png(
        bytestring=svg_str.encode("utf-8"),
        output_width=size_px,
        output_height=size_px,
    )
    return Image.open(BytesIO(png_bytes)).convert("RGBA")


def generate_appicon():
    """生成 build/appicon.png (1024×1024) — 主图标源"""
    print("生成 build/appicon.png (1024×1024)...")
    img = render_png(1024)
    img.save(OUTPUT_APPICON, "PNG", optimize=True)
    print(f"  ✓ {OUTPUT_APPICON}")
    return img


def generate_icon_png(source_1024: Image.Image):
    """生成 internal/app/icon.png (512×512) — Go embed，托盘图标"""
    print("\n生成 internal/app/icon.png (512×512)...")
    # 直接从 1024 高质量降采样到 512
    icon_512 = source_1024.resize((512, 512), Image.LANCZOS)
    icon_512.save(OUTPUT_ICON_PNG, "PNG", optimize=True)
    print(f"  ✓ {OUTPUT_ICON_PNG}")


def generate_ico():
    """生成 build/windows/icon.ico (多尺寸)"""
    print(f"\n生成 build/windows/icon.ico (尺寸: {[s[0] for s in ICO_SIZES]})...")
    # PIL 保存 ICO：传入一张大图 + sizes 列表，PIL 自动缩放到各尺寸
    # 用 256×256 作为基准（ICO 最大标准尺寸）
    icon_256 = render_png(256)
    icon_256.save(
        OUTPUT_ICO,
        format="ICO",
        sizes=ICO_SIZES,
    )
    print(f"  ✓ {OUTPUT_ICO}")


def generate_icns():
    """生成 build/darwin/icons.icns (多尺寸)"""
    print("\n生成 build/darwin/icons.icns...")
    # PIL 保存 ICNS：传入一张 1024×1024 大图，PIL 自动生成所有标准尺寸
    icon_1024 = render_png(1024)
    icon_1024.save(
        OUTPUT_ICNS,
        format="ICNS",
    )
    print(f"  ✓ {OUTPUT_ICNS}")


def main():
    os.chdir(PROJECT_ROOT)

    print("=" * 60)
    print("bw-lite 图标生成")
    print("=" * 60)
    print(f"设计：SSH 终端提示符 + 深蓝紫底板 + 青色光标")
    print(f"配色：底 {COLOR_BG} / 主 {COLOR_FG} / 强调 {COLOR_ACCENT}")
    print()

    # 1. 生成主图标源
    source = generate_appicon()

    # 2. 派生各平台图标
    generate_icon_png(source)
    generate_ico()
    generate_icns()

    print("\n" + "=" * 60)
    print("所有图标已生成完毕")
    print("=" * 60)
    print("\n设计稿定义在 scripts/generate_icon.py 的 build_svg() 函数中。")
    print("修改配色或形状只需编辑该函数，重新运行本脚本即可：")
    print("  python3 scripts/generate_icon.py")


if __name__ == "__main__":
    main()
