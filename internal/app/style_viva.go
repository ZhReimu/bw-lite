package app

import (
	"math"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func desktopTheme() ui.Theme {
	theme := ui.LightTheme()
	theme.Background = gfx.RGB(236, 242, 248)
	theme.Foreground = gfx.RGB(31, 31, 31)
	theme.Popover = gfx.RGB(249, 250, 252)
	theme.PopoverForeground = theme.Foreground
	theme.Muted = gfx.RGB(241, 243, 244)
	theme.MutedForeground = gfx.RGB(68, 71, 70)
	theme.Accent = gfx.RGB(226, 235, 245)
	theme.Primary = gfx.RGB(26, 115, 232)
	theme.Ring = theme.Primary
	theme.Input = gfx.RGB(232, 234, 237)
	theme.Border = gfx.RGB(214, 221, 229)
	theme.Success = gfx.RGB(0, 108, 76)
	theme.Danger = gfx.RGB(179, 38, 30)
	theme.Metrics.ControlHeight = 28
	theme.Metrics.RadiusControl = 4
	theme.Metrics.RadiusSurface = 8
	return theme
}

func vivaButton(f ui.C, id gfx.ID, label string) ui.Box {
	return ui.Button(f, label).Hit(id, label)
}

func iconButton(f ui.C, id gfx.ID, icon gfx.Icon, label string) ui.Box {
	return vivaButton(f, id, label).Ghost().IconOnly().Size(32, 32).Pad(0).Radius(16).Children(func() {
		ui.Icon(f, icon).Size(18, 18).Color(f.Theme().MutedForeground)
	})
}

func paintRefreshingIcon(d *ui.DrawContext) {
	var transform gfx.IconTransform
	if d.Canvas.HasClock() && !d.Canvas.ReduceMotion() {
		const period = time.Second
		transform.Rotate = 2 * math.Pi * float32(d.Canvas.Now()%period) / float32(period)
		d.Canvas.RequestFrame()
	}
	d.Canvas.DrawIconTransformed(refreshIcon, d.Rect.Inset(gfx.All(7)), d.Theme.Primary, transform)
}

// field 保留原版的填充输入框、浮动标签和底部边线，编辑仍由原生输入法处理。
func (m *vivaUI) field(f ui.C, field *ui.Field, name, label string) bool {
	id := vivaID(name)
	theme := f.Theme()
	focused := f.Canvas().Focused() == id
	floating := focused || field.Text() != ""
	motion := gfx.Motion{Duration: 180 * time.Millisecond, Easing: gfx.EaseOut}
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
	surface := ui.Stack(f).FillWidth().Height(56).Radius(4).Background(theme.Input).
		HitWith(vivaID(name+"-surface"), label, gfx.HitOptions{
			Role: gfx.RoleGroup, Cursor: gfx.PointerCursorText, SkipFocus: true,
		})
	surface.Children(func() {
		right := float32(0)
		if field == &m.password {
			right = 40
		}
		submitted = ui.TextField(f, field, label, "", ui.WithID(id)).
			Absolute().Left(0).Right(right).Top(18).Height(36).
			FontSize(16).Radius(0).Background(theme.Input).
			Border(0, gfx.Color{}).Shadow(gfx.ShadowNone).Submitted()
		ui.Text(f, label).Absolute().Top(gfx.Lerp(17, 5, labelProgress)).Left(12).FontSize(gfx.Lerp(16, 12, labelProgress)).Color(color)
		ui.Slot(f).Absolute().Bottom(0).Left(0).Right(0).Height(gfx.Lerp(1, 2, focusProgress)).Background(color)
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

var shieldIcon = gfx.Icon{ViewBox: 64, Commands: []gfx.PathCommand{
	gfx.MoveTo(32, 4), gfx.LineTo(8, 16), gfx.LineTo(8, 32), gfx.CubicTo(8, 46.4, 18.24, 59.84, 32, 64), gfx.CubicTo(45.76, 59.84, 56, 46.4, 56, 32), gfx.LineTo(56, 16), gfx.ClosePath(),
}}

var logoKeyIcon = gfx.Icon{ViewBox: 64, Stroke: 2.5, Cap: gfx.CapRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(35, 26), gfx.CubicTo(35, 29.866, 31.866, 33, 28, 33), gfx.CubicTo(24.134, 33, 21, 29.866, 21, 26), gfx.CubicTo(21, 22.134, 24.134, 19, 28, 19), gfx.CubicTo(31.866, 19, 35, 22.134, 35, 26),
	gfx.MoveTo(28, 33), gfx.LineTo(28, 48), gfx.MoveTo(28, 40), gfx.LineTo(36, 40), gfx.MoveTo(28, 45), gfx.LineTo(34, 45),
}}

var keyIcon = gfx.Icon{ViewBox: 24, Stroke: 1.8, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(21, 2), gfx.LineTo(10, 13), gfx.CubicTo(5, 8, 0, 15, 4, 19), gfx.CubicTo(8, 23, 15, 18, 10, 13), gfx.MoveTo(17, 7), gfx.LineTo(20, 10), gfx.MoveTo(19, 4), gfx.LineTo(21, 6),
}}
var lockIcon = gfx.Icon{ViewBox: 24, Stroke: 1.8, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(6, 10), gfx.LineTo(18, 10), gfx.LineTo(18, 21), gfx.LineTo(6, 21), gfx.ClosePath(), gfx.MoveTo(8, 10), gfx.LineTo(8, 7), gfx.CubicTo(8, 1, 16, 1, 16, 7), gfx.LineTo(16, 10),
}}
var copyIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(9, 9), gfx.LineTo(22, 9), gfx.LineTo(22, 22), gfx.LineTo(9, 22), gfx.ClosePath(), gfx.MoveTo(5, 15), gfx.LineTo(2, 15), gfx.LineTo(2, 2), gfx.LineTo(15, 2), gfx.LineTo(15, 5),
}}
var refreshIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(20, 10), gfx.CubicTo(18, 2, 6, 2, 4, 10), gfx.MoveTo(20, 4), gfx.LineTo(20, 10), gfx.LineTo(14, 10), gfx.MoveTo(4, 14), gfx.CubicTo(6, 22, 18, 22, 20, 14), gfx.MoveTo(4, 20), gfx.LineTo(4, 14), gfx.LineTo(10, 14),
}}
var moreIcon = gfx.Icon{ViewBox: 24, Stroke: 3, Cap: gfx.CapRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(12, 5), gfx.LineTo(12.01, 5), gfx.MoveTo(12, 12), gfx.LineTo(12.01, 12), gfx.MoveTo(12, 19), gfx.LineTo(12.01, 19),
}}
var eyeIcon = gfx.Icon{ViewBox: 24, Stroke: 1.8, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(2, 12), gfx.CubicTo(7, 3, 17, 3, 22, 12), gfx.CubicTo(17, 21, 7, 21, 2, 12), gfx.ClosePath(), gfx.MoveTo(15, 12), gfx.CubicTo(15, 16, 9, 16, 9, 12), gfx.CubicTo(9, 8, 15, 8, 15, 12),
}}
var eyeOffIcon = gfx.Icon{ViewBox: 24, Stroke: 1.8, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(3, 3), gfx.LineTo(21, 21), gfx.MoveTo(10, 5.5), gfx.CubicTo(15, 4, 19, 8, 22, 12), gfx.CubicTo(21, 14, 20, 15, 18, 16), gfx.MoveTo(6, 7), gfx.CubicTo(4, 9, 3, 10, 2, 12), gfx.CubicTo(7, 20, 13, 20, 16, 18), gfx.MoveTo(10, 10), gfx.CubicTo(7, 14, 13, 17, 14, 14),
}}
