package app

import (
	"github.com/vivaui/viva/flex"
	"github.com/vivaui/viva/ui"
	"time"
)

func desktopTheme() ui.Theme {
	theme := ui.LightTheme()
	theme.Background = ui.RGB(232, 234, 237)
	theme.Foreground = ui.RGB(31, 31, 31)
	theme.Muted = ui.RGB(241, 243, 244)
	theme.MutedForeground = ui.RGB(68, 71, 70)
	theme.Primary = ui.RGB(26, 115, 232)
	theme.Ring = theme.Primary
	theme.Input = theme.Background
	theme.Border = ui.RGB(196, 199, 197)
	theme.Success = ui.RGB(0, 108, 76)
	theme.Danger = ui.RGB(179, 38, 30)
	theme.Metrics.RadiusSurface = 16
	return theme
}

func iconButton(f *flex.Frame, id ui.ID, icon ui.Icon, label string) flex.Box {
	theme := f.Theme()
	active := float32(0)
	if f.Canvas().Hovered() == id || f.Canvas().Focused() == id {
		active = 0.6
	}
	if f.Canvas().Pressed() == id {
		active = 1
	}
	active = f.Canvas().Animate(id, 0, active, theme.Transition)
	return f.Stack().Size(32, 32).Radius(16).Background((ui.Color{}).Mix(theme.Border, active*0.35)).HitWith(id, label, ui.HitOptions{Role: ui.RoleButton}).Children(func() {
		f.Icon(icon).Size(18, 18).Self(flex.Center).Color(theme.MutedForeground)
	})
}

// field 保留原版的填充输入框、浮动标签和底部边线，编辑仍由原生输入法处理。
func (m *vivaUI) field(f *flex.Frame, field *flex.Field, name, label string) bool {
	id := vivaID(name)
	theme := f.Theme()
	focused := f.Canvas().Focused() == id
	floating := focused || field.Text() != ""
	motion := ui.Motion{Duration: 180 * time.Millisecond, Easing: ui.EaseOut}
	labelTarget, focusTarget := float32(0), float32(0)
	if floating {
		labelTarget = 1
	}
	if focused {
		focusTarget = 1
	}
	labelProgress := f.Canvas().Animate(id, 1, labelTarget, motion)
	focusProgress := f.Canvas().Animate(id, 2, focusTarget, motion)
	color := theme.MutedForeground.Mix(theme.Primary, focusProgress)
	submitted := false
	surface := f.Stack().FillWidth().Height(56).Radius(4).Background(theme.Background).HitWith(vivaID(name+"-surface"), label, ui.HitOptions{Role: ui.RoleGroup, Cursor: ui.PointerCursorText})
	surface.Children(func() {
		right := float32(0)
		if field == &m.password {
			right = 40
		}
		submitted = f.Field(field, id, label, "").Absolute().Left(0).Right(right).Top(18).Height(36).FontSize(16).Radius(0).Submitted()
		// 遮住通用输入控件的上、左、右边线，保留统一的底部焦点线。
		f.Slot().Absolute().Top(18).Left(0).Right(right).Height(1).Background(theme.Background)
		f.Slot().Absolute().Top(18).Left(0).Width(1).Height(36).Background(theme.Background)
		f.Slot().Absolute().Top(18).Right(right).Width(1).Height(36).Background(theme.Background)
		f.Text(label).Absolute().Top(ui.Lerp(17, 5, labelProgress)).Left(12).FontSize(ui.Lerp(16, 12, labelProgress)).Color(color)
		f.Slot().Absolute().Bottom(0).Left(0).Right(0).Height(ui.Lerp(1, 2, focusProgress)).Background(color)
		if field == &m.password {
			buttonLabel := "显示主密码"
			icon := eyeIcon
			if m.showPassword {
				buttonLabel = "隐藏主密码"
				icon = eyeOffIcon
			}
			if iconButton(f, vivaID("show-password"), icon, buttonLabel).Absolute().Right(4).Top(12).Clicked() {
				m.showPassword = !m.showPassword
				m.password.Secure = !m.showPassword
				f.Canvas().RequestFrame()
			}
		}
	})
	if surface.Clicked() {
		f.Canvas().RequestFocus(id)
	}
	return submitted
}

var shieldIcon = ui.Icon{ViewBox: 64, Commands: []ui.PathCommand{
	ui.MoveTo(32, 4), ui.LineTo(8, 16), ui.LineTo(8, 32), ui.CubicTo(8, 46.4, 18.24, 59.84, 32, 64), ui.CubicTo(45.76, 59.84, 56, 46.4, 56, 32), ui.LineTo(56, 16), ui.ClosePath(),
}}

var logoKeyIcon = ui.Icon{ViewBox: 64, Stroke: 2.5, Cap: ui.CapRound, Commands: []ui.PathCommand{
	ui.MoveTo(35, 26), ui.CubicTo(35, 29.866, 31.866, 33, 28, 33), ui.CubicTo(24.134, 33, 21, 29.866, 21, 26), ui.CubicTo(21, 22.134, 24.134, 19, 28, 19), ui.CubicTo(31.866, 19, 35, 22.134, 35, 26),
	ui.MoveTo(28, 33), ui.LineTo(28, 48), ui.MoveTo(28, 40), ui.LineTo(36, 40), ui.MoveTo(28, 45), ui.LineTo(34, 45),
}}

var keyIcon = ui.Icon{ViewBox: 24, Stroke: 1.8, Cap: ui.CapRound, Join: ui.JoinRound, Commands: []ui.PathCommand{
	ui.MoveTo(21, 2), ui.LineTo(10, 13), ui.CubicTo(5, 8, 0, 15, 4, 19), ui.CubicTo(8, 23, 15, 18, 10, 13), ui.MoveTo(17, 7), ui.LineTo(20, 10), ui.MoveTo(19, 4), ui.LineTo(21, 6),
}}
var lockIcon = ui.Icon{ViewBox: 24, Stroke: 1.8, Cap: ui.CapRound, Join: ui.JoinRound, Commands: []ui.PathCommand{
	ui.MoveTo(6, 10), ui.LineTo(18, 10), ui.LineTo(18, 21), ui.LineTo(6, 21), ui.ClosePath(), ui.MoveTo(8, 10), ui.LineTo(8, 7), ui.CubicTo(8, 1, 16, 1, 16, 7), ui.LineTo(16, 10),
}}
var copyIcon = ui.Icon{ViewBox: 24, Stroke: 2, Cap: ui.CapRound, Join: ui.JoinRound, Commands: []ui.PathCommand{
	ui.MoveTo(9, 9), ui.LineTo(22, 9), ui.LineTo(22, 22), ui.LineTo(9, 22), ui.ClosePath(), ui.MoveTo(5, 15), ui.LineTo(2, 15), ui.LineTo(2, 2), ui.LineTo(15, 2), ui.LineTo(15, 5),
}}
var refreshIcon = ui.Icon{ViewBox: 24, Stroke: 2, Cap: ui.CapRound, Join: ui.JoinRound, Commands: []ui.PathCommand{
	ui.MoveTo(20, 10), ui.CubicTo(18, 2, 6, 2, 4, 10), ui.MoveTo(20, 4), ui.LineTo(20, 10), ui.LineTo(14, 10), ui.MoveTo(4, 14), ui.CubicTo(6, 22, 18, 22, 20, 14), ui.MoveTo(4, 20), ui.LineTo(4, 14), ui.LineTo(10, 14),
}}
var moreIcon = ui.Icon{ViewBox: 24, Stroke: 3, Cap: ui.CapRound, Commands: []ui.PathCommand{
	ui.MoveTo(12, 5), ui.LineTo(12.01, 5), ui.MoveTo(12, 12), ui.LineTo(12.01, 12), ui.MoveTo(12, 19), ui.LineTo(12.01, 19),
}}
var eyeIcon = ui.Icon{ViewBox: 24, Stroke: 1.8, Cap: ui.CapRound, Join: ui.JoinRound, Commands: []ui.PathCommand{
	ui.MoveTo(2, 12), ui.CubicTo(7, 3, 17, 3, 22, 12), ui.CubicTo(17, 21, 7, 21, 2, 12), ui.ClosePath(), ui.MoveTo(15, 12), ui.CubicTo(15, 16, 9, 16, 9, 12), ui.CubicTo(9, 8, 15, 8, 15, 12),
}}
var eyeOffIcon = ui.Icon{ViewBox: 24, Stroke: 1.8, Cap: ui.CapRound, Join: ui.JoinRound, Commands: []ui.PathCommand{
	ui.MoveTo(3, 3), ui.LineTo(21, 21), ui.MoveTo(10, 5.5), ui.CubicTo(15, 4, 19, 8, 22, 12), ui.CubicTo(21, 14, 20, 15, 18, 16), ui.MoveTo(6, 7), ui.CubicTo(4, 9, 3, 10, 2, 12), ui.CubicTo(7, 20, 13, 20, 16, 18), ui.MoveTo(10, 10), ui.CubicTo(7, 14, 13, 17, 14, 14),
}}
