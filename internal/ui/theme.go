package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// appleTheme 对齐 Apple iOS 亮色主题的配色与字号体系。
// 配色取自 Apple Human Interface Guidelines 中 iOS 亮色模式：
//   - 主色 systemBlue: #007AFF
//   - 分组背景 systemGroupedBackground: #F2F2F7
//   - 卡片/单元格背景 secondarySystemGroupedBackground: #FFFFFF
//   - 主文本 label: #000000
//   - 次文本 secondaryLabel: rgba(60,60,67,0.6) ≈ #6C6C70
//   - 三级文本 tertiaryLabel: rgba(60,60,67,0.3) ≈ #B0B0AE
//   - 分隔线 separator: rgba(60,60,67,0.29) ≈ #C9C9CE
//
// 字号体系参考 iOS Text Styles，按 8pt 网格设计间距：
//   - Large Title / Title: 22-24，Bold
//   - Headline: 17，Semibold
//   - Body: 15
//   - Subhead / Footnote: 13
//   - Caption: 11
type appleTheme struct {
	regular    fyne.Resource
	bold       fyne.Resource
	italic     fyne.Resource
	boldItalic fyne.Resource
	monospace  fyne.Resource
}

var _ fyne.Theme = (*appleTheme)(nil)

// Apple iOS 亮色配色变量
var (
	// 主色 systemBlue
	primaryColor = color.NRGBA{R: 0x00, G: 0x7a, B: 0xff, A: 0xff}
	primaryDark  = color.NRGBA{R: 0x00, G: 0x5e, B: 0xcc, A: 0xff}

	// 状态色
	successColor = color.NRGBA{R: 0x34, G: 0xc7, B: 0x59, A: 0xff} // systemGreen
	warningColor = color.NRGBA{R: 0xff, G: 0x95, B: 0x00, A: 0xff} // systemOrange
	errorColor   = color.NRGBA{R: 0xff, G: 0x3b, B: 0x30, A: 0xff} // systemRed

	// 背景层
	backgroundColor  = color.NRGBA{R: 0xf2, G: 0xf2, B: 0xf7, A: 0xff} // systemGroupedBackground
	surfaceColor     = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff} // secondarySystemGroupedBackground
	surfaceHigh      = color.NRGBA{R: 0xe5, G: 0xe5, B: 0xea, A: 0xff} // systemGray5
	surfaceContainer = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

	// 文本色
	foregroundColor    = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xff} // label
	foregroundVariant  = color.NRGBA{R: 0x6c, G: 0x6c, B: 0x70, A: 0xff} // secondaryLabel
	foregroundTertiary = color.NRGBA{R: 0xb0, G: 0xb0, B: 0xae, A: 0xff} // tertiaryLabel
	disabledColor      = color.NRGBA{R: 0xb0, G: 0xb0, B: 0xae, A: 0xff} // tertiaryLabel

	// 边框与分隔线
	borderColor = color.NRGBA{R: 0xc9, G: 0xc9, B: 0xce, A: 0xff} // separator

	// 错误容器（iOS 没有直接对应，用 systemRed 的 12% 透明背景）
	errorContainer = color.NRGBA{R: 0xff, G: 0xeb, B: 0xea, A: 0xff}

	// 兼容旧引用
	headerColor      = surfaceColor
	buttonColor      = surfaceColor
	primaryContainer = color.NRGBA{R: 0xd1, G: 0xe5, B: 0xff, A: 0xff}
)

func (m *appleTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNamePrimary:
		return primaryColor
	case theme.ColorNameBackground:
		return backgroundColor
	case theme.ColorNameHeaderBackground:
		return surfaceColor
	case theme.ColorNameForeground:
		return foregroundColor
	case theme.ColorNameDisabled:
		return disabledColor
	case theme.ColorNameError:
		return errorColor
	case theme.ColorNameSuccess:
		return successColor
	case theme.ColorNameWarning:
		return warningColor
	case theme.ColorNameButton:
		return surfaceColor
	case theme.ColorNameDisabledButton:
		return surfaceHigh
	case theme.ColorNameInputBackground:
		return surfaceColor
	case theme.ColorNameInputBorder:
		return borderColor
	case theme.ColorNameHover:
		return surfaceHigh
	case theme.ColorNameFocus:
		return primaryColor
	case theme.ColorNamePressed:
		return primaryDark
	case theme.ColorNameOverlayBackground:
		return surfaceColor
	case theme.ColorNameMenuBackground:
		return surfaceColor
	case theme.ColorNameSelection:
		return primaryContainer
	case theme.ColorNameSeparator:
		return borderColor
	case theme.ColorNamePlaceHolder:
		return foregroundTertiary
	case theme.ColorNameShadow:
		return color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x1a} // 10% 透明黑作为卡片阴影
	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

func (m *appleTheme) Font(style fyne.TextStyle) fyne.Resource {
	if style.Monospace {
		return m.monospace
	}
	if style.Bold {
		if style.Italic {
			return m.boldItalic
		}
		return m.bold
	}
	if style.Italic {
		return m.italic
	}
	return m.regular
}

func (m *appleTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

// 字号体系对齐 iOS Text Styles，整体比默认主题小一档，
// 避免 420×600 窗口内文字显得过大。
func (m *appleTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNamePadding:
		return 8 // 8pt 网格基本间距
	case theme.SizeNameInnerPadding:
		return 8
	case theme.SizeNameInputBorder:
		return 0 // iOS 输入框无线条，用填充背景区分
	case theme.SizeNameInputRadius, theme.SizeNameSelectionRadius:
		return 10 // iOS 卡片圆角
	case theme.SizeNameText:
		return 15 // Body 15pt
	case theme.SizeNameHeadingText:
		return 22 // Title 22pt
	case theme.SizeNameSubHeadingText:
		return 17 // Headline 17pt
	case theme.SizeNameCaptionText:
		return 11 // Caption 11pt
	case theme.SizeNameScrollBar:
		return 8
	case theme.SizeNameScrollBarSmall:
		return 6
	case theme.SizeNameSeparatorThickness:
		return 1
	default:
		return theme.DefaultTheme().Size(name)
	}
}

// NewMaterialTheme 返回 Apple iOS 风格主题实例。
// 所有字形使用 Noto Sans SC（无衬线，对齐 SF Pro 视觉密度）。
func NewMaterialTheme() fyne.Theme {
	regular := notoSansSCRegular()
	return &appleTheme{
		regular:    regular,
		bold:       regular,
		italic:     regular,
		boldItalic: regular,
		monospace:  notoSansSCMonospace(),
	}
}
