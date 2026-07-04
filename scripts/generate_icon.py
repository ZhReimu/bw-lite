#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
bw-lite 图标设计与派生脚本

设计理念
========
软件定位：轻量级 Bitwarden SSH Agent —— 从 Vaultwarden 读取 SSH Key，
         暴露给本机 OpenSSH 使用。

视觉概念：钥匙环 + 挂在环上的一把钥匙。
         钥匙环象征"管理多个 SSH Key 的容器"，钥匙象征"被管理的 SSH Key"。
         直接呼应 SSH Agent 的核心功能：密钥管理。

Windows 11 Fluent Design 遵循要点：
  - 几何简洁：仅 1 个底板 + 1 个钥匙环 + 1 把钥匙
  - 正面平视，无透视、无 3D 斜面
  - 受限调色板：Bitwarden 蓝底色 + 纯白主体
  - 主体占画布 ~70%，四周留呼吸空间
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
# Bitwarden 品牌蓝底色：与密码库基因呼应，沉稳且具品牌识别度
COLOR_BG = "#175DDC"  # Bitwarden 蓝
# 纯白主体：钥匙环与钥匙均为白色，最高对比度，在小尺寸下依然清晰
COLOR_FG = "#FFFFFF"


def build_svg(size_px: int) -> str:
    """
    生成指定像素尺寸的 SVG 字符串。

    设计布局（基于 100×100 viewBox，按 size_px 缩放）：
      - 底板：圆角矩形，居中，占画布 75% (即 75×75)，圆角半径 14
              位置 (12.5, 12.5) → (87.5, 87.5)
      - 钥匙环：圆形环，位于底板上半部分居中
                环中心 (50, 38)，外半径 14，内半径 8（环厚度 6）
      - 钥匙：从环底部垂直向下延伸
              钥匙杆 (47-53, 50 → 47-53, 78)，宽度 6
              钥匙齿 1（左侧短齿）：(40-47, 70-76)
              钥匙齿 2（左侧长齿）：(40-47, 74-80)
              钥匙末端圆角

    视觉层次：
      - 钥匙环在上方，象征"密钥容器"
      - 钥匙垂直悬挂在环下方，象征"被管理的密钥"
      - 整体呈垂直对称构图，稳定且有秩序感
    """
    return f'''<svg xmlns="http://www.w3.org/2000/svg"
  width="{size_px}" height="{size_px}" viewBox="0 0 100 100">
  <!-- 透明背景（不绘制矩形，让 alpha=0 透出） -->

  <!-- 底板：圆角矩形，Bitwarden 蓝 -->
  <!-- 占画布 75%，居中，圆角半径 14（占边长 18.67%，符合 Fluent 标准） -->
  <rect x="12.5" y="12.5" width="75" height="75" rx="14" ry="14"
        fill="{COLOR_BG}" />

  <!-- 钥匙环：用 fill-rule="evenodd" 的路径绘制环形 -->
  <!-- 外圆中心 (50, 35) 外半径 13，内圆半径 7，形成厚度 6 的环 -->
  <path d="M 50,22
           A 13,13 0 1,1 49.99,22 Z
           M 50,28
           A 7,7 0 1,0 50.01,28 Z"
        fill="{COLOR_FG}" fill-rule="evenodd" />

  <!-- 钥匙杆：从环底部 (50, 48) 垂直向下到 (50, 78) -->
  <!-- 杆宽度 6，即 x 从 47 到 53 -->
  <rect x="47" y="48" width="6" height="30" rx="1" ry="1"
        fill="{COLOR_FG}" />

  <!-- 钥匙齿 1（较短，靠上）：从杆左侧 (40, 68) 凸出 -->
  <rect x="40" y="68" width="7" height="5" rx="1" ry="1"
        fill="{COLOR_FG}" />

  <!-- 钥匙齿 2（较长，靠下）：从杆左侧 (40, 75) 凸出 -->
  <rect x="40" y="75" width="7" height="6" rx="1" ry="1"
        fill="{COLOR_FG}" />

  <!-- 钥匙末端圆角收尾：杆底部 (47-53, 78) 处用小圆覆盖，让末端略圆润 -->
  <!-- 杆本身已有 rx=1，这里不再额外处理，保持简洁 -->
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
    print(f"设计：钥匙环 + 悬挂钥匙 + Bitwarden 蓝底板")
    print(f"配色：底 {COLOR_BG} / 主体 {COLOR_FG}")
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
