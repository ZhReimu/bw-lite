package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// Apple 风格 UI 组件库。
// 设计原则参考 emilkowalski/skills apple-design：
//   - 克制（restraint）：去掉不必要的边框，用背景色对比建立层次
//   - 分组（grouping）：白底卡片浮在浅灰背景上，相邻卡片之间留 16pt 间距
//   - 列表行（list row）：白底单元，行间分隔线只在内部出现（最后一行无线）
//   - 圆角（corner radius）：卡片 10pt，徽章 6pt
//   - 字号字重建立层次，而不是用边框

// pageBackground 使用 Apple systemGroupedBackground 填充整个页面区域。
func pageBackground(content fyne.CanvasObject) fyne.CanvasObject {
	return container.NewStack(canvas.NewRectangle(backgroundColor), content)
}

// brandHeader 渲染居中的应用图标与标题副标题，
// 视觉密度对齐 iOS Large Title + Subtitle。
func brandHeader(title, subtitle string, iconSize float32) fyne.CanvasObject {
	icon := canvas.NewImageFromResource(appIconResource())
	icon.FillMode = canvas.ImageFillContain
	icon.SetMinSize(fyne.NewSize(iconSize, iconSize))

	titleText := canvas.NewText(title, foregroundColor)
	titleText.Alignment = fyne.TextAlignCenter
	titleText.TextSize = 24
	titleText.TextStyle = fyne.TextStyle{Bold: true}

	subtitleLabel := canvas.NewText(subtitle, foregroundVariant)
	subtitleLabel.Alignment = fyne.TextAlignCenter
	subtitleLabel.TextSize = 13

	return container.NewCenter(container.NewVBox(
		icon,
		container.NewPadded(titleText),
		subtitleLabel,
	))
}

// card 渲染一张白底圆角卡片，无边框，靠背景对比建立层次。
// 这是 iOS 列表与表单的基础容器。
func card(content fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(surfaceColor)
	bg.CornerRadius = 10
	bg.StrokeWidth = 0
	return container.NewStack(bg, container.NewPadded(content))
}

// cardWithTitle 渲染带标题区的卡片：顶部为标题与可选副标题，下方为正文。
// 标题用 17pt Semibold，副标题用 13pt secondaryLabel。
func cardWithTitle(title, subtitle string, content fyne.CanvasObject) fyne.CanvasObject {
	header := container.NewVBox()
	if title != "" {
		titleLabel := canvas.NewText(title, foregroundColor)
		titleLabel.TextStyle = fyne.TextStyle{Bold: true}
		titleLabel.TextSize = 17
		header.Add(titleLabel)
	}
	if subtitle != "" {
		subtitleLabel := canvas.NewText(subtitle, foregroundVariant)
		subtitleLabel.TextSize = 13
		header.Add(subtitleLabel)
	}

	var inner fyne.CanvasObject
	if title == "" && subtitle == "" {
		inner = content
	} else {
		inner = container.NewBorder(container.NewPadded(header), nil, nil, nil, content)
	}

	bg := canvas.NewRectangle(surfaceColor)
	bg.CornerRadius = 10
	bg.StrokeWidth = 0
	return container.NewStack(bg, container.NewPadded(inner))
}

// pageCard 兼容旧调用签名，等价于 cardWithTitle。
func pageCard(title, subtitle string, content fyne.CanvasObject) fyne.CanvasObject {
	return cardWithTitle(title, subtitle, content)
}

// listRow 渲染 iOS 风格的列表行：左侧图标 + 主标题/副标题，右侧 accessory。
// accessory 通常放置按钮或徽章。
func listRow(icon fyne.Resource, title, detail string, accessory fyne.CanvasObject) fyne.CanvasObject {
	titleLabel := canvas.NewText(title, foregroundColor)
	titleLabel.TextSize = 15
	titleLabel.TextStyle = fyne.TextStyle{Bold: false}

	detailLabel := widget.NewLabelWithStyle(detail, fyne.TextAlignLeading, fyne.TextStyle{})
	detailLabel.Wrapping = fyne.TextWrapOff
	detailLabel.Truncation = fyne.TextTruncateEllipsis

	text := container.NewVBox(titleLabel, detailLabel)

	var left fyne.CanvasObject
	if icon != nil {
		left = widget.NewIcon(icon)
	} else {
		left = container.NewVBox()
	}

	return container.NewBorder(nil, nil, left, accessory, text)
}

// sectionHeader 渲染 iOS 风格的小节标题：
// 12pt Semibold，uppercase 风格的弱化文字，左右各 16pt 边距。
func sectionHeader(text string) fyne.CanvasObject {
	label := canvas.NewText(text, foregroundVariant)
	label.TextSize = 13
	label.TextStyle = fyne.TextStyle{Bold: true}
	return container.NewPadded(label)
}

// sectionLabel 与 sectionHeader 同义，兼容旧调用。
func sectionLabel(text string) fyne.CanvasObject {
	return sectionHeader(text)
}

// divider 渲染一条横向分隔线（1px，separator 颜色）。
func divider() fyne.CanvasObject {
	rect := canvas.NewRectangle(borderColor)
	rect.SetMinSize(fyne.NewSize(1, 1))
	return rect
}

// statusBadge 渲染带背景色的小标签，对应 iOS 中 SF Symbol 旁的状态文字。
// 圆角 6pt，文字 12pt Bold。
func statusBadge(text string, bg color.Color, fg color.Color) fyne.CanvasObject {
	rect := canvas.NewRectangle(bg)
	rect.CornerRadius = 6
	label := canvas.NewText(text, fg)
	label.TextSize = 12
	label.TextStyle = fyne.TextStyle{Bold: true}
	label.Alignment = fyne.TextAlignCenter
	padding := container.NewPadded(label)
	return container.NewStack(rect, padding)
}

// fixedWidth 限制对象宽度，常用于登录表单的输入框。
func fixedWidth(object fyne.CanvasObject, width float32) fyne.CanvasObject {
	return container.NewGridWrap(fyne.NewSize(width, object.MinSize().Height), object)
}

// hintLabel 渲染弱化的提示文字（11pt tertiaryLabel）。
func hintLabel(text string) fyne.CanvasObject {
	label := canvas.NewText(text, foregroundTertiary)
	label.TextSize = 11
	return label
}

// errorBanner 渲染 iOS 风格的错误提示横幅：浅红背景，圆角 10pt，左侧色块。
func errorBanner(message string) fyne.CanvasObject {
	if message == "" {
		return container.NewVBox()
	}
	rect := canvas.NewRectangle(errorContainer)
	rect.CornerRadius = 10

	label := widget.NewLabelWithStyle(
		message,
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)
	label.Wrapping = fyne.TextWrapWord
	label.Importance = widget.DangerImportance

	padding := container.NewPadded(label)
	return container.NewStack(rect, padding)
}

// infoRow 渲染「图标 + 标题 + 详情」的水平行，
// 用于在卡片中展示 socket 路径、密钥元信息等。
// 与 listRow 的区别是：标题用 11pt 弱化字（caption 风格），详情用 13pt 主文。
func infoRow(icon fyne.Resource, title, detail string) fyne.CanvasObject {
	titleLabel := canvas.NewText(title, foregroundTertiary)
	titleLabel.TextSize = 11
	titleLabel.TextStyle = fyne.TextStyle{Bold: true}

	detailLabel := widget.NewLabelWithStyle(detail, fyne.TextAlignLeading, fyne.TextStyle{})
	detailLabel.Wrapping = fyne.TextWrapOff
	detailLabel.Truncation = fyne.TextTruncateEllipsis

	text := container.NewVBox(titleLabel, detailLabel)
	return container.NewBorder(nil, nil, widget.NewIcon(icon), nil, text)
}
