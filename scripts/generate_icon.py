#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
bw-lite 图标生成脚本

设计理念：
- 透明背景，只有主体图标本体
- 现代 Windows 11 风格（Fluent Design 启发）：圆角、扁平、几何感强
- 主体：盾牌（代表安全/Bitwarden 基因）+ 内嵌钥匙（代表 SSH Agent 功能）
- 配色：深蓝到青色的对角线渐变（科技感），钥匙用对比色（暖金色/白色）
- 4 倍超采样 + Lanczos 降采样，保证多尺寸下都锐利清晰

输出文件：
  build/appicon.png                       (1024×1024)
  internal/app/icon.png                   (512×512)
  frontend/src/assets/images/logo-universal.png (1024×1024)
  build/windows/icon.ico                  (多尺寸: 16/24/32/48/64/128/256)
  build/darwin/icons.icns                 (多尺寸: 16/32/64/128/256/512/1024)
"""

import math
import os
from PIL import Image, ImageDraw, ImageFilter

# 4 倍超采样倍率
SS = 4
CANVAS = 1024 * SS  # 4096

# 配色方案（参考 Windows 11 Fluent Design + Bitwarden 蓝）
# 盾牌渐变：从左上角深蓝到右下角亮青
GRAD_TOP_LEFT = (30, 64, 175)      # #1E40AF 深蓝
GRAD_BOTTOM_RIGHT = (6, 182, 212)  # #06B6D4 亮青
# 钥匙主色：暖金色（与蓝青形成强对比，识别度高）
KEY_COLOR = (251, 191, 36)         # #FBBF24 琥珀金
KEY_HIGHLIGHT = (254, 243, 199)    # 高光
# 钥匙齿凹槽阴影
KEY_SHADOW = (180, 83, 9)


def lerp_color(c1, c2, t):
    """线性插值两个颜色"""
    return tuple(int(c1[i] + (c2[i] - c1[i]) * t) for i in range(3))


def draw_gradient_shield(size):
    """
    绘制带对角线渐变的圆角盾牌。
    使用扫描线填充，每行根据 y 计算渐变颜色。
    返回 (渐变盾牌 RGBA 图, 盾牌 mask)
    """
    w, h = size, size
    cx = w / 2

    # 盾牌路径参数（基于画布比例）
    # 顶部宽度占 75%，盾牌整体占画布约 80%
    top_y = h * 0.10
    top_w = w * 0.75
    top_left_x = cx - top_w / 2
    top_right_x = cx + top_w / 2
    top_radius = w * 0.08  # 顶部圆角

    # 盾牌底部尖角位置
    bottom_y = h * 0.92
    bottom_mid_y = h * 0.72  # 两侧曲线开始向中心收拢的转折点

    # 使用 mask 方式：先在 mask 上画盾牌形状，再用渐变填充
    mask = Image.new("L", (w, h), 0)
    mask_draw = ImageDraw.Draw(mask)

    # 盾牌顶部的两个圆角矩形顶边
    # 用一个圆角矩形作为盾牌的上半部分（包含顶部圆角）
    upper_rect = [
        top_left_x,
        top_y,
        top_right_x,
        bottom_mid_y + top_radius,
    ]
    mask_draw.rounded_rectangle(
        upper_rect, radius=top_radius, fill=255, corners=(True, True, False, False)
    )

    # 下半部分：从 bottom_mid_y 开始，两侧向中心收拢，到底部尖角
    # 用二次贝塞尔曲线绘制
    left_curve_points = []
    right_curve_points = []
    steps = 60
    for i in range(steps + 1):
        t = i / steps
        start_x = top_left_x + top_radius
        start_y = bottom_mid_y
        ctrl_x = start_x
        ctrl_y = bottom_y * 0.92
        end_x = cx
        end_y = bottom_y
        x = (1 - t) ** 2 * start_x + 2 * (1 - t) * t * ctrl_x + t ** 2 * end_x
        y = (1 - t) ** 2 * start_y + 2 * (1 - t) * t * ctrl_y + t ** 2 * end_y
        left_curve_points.append((x, y))

        start_x_r = top_right_x - top_radius
        ctrl_x_r = start_x_r
        x_r = (1 - t) ** 2 * start_x_r + 2 * (1 - t) * t * ctrl_x_r + t ** 2 * end_x
        right_curve_points.append((x_r, y))

    polygon = left_curve_points + list(reversed(right_curve_points))
    mask_draw.polygon(polygon, fill=255)

    # 平滑 mask 边缘（轻微模糊，抗锯齿）
    mask = mask.filter(ImageFilter.GaussianBlur(radius=w * 0.003))

    # 生成对角线渐变图
    grad = Image.new("RGB", (w, h))
    grad_pixels = grad.load()
    for y in range(h):
        for x in range(w):
            t = (x + y) / (w + h)
            grad_pixels[x, y] = lerp_color(GRAD_TOP_LEFT, GRAD_BOTTOM_RIGHT, t)

    # 用 mask 合成
    result = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    result.paste(grad, (0, 0), mask)
    return result, mask


def draw_key(size):
    """
    绘制一把现代化的钥匙图标。
    设计：圆形钥匙头 + 矩形钥匙杆 + 两个齿
    旋转 -45 度（钥匙头在左上，齿在右下），与盾牌对角线渐变方向呼应。
    """
    w, h = size, size
    # 在独立画布上画钥匙，然后旋转
    # 钥匙原始方向：水平，钥匙头在左
    key_w = int(w * 0.62)
    key_h = int(h * 0.20)
    pad = max(key_w, key_h)  # 留出旋转后的空间

    canvas_size = key_w + pad * 2
    img = Image.new("RGBA", (canvas_size, canvas_size), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)

    cx = canvas_size // 2
    cy = canvas_size // 2

    # 钥匙头：圆形（外环 + 内孔）
    head_r = key_h // 2
    head_cx = cx - key_w // 4
    head_cy = cy

    # 外圆（金色实心）
    draw.ellipse(
        [head_cx - head_r, head_cy - head_r, head_cx + head_r, head_cy + head_r],
        fill=KEY_COLOR + (255,),
    )

    # 高光：左上角小圆
    highlight_r = int(head_r * 0.35)
    draw.ellipse(
        [
            head_cx - head_r * 0.5 - highlight_r,
            head_cy - head_r * 0.5 - highlight_r,
            head_cx - head_r * 0.5 + highlight_r,
            head_cy - head_r * 0.5 + highlight_r,
        ],
        fill=KEY_HIGHLIGHT + (200,),
    )

    # 内孔（透明，用 mask 抠掉）
    hole_r = int(head_r * 0.40)
    # 用 RGBA(0,0,0,0) 覆盖
    draw.ellipse(
        [head_cx - hole_r, head_cy - hole_r, head_cx + hole_r, head_cy + hole_r],
        fill=(0, 0, 0, 0),
    )

    # 钥匙杆：从钥匙头右侧延伸出去
    shaft_y_top = cy - int(key_h * 0.18)
    shaft_y_bottom = cy + int(key_h * 0.18)
    shaft_x_start = head_cx + head_r - int(key_h * 0.05)  # 与钥匙头略重叠
    shaft_x_end = cx + key_w // 2

    # 杆主体
    draw.rounded_rectangle(
        [shaft_x_start, shaft_y_top, shaft_x_end, shaft_y_bottom],
        radius=int(key_h * 0.10),
        fill=KEY_COLOR + (255,),
    )

    # 钥匙齿 1（靠近末端，较短）
    tooth1_w = int(key_h * 0.18)
    tooth1_h = int(key_h * 0.45)
    tooth1_x = shaft_x_end - int(key_w * 0.18)
    draw.rounded_rectangle(
        [
            tooth1_x,
            shaft_y_bottom - int(key_h * 0.05),
            tooth1_x + tooth1_w,
            shaft_y_bottom + tooth1_h,
        ],
        radius=int(key_h * 0.06),
        fill=KEY_COLOR + (255,),
    )

    # 钥匙齿 2（最末端，较长）
    tooth2_w = int(key_h * 0.20)
    tooth2_h = int(key_h * 0.65)
    tooth2_x = shaft_x_end - int(key_w * 0.05)
    draw.rounded_rectangle(
        [
            tooth2_x,
            shaft_y_bottom - int(key_h * 0.05),
            tooth2_x + tooth2_w,
            shaft_y_bottom + tooth2_h,
        ],
        radius=int(key_h * 0.06),
        fill=KEY_COLOR + (255,),
    )

    # 末端圆角收尾（杆的右端略圆）
    end_r = int(key_h * 0.18)
    draw.ellipse(
        [
            shaft_x_end - end_r,
            cy - end_r,
            shaft_x_end + end_r,
            cy + end_r,
        ],
        fill=KEY_COLOR + (255,),
    )

    # 旋转 -45 度（钥匙头朝向左上），并缩放到目标尺寸
    rotated = img.rotate(-45, resample=Image.BICUBIC, expand=False)
    if rotated.size != (w, h):
        rotated = rotated.resize((w, h), Image.LANCZOS)

    return rotated


def add_inner_shadow(img, mask, blur_radius, opacity):
    """给盾牌内部添加内阴影，增强立体感"""
    # 取 mask 的反相，模糊后作为阴影
    inverted = Image.new("L", mask.size, 0)
    inverted_pixels = inverted.load()
    mask_pixels = mask.load()
    for y in range(mask.size[1]):
        for x in range(mask.size[0]):
            inverted_pixels[x, y] = 255 - mask_pixels[x, y]
    # 模糊反相 mask
    shadow_mask = inverted.filter(ImageFilter.GaussianBlur(radius=blur_radius))
    # 内阴影通常是深色，叠加在原图上
    shadow = Image.new("RGBA", img.size, (0, 0, 0, 0))
    shadow_pixels = shadow.load()
    sm_pixels = shadow_mask.load()
    for y in range(img.size[1]):
        for x in range(img.size[0]):
            sm = sm_pixels[x, y]
            if sm > 0:
                # 内阴影颜色：深蓝黑色
                shadow_pixels[x, y] = (0, 0, 0, int(sm * opacity / 255))
    return Image.alpha_composite(img, shadow)


def generate_icon(size):
    """生成指定尺寸的图标"""
    s = size * SS
    # 1. 绘制盾牌（含渐变）
    shield, shield_mask = draw_gradient_shield(s)

    # 2. 绘制钥匙
    key = draw_key(s)

    # 3. 合成：盾牌在下，钥匙在上
    result = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    result = Image.alpha_composite(result, shield)
    result = Image.alpha_composite(result, key)

    # 4. 降采样到目标尺寸（Lanczos 高质量）
    result = result.resize((size, size), Image.LANCZOS)

    return result


def main():
    # 切换到项目根目录
    project_root = os.path.expanduser("~/bw-lite")
    os.chdir(project_root)

    # 生成 1024×1024 主图标
    print("生成 1024×1024 主图标...")
    icon_1024 = generate_icon(1024)
    icon_1024.save("build/appicon.png", "PNG", optimize=True)
    icon_1024.save("frontend/src/assets/images/logo-universal.png", "PNG", optimize=True)
    print("  ✓ build/appicon.png")
    print("  ✓ frontend/src/assets/images/logo-universal.png")

    # 生成 512×512 用于 internal/app/icon.png
    print("生成 512×512 托盘图标...")
    icon_512 = generate_icon(512)
    icon_512.save("internal/app/icon.png", "PNG", optimize=True)
    print("  ✓ internal/app/icon.png")

    # 生成 Windows ICO（多尺寸）
    # PIL 的 ICO 保存：传入一张大图 + sizes 列表，PIL 自动缩放到各尺寸
    print("生成 Windows ICO...")
    ico_sizes = [(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]
    icon_256 = generate_icon(256)
    icon_256.save(
        "build/windows/icon.ico",
        format="ICO",
        sizes=ico_sizes,
    )
    print(f"  ✓ build/windows/icon.ico (尺寸: {[s[0] for s in ico_sizes]})")

    # 生成 macOS ICNS（多尺寸）
    # PIL 的 ICNS 保存：传入一张 1024x1024 大图，PIL 自动生成所有标准尺寸
    print("生成 macOS ICNS...")
    icon_1024_icns = generate_icon(1024)
    icon_1024_icns.save(
        "build/darwin/icons.icns",
        format="ICNS",
    )
    print("  ✓ build/darwin/icons.icns")

    print("\n所有图标已生成完毕。")


if __name__ == "__main__":
    main()
