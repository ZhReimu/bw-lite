// Package app 的 ui.go 定义 Gio 原生 UI 的状态结构与渲染逻辑。
//
// 本文件包含：
//   - UIState：所有 UI 控件状态（输入框、按钮、复选框等），仅由 UI goroutine 访问
//   - App.Run()：Gio 窗口事件循环入口
//   - renderUI/renderLogin/renderMain/renderUnlock：各页面渲染
//   - renderSignDialog/renderAboutDialog：模态对话框
//
// UI 与业务层的交互：
//   - 按钮点击在 UI goroutine 中调用业务方法（快方法）或启动 goroutine（网络方法）
//   - 业务方法通过 invalidate() 触发重绘
//   - 跨 goroutine 的 UI 状态更新使用 window.Run() 投递到 UI 线程
package app

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"bw-lite/internal/logger"
	"bw-lite/internal/sshagent"
)

// Page 表示当前 UI 页面。PageAuto 时根据应用状态自动判断。
type Page int

const (
	PageAuto Page = iota
	PageLogin
	PageUnlock
	PageMain
)

// UIState 持有所有 UI 控件状态。除特别说明外，字段仅由 UI goroutine 访问。
type UIState struct {
	// --- 品牌资源 ---
	logo    paint.ImageOp
	hasLogo bool

	// page 当前页面（PageAuto 表示根据状态自动判断）
	page Page

	// --- 登录表单 ---
	serverInput        widget.Editor
	emailInput         widget.Editor
	passwordInput      widget.Editor
	twoFactorInput     widget.Editor
	twoFactorProvider  int
	twoFactorProviders []TwoFactorProvider
	needs2FA           bool
	remember2FA        widget.Bool
	loginBtn           widget.Clickable
	sendEmailBtn       widget.Clickable
	clearSessionBtn    widget.Clickable
	loginError         string
	loginLoading       bool

	// --- 主页面 ---
	keyList widget.List

	// --- 解锁页面 ---
	unlockInput         widget.Editor
	unlockBtn           widget.Clickable
	logoutFromUnlockBtn widget.Clickable
	unlockError         string

	// --- 签名确认对话框 ---
	signApproveBtn widget.Clickable
	signRejectBtn  widget.Clickable

	// --- 关于对话框 ---
	aboutCloseBtn widget.Clickable
	showAbout     bool
}

//go:embed icon.png
var embeddedAppIcon []byte

var (
	mdPrimary              = color.NRGBA{R: 0x1a, G: 0x73, B: 0xe8, A: 0xff}
	mdSurface              = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	mdSurfaceContainer     = color.NRGBA{R: 0xf1, G: 0xf3, B: 0xf4, A: 0xff}
	mdSurfaceContainerHigh = color.NRGBA{R: 0xe8, G: 0xea, B: 0xed, A: 0xff}
	mdOnSurface            = color.NRGBA{R: 0x1f, G: 0x1f, B: 0x1f, A: 0xff}
	mdOnSurfaceVariant     = color.NRGBA{R: 0x44, G: 0x47, B: 0x46, A: 0xff}
	mdOutlineVariant       = color.NRGBA{R: 0xc4, G: 0xc7, B: 0xc5, A: 0xff}
	mdError                = color.NRGBA{R: 0xb3, G: 0x26, B: 0x1e, A: 0xff}
	mdErrorContainer       = color.NRGBA{R: 0xf9, G: 0xde, B: 0xdc, A: 0xff}
	mdOnErrorContainer     = color.NRGBA{R: 0x41, G: 0x0e, B: 0x0b, A: 0xff}
)

// newUIState 创建并初始化 UI 状态。
// 配置各输入框为单行模式，密码框启用掩码与回车提交。
func newUIState() *UIState {
	ui := &UIState{
		page: PageAuto,
	}
	// 单行输入框
	ui.serverInput.SingleLine = true
	ui.emailInput.SingleLine = true
	ui.passwordInput.SingleLine = true
	ui.twoFactorInput.SingleLine = true
	ui.unlockInput.SingleLine = true

	// 密码框掩码与回车提交
	ui.passwordInput.Mask = '*'
	ui.passwordInput.Submit = true
	ui.unlockInput.Mask = '*'
	ui.unlockInput.Submit = true
	ui.twoFactorInput.Submit = true

	// 密钥列表垂直滚动
	ui.keyList.Axis = layout.Vertical

	if logo, err := png.Decode(bytes.NewReader(embeddedAppIcon)); err == nil {
		ui.logo = paint.NewImageOp(logo)
		ui.hasLogo = true
	}

	return ui
}

// newAppTheme 创建与 master 分支 Material Design 3 亮色主题一致的 Gio 主题。
// Shaper 同时提供内嵌 Go 字体和系统字体回退，确保英文与中文都能正常显示。
func newAppTheme() *material.Theme {
	theme := material.NewTheme()
	theme.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	theme.Palette = material.Palette{
		Bg:         mdSurface,
		Fg:         mdOnSurface,
		ContrastBg: mdPrimary,
		ContrastFg: color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	}
	theme.TextSize = unit.Sp(14)
	return theme
}

// Run 启动 Gio 窗口事件循环。此方法阻塞直到窗口销毁。
// 应在单独的 goroutine 中调用，主 goroutine 调用 app.Main() 阻塞。
func (a *App) Run() {
	// 创建 Gio 窗口与 Material 主题
	a.window = new(app.Window)
	a.theme = newAppTheme()
	a.ui = newUIState()
	if a.menu == nil {
		a.menu = BuildAppMenu(a)
	}

	// 配置窗口尺寸与标题
	a.window.Option(
		app.Size(unit.Dp(440), unit.Dp(640)),
		app.MinSize(unit.Dp(440), unit.Dp(640)),
		app.MaxSize(unit.Dp(440), unit.Dp(640)),
		app.Title("bw-lite"),
	)

	// 启动服务（日志输出）
	a.Startup()

	// 恢复保存的登录配置，预填服务器地址与邮箱
	if saved, err := a.LoadSavedSession(); err != nil {
		logger.Warn("读取保存的登录配置失败: %v", err)
		a.ui.loginError = "无法读取保存的登录配置，请检查 ~/.bw-lite-session.json"
	} else if saved != nil {
		a.ui.serverInput.SetText(saved.ServerURL)
		a.ui.emailInput.SetText(saved.Email)
	}

	// Gio 事件循环
	var ops op.Ops
	for {
		e := a.window.Event()
		a.handlePlatformEvent(e)
		switch e := e.(type) {
		case app.FrameEvent:
			// 创建布局上下文（重置 ops）
			gtx := app.NewContext(&ops, e)
			// 渲染 UI（期间处理按钮点击等事件）
			a.renderUI(gtx)
			// 提交帧，将 ops 提交给 GPU 渲染
			e.Frame(gtx.Ops)
		case app.DestroyEvent:
			if e.Err != nil {
				logger.Error("窗口销毁错误: %v", e.Err)
			}
			a.Shutdown()
			return
		}
	}
}

// postUI 将 f 投递到 UI 线程执行并等待完成。
// 用于跨 goroutine 更新 UI 状态。从 UI goroutine 调用会死锁，请勿这样做。
func (a *App) postUI(f func()) {
	if a.window == nil {
		f()
		return
	}
	a.window.Run(f)
}

// isSignPending 返回是否有待处理的签名确认请求。
func (a *App) isSignPending() bool {
	a.signMu.Lock()
	defer a.signMu.Unlock()
	return a.signPending
}

// currentSignRequest 返回当前待处理的签名请求（只读拷贝）。
func (a *App) currentSignRequest() *sshagent.SignRequest {
	a.signMu.Lock()
	defer a.signMu.Unlock()
	return a.signRequest
}

// renderUI 是 UI 渲染入口，根据当前状态选择页面并叠加模态对话框。
func (a *App) renderUI(gtx layout.Context) layout.Dimensions {
	// 填充背景色
	fillRect(gtx, a.theme.Palette.Bg)
	a.handleMenuEvents(gtx)
	a.handleMenuShortcuts(gtx)

	// 确定当前页面
	page := a.ui.page
	if page == PageAuto {
		switch {
		case a.vault == nil:
			page = PageLogin
		case a.locked:
			page = PageUnlock
		default:
			page = PageMain
		}
	}

	// 渲染对应页面
	var content layout.Widget
	switch page {
	case PageLogin:
		content = a.renderLogin
	case PageUnlock:
		content = a.renderUnlock
	default:
		content = a.renderMain
	}

	base := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.renderApplicationMenuBar),
			layout.Flexed(1, content),
		)
	}

	// 使用 Stack 叠加下拉菜单和模态对话框。
	return layout.Stack{}.Layout(gtx,
		layout.Stacked(base),
		layout.Expanded(a.renderOpenMenu),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			// 签名确认对话框优先级最高
			if a.isSignPending() {
				return a.renderSignOverlay(gtx)
			}
			if a.ui.showAbout {
				return a.renderAboutOverlay(gtx)
			}
			return layout.Dimensions{}
		}),
	)
}

// --- 登录页面 ---

// renderLogin 渲染登录页面：服务器地址、邮箱、密码，可选 2FA。
func (a *App) renderLogin(gtx layout.Context) layout.Dimensions {
	// 处理回车提交
	a.processLoginSubmit(gtx)

	// 处理按钮点击
	if a.ui.loginBtn.Clicked(gtx) {
		a.doLogin()
	}
	if a.ui.sendEmailBtn.Clicked(gtx) {
		a.doSendTwoFactorEmail()
	}
	if a.ui.clearSessionBtn.Clicked(gtx) {
		if err := a.ClearSession(); err != nil {
			a.ui.loginError = "清除保存的登录配置失败: " + err.Error()
		} else {
			a.ui.serverInput.SetText("")
			a.ui.emailInput.SetText("")
			a.ui.loginError = "已清除保存的登录配置"
		}
	}

	return layout.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(360)))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(a.renderBrandHeader),
				layout.Rigid(layout.Spacer{Height: unit.Dp(28)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.renderLabeledEditor(gtx, "服务器地址", &a.ui.serverInput, "https://vault.example.com")
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.renderLabeledEditor(gtx, "邮箱", &a.ui.emailInput, "user@example.com")
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.renderLabeledEditor(gtx, "主密码", &a.ui.passwordInput, "输入主密码")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !a.ui.needs2FA {
						return layout.Dimensions{}
					}
					return a.renderTwoFactorArea(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.renderError(gtx, a.ui.loginError)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.ui.loginLoading {
						return layout.Center.Layout(gtx, material.Loader(a.theme).Layout)
					}
					enabled := strings.TrimSpace(a.ui.serverInput.Text()) != "" &&
						strings.TrimSpace(a.ui.emailInput.Text()) != "" && a.ui.passwordInput.Text() != ""
					btn := material.Button(a.theme, &a.ui.loginBtn, "登录")
					btn.CornerRadius = unit.Dp(22)
					btn.Inset = layout.Inset{Top: 12, Bottom: 12, Left: 24, Right: 24}
					if !enabled {
						btn.Background = color.NRGBA{R: 0x1c, G: 0x1b, B: 0x1f, A: 0x1f}
						btn.Color = color.NRGBA{R: 0x1c, G: 0x1b, B: 0x1f, A: 0x61}
						gtx = gtx.Disabled()
					}
					return btn.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.ui.serverInput.Text() == "" && a.ui.emailInput.Text() == "" && !a.hasSessionLoadError() {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						btn := material.Button(a.theme, &a.ui.clearSessionBtn, "清除保存的登录配置")
						btn.Background = color.NRGBA{}
						btn.Color = mdPrimary
						btn.CornerRadius = unit.Dp(20)
						return btn.Layout(gtx)
					})
				}),
			)
		})
	})
}

// renderBrandHeader 渲染与 master 登录页一致的图标、标题和副标题。
func (a *App) renderBrandHeader(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !a.ui.hasLogo {
				return layout.Dimensions{}
			}
			size := gtx.Dp(unit.Dp(64))
			gtx.Constraints.Min = image.Pt(size, size)
			gtx.Constraints.Max = image.Pt(size, size)
			return widget.Image{Src: a.ui.logo, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			title := material.H5(a.theme, "bw-lite")
			title.TextSize = unit.Sp(28)
			title.Color = mdOnSurface
			return title.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			subtitle := material.Body2(a.theme, "轻量级 Bitwarden SSH Agent")
			subtitle.Color = mdOnSurfaceVariant
			return subtitle.Layout(gtx)
		}),
	)
}

// renderTwoFactorArea 渲染二步验证输入区域。
func (a *App) renderTwoFactorArea(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
		// 验证方式提示
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			providerName := "验证器"
			if len(a.ui.twoFactorProviders) > 0 {
				providerName = a.ui.twoFactorProviders[0].Name
				for _, p := range a.ui.twoFactorProviders {
					if p.ID == a.ui.twoFactorProvider {
						providerName = p.Name
						break
					}
				}
			}
			return material.Body2(a.theme, "二步验证方式: "+providerName).Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
		// 验证码输入
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.renderLabeledEditor(gtx, "验证码", &a.ui.twoFactorInput, "000000")
		}),
		// 记住此设备
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return material.CheckBox(a.theme, &a.ui.remember2FA, "记住此设备（30天）").Layout(gtx)
		}),
		// 发送邮箱验证码按钮
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			btn := material.Button(a.theme, &a.ui.sendEmailBtn, "发送邮箱验证码")
			btn.CornerRadius = unit.Dp(8)
			return btn.Layout(gtx)
		}),
	)
}

// doLogin 在后台 goroutine 中执行登录，避免阻塞 UI。
func (a *App) doLogin() {
	if a.ui.loginLoading {
		return
	}
	req := LoginRequest{
		ServerURL:           strings.TrimSpace(a.ui.serverInput.Text()),
		Email:               strings.TrimSpace(a.ui.emailInput.Text()),
		Password:            a.ui.passwordInput.Text(),
		HasTwoFactorRequest: a.ui.needs2FA,
		TwoFactorProvider:   a.ui.twoFactorProvider,
		TwoFactorToken:      strings.TrimSpace(a.ui.twoFactorInput.Text()),
		RememberTwoFactor:   a.ui.remember2FA.Value,
	}
	if req.ServerURL == "" || req.Email == "" || req.Password == "" {
		a.ui.loginError = "服务器地址、邮箱和密码不能为空"
		return
	}

	a.ui.loginLoading = true
	a.ui.loginError = ""
	a.invalidate()

	go func() {
		resp := a.Login(req)
		// 将响应处理投递到 UI 线程
		a.postUI(func() {
			a.ui.loginLoading = false
			a.ui.passwordInput.SetText("")
			if resp.Success {
				a.ui.needs2FA = false
				a.ui.twoFactorInput.SetText("")
				a.ui.loginError = resp.Error // 登录成功但可能有警告
				a.ui.page = PageAuto         // 自动切换到主页面
			} else if resp.Needs2FA {
				a.ui.needs2FA = true
				a.ui.twoFactorProviders = resp.TwoFactorProviders
				if len(resp.TwoFactorProviders) > 0 {
					a.ui.twoFactorProvider = resp.DefaultTwoFactorProvider
				}
				a.ui.loginError = resp.Error
			} else {
				a.ui.loginError = resp.Error
			}
			a.invalidate()
		})
	}()
}

// doSendTwoFactorEmail 发送邮箱二步验证码。
func (a *App) doSendTwoFactorEmail() {
	req := SendTwoFactorEmailRequest{
		ServerURL: strings.TrimSpace(a.ui.serverInput.Text()),
		Email:     strings.TrimSpace(a.ui.emailInput.Text()),
		Password:  a.ui.passwordInput.Text(),
	}
	if req.ServerURL == "" || req.Email == "" || req.Password == "" {
		a.ui.loginError = "请先填写服务器地址、邮箱和密码"
		return
	}
	a.ui.loginError = "正在发送邮箱验证码..."
	a.invalidate()
	go func() {
		err := a.SendTwoFactorEmail(req)
		a.postUI(func() {
			if err != nil {
				a.ui.loginError = "发送邮箱验证码失败: " + extractErrorMessage(err)
			} else {
				a.ui.loginError = "邮箱验证码已发送，请查收"
			}
			a.invalidate()
		})
	}()
}

// processLoginSubmit 处理输入框回车提交事件。
func (a *App) processLoginSubmit(gtx layout.Context) {
	// 密码框回车 → 触发登录（未启用 2FA 时）
	if !a.ui.needs2FA {
		for {
			ev, ok := a.ui.passwordInput.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				a.doLogin()
			}
		}
	}
	// 2FA 验证码框回车 → 触发登录
	if a.ui.needs2FA {
		for {
			ev, ok := a.ui.twoFactorInput.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				a.doLogin()
			}
		}
	}
}

// --- 主页面 ---

// renderMain 渲染主页面：密钥列表、状态信息、操作按钮。
func (a *App) renderMain(gtx layout.Context) layout.Dimensions {
	state := a.GetState()

	return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderStatusInfo(gtx, state)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label := material.Caption(a.theme, "SSH KEY 列表")
				label.Color = mdOnSurfaceVariant
				label.Font.Weight = font.Medium
				return label.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.renderKeyList(gtx, state)
			}),
		)
	})
}

func (a *App) handleMenuEvents(gtx layout.Context) {
	if a.menu.fileBtn.Clicked(gtx) {
		if a.menu.open == menuFile {
			a.menu.open = menuClosed
		} else {
			a.menu.open = menuFile
		}
	}
	if a.menu.helpBtn.Clicked(gtx) {
		if a.menu.open == menuHelp {
			a.menu.open = menuClosed
		} else {
			a.menu.open = menuHelp
		}
	}
	if a.menu.dismissBtn.Clicked(gtx) {
		a.menu.open = menuClosed
	}
	if a.menu.lockBtn.Clicked(gtx) && a.vault != nil && !a.locked {
		a.LockVault()
		a.ui.page = PageAuto
		a.menu.open = menuClosed
	}
	if a.menu.refreshBtn.Clicked(gtx) && a.vault != nil && !a.locked {
		a.menu.open = menuClosed
		go func() {
			a.LoadKeys()
			a.postUI(func() { a.invalidate() })
		}()
	}
	if a.menu.logoutBtn.Clicked(gtx) && a.vault != nil {
		a.Logout()
		a.ui.page = PageAuto
		a.menu.open = menuClosed
	}
	if a.menu.aboutBtn.Clicked(gtx) && a.vault != nil {
		a.ui.showAbout = true
		a.menu.open = menuClosed
	}
	if a.menu.rememberChk.Update(gtx) {
		if a.vault != nil && !a.locked {
			a.SetRemember(a.menu.rememberChk.Value)
		}
		a.menu.open = menuClosed
	}
	if a.menu.quitBtn.Clicked(gtx) {
		a.QuitApp()
	}
}

func (a *App) handleMenuShortcuts(gtx layout.Context) {
	for {
		event, ok := gtx.Event(
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: "L", Required: key.ModShortcut},
			key.Filter{Name: "R", Required: key.ModShortcut},
			key.Filter{Name: "Q", Required: key.ModShortcut},
		)
		if !ok {
			return
		}
		keyEvent, ok := event.(key.Event)
		if !ok || keyEvent.State != key.Press {
			continue
		}
		switch keyEvent.Name {
		case key.NameEscape:
			a.menu.open = menuClosed
		case "L":
			if a.vault != nil && !a.locked {
				a.LockVault()
				a.ui.page = PageAuto
			}
		case "R":
			if a.vault != nil && !a.locked {
				go func() {
					a.LoadKeys()
					a.postUI(func() { a.invalidate() })
				}()
			}
		case "Q":
			a.QuitApp()
		}
	}
}

func (a *App) renderApplicationMenuBar(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(34))
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	fillRect(gtx, mdSurfaceContainer)
	return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(a.menuHeader(&a.menu.fileBtn, "文件", a.menu.open == menuFile)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.vault == nil {
					return layout.Dimensions{}
				}
				return a.menuHeader(&a.menu.helpBtn, "帮助", a.menu.open == menuHelp)(gtx)
			}),
		)
	})
}

func (a *App) menuHeader(btn *widget.Clickable, title string, selected bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return material.Clickable(gtx, btn, func(gtx layout.Context) layout.Dimensions {
			if selected || btn.Hovered() {
				fillRect(gtx, mdSurfaceContainerHigh)
			}
			label := material.Body2(a.theme, title)
			label.Color = mdOnSurface
			return layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 12}.Layout(gtx, label.Layout)
		})
	}
}

func (a *App) renderOpenMenu(gtx layout.Context) layout.Dimensions {
	if a.menu.open == menuClosed || (a.menu.open == menuHelp && a.vault == nil) {
		return layout.Dimensions{}
	}
	left := unit.Dp(4)
	if a.menu.open == menuHelp {
		left = unit.Dp(60)
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(34)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.menu.dismissBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: gtx.Constraints.Max}
				})
			})
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(34), Left: left}.Layout(gtx, a.renderMenuPopup)
		}),
	)
}

func (a *App) renderMenuPopup(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(unit.Dp(230))
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	return roundedSurface(gtx, mdSurface, unit.Dp(4), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if a.menu.open == menuHelp {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(a.menuItem(&a.menu.aboutBtn, "关于 bw-lite", "", true)),
				)
			}
			loggedIn, _ := a.menu.state()
			children := make([]layout.FlexChild, 0, 7)
			if loggedIn {
				enabled := !a.locked
				children = append(children,
					layout.Rigid(a.menuItem(&a.menu.refreshBtn, "刷新密钥列表", "Ctrl+R", enabled)),
					layout.Rigid(a.menuItem(&a.menu.lockBtn, "锁定密码库", "Ctrl+L", enabled)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !enabled {
							gtx = gtx.Disabled()
						}
						check := material.CheckBox(a.theme, &a.menu.rememberChk, "记住授权")
						check.Color = mdOnSurface
						return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, check.Layout)
					}),
					layout.Rigid(a.menuSeparator),
					layout.Rigid(a.menuItem(&a.menu.logoutBtn, "登出", "", true)),
				)
			}
			children = append(children, layout.Rigid(a.menuItem(&a.menu.quitBtn, "退出", "Ctrl+Q", true)))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (a *App) menuItem(btn *widget.Clickable, title, shortcut string, enabled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(38))
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
		if !enabled {
			gtx = gtx.Disabled()
		}
		return material.Clickable(gtx, btn, func(gtx layout.Context) layout.Dimensions {
			if enabled && btn.Hovered() {
				fillRect(gtx, mdSurfaceContainer)
			}
			colour := mdOnSurface
			if !enabled {
				colour = color.NRGBA{R: 0x1c, G: 0x1b, B: 0x1f, A: 0x61}
			}
			return layout.Inset{Top: 9, Bottom: 9, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						label := material.Body2(a.theme, title)
						label.Color = colour
						return label.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						label := material.Caption(a.theme, shortcut)
						label.Color = mdOnSurfaceVariant
						return label.Layout(gtx)
					}),
				)
			})
		})
	}
}

func (a *App) menuSeparator(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(9))
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, 1)
		paint.FillShape(gtx.Ops, mdOutlineVariant, clip.Rect{Max: size}.Op())
		return layout.Dimensions{Size: size}
	})
}

// renderStatusInfo 渲染状态信息（版本、Socket 路径、密钥数量）。
func (a *App) renderStatusInfo(gtx layout.Context, state *State) layout.Dimensions {
	return roundedSurface(gtx, mdSurfaceContainer, unit.Dp(12), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							status := "SSH Agent 已连接"
							statusColor := color.NRGBA{R: 0x00, G: 0x6c, B: 0x4c, A: 0xff}
							if state.SocketPath == "" {
								status = "SSH Agent 未启动"
								statusColor = mdError
							}
							label := material.Body1(a.theme, status)
							label.Color = statusColor
							label.Font.Weight = font.Medium
							return label.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							count := material.Body2(a.theme, fmt.Sprintf("%d 个密钥", state.KeyCount))
							count.Color = mdOnSurfaceVariant
							return count.Layout(gtx)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					value := fmt.Sprintf("bw-lite v%s", state.Version)
					if state.SocketPath != "" {
						value += "  ·  " + state.SocketPath
					}
					label := material.Caption(a.theme, value)
					label.Color = mdOnSurfaceVariant
					return label.Layout(gtx)
				}),
			)
		})
	})
}

// renderKeyList 渲染密钥列表。
func (a *App) renderKeyList(gtx layout.Context, state *State) layout.Dimensions {
	return func(gtx layout.Context) layout.Dimensions {
		if len(state.Keys) == 0 {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return material.Body1(a.theme, "暂无 SSH 密钥").Layout(gtx)
			})
		}
		return material.List(a.theme, &a.ui.keyList).Layout(gtx, len(state.Keys), func(gtx layout.Context, index int) layout.Dimensions {
			k := state.Keys[index]
			return a.renderKeyItem(gtx, k)
		})
	}(gtx)
}

// renderKeyItem 渲染单个密钥条目。
func (a *App) renderKeyItem(gtx layout.Context, k KeyInfo) layout.Dimensions {
	// 卡片背景
	cardInset := layout.Inset{Top: 4, Bottom: 4}
	return cardInset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		border := widget.Border{Color: mdOutlineVariant, CornerRadius: unit.Dp(8), Width: unit.Dp(1)}
		return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return roundedSurface(gtx, mdSurfaceContainer, unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Top: 12, Bottom: 12, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						// 密钥名称
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							name := k.Name
							if k.Favorite {
								name = "★ " + name
							}
							lbl := material.Body1(a.theme, name)
							lbl.Font.Weight = font.Bold
							return lbl.Layout(gtx)
						}),
						// 指纹
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							fp := k.Fingerprint
							if len(fp) > 32 {
								fp = fp[:32] + "…"
							}
							return material.Body2(a.theme, fp).Layout(gtx)
						}),
					)
				})
			})
		})
	})
}

// --- 解锁页面 ---

// renderUnlock 渲染解锁页面：主密码输入与解锁/登出按钮。
func (a *App) renderUnlock(gtx layout.Context) layout.Dimensions {
	// 处理回车提交
	for {
		ev, ok := a.ui.unlockInput.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			a.doUnlock()
		}
	}

	if a.ui.unlockBtn.Clicked(gtx) {
		a.doUnlock()
	}
	if a.ui.logoutFromUnlockBtn.Clicked(gtx) {
		a.Logout()
		a.ui.page = PageAuto
	}

	return layout.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(360)))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					title := material.H5(a.theme, "密码库已锁定")
					title.TextSize = unit.Sp(24)
					return title.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					desc := material.Body2(a.theme, "输入主密码以重新加载私钥")
					desc.Color = mdOnSurfaceVariant
					return desc.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(28)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.renderLabeledEditor(gtx, "主密码", &a.ui.unlockInput, "输入主密码")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.renderError(gtx, a.ui.unlockError)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.ui.unlockBtn, "解锁密码库")
					btn.CornerRadius = unit.Dp(22)
					btn.Inset = layout.Inset{Top: 12, Bottom: 12, Left: 24, Right: 24}
					return btn.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.ui.logoutFromUnlockBtn, "登出")
					btn.Background = color.NRGBA{}
					btn.Color = mdPrimary
					btn.CornerRadius = unit.Dp(20)
					return btn.Layout(gtx)
				}),
			)
		})
	})
}

// doUnlock 在后台 goroutine 中执行解锁。
func (a *App) doUnlock() {
	req := UnlockVaultRequest{
		Password: a.ui.unlockInput.Text(),
	}
	if req.Password == "" {
		a.ui.unlockError = "请输入主密码"
		return
	}
	a.ui.unlockError = "正在解锁..."
	a.invalidate()
	go func() {
		a.UnlockVault(req)
		a.postUI(func() {
			a.ui.unlockInput.SetText("")
			if !a.locked {
				a.ui.unlockError = ""
				a.ui.page = PageAuto
			}
			a.invalidate()
		})
	}()
}

// --- 签名确认对话框 ---

// renderSignOverlay 渲染签名确认对话框的半透明遮罩与居中卡片。
func (a *App) renderSignOverlay(gtx layout.Context) layout.Dimensions {
	// 半透明遮罩
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, color.NRGBA{A: 0x99, R: 0, G: 0, B: 0})

	// 居中卡片
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// 限制卡片宽度
		gtx.Constraints.Max.X = gtx.Dp(unit.Dp(360))
		return a.renderSignCard(gtx)
	})
}

// renderSignCard 渲染签名确认卡片内容。
func (a *App) renderSignCard(gtx layout.Context) layout.Dimensions {
	req := a.currentSignRequest()

	// 处理按钮点击
	if a.ui.signApproveBtn.Clicked(gtx) {
		a.RespondSignRequest(true)
	}
	if a.ui.signRejectBtn.Clicked(gtx) {
		a.RespondSignRequest(false)
	}

	// 卡片背景
	border := widget.Border{Color: a.theme.Palette.ContrastBg, CornerRadius: unit.Dp(8), Width: unit.Dp(1)}
	return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fillRect(gtx, a.theme.Palette.Bg)
		inset := layout.UniformInset(unit.Dp(16))
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.H6(a.theme, "签名确认")
					lbl.Font.Weight = font.Bold
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if req == nil {
						return layout.Dimensions{}
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(material.Body1(a.theme, "密钥: "+req.KeyName).Layout),
						layout.Rigid(material.Body2(a.theme, "类型: "+req.SigType).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							fp := req.Fingerprint
							if len(fp) > 40 {
								fp = fp[:40] + "…"
							}
							return material.Body2(a.theme, "指纹: "+fp).Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if req.Namespace == "" {
								return layout.Dimensions{}
							}
							return material.Body2(a.theme, "命名空间: "+req.Namespace).Layout(gtx)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							btn := material.Button(a.theme, &a.ui.signRejectBtn, "拒绝")
							btn.Background = color.NRGBA{A: 0xff, R: 0xc6, G: 0x28, B: 0x28}
							btn.CornerRadius = unit.Dp(8)
							return btn.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							btn := material.Button(a.theme, &a.ui.signApproveBtn, "同意")
							btn.Background = color.NRGBA{A: 0xff, R: 0x2e, G: 0x7d, B: 0x32}
							btn.CornerRadius = unit.Dp(8)
							return btn.Layout(gtx)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return material.Caption(a.theme, "120 秒无响应将自动拒绝").Layout(gtx)
				}),
			)
		})
	})
}

// --- 关于对话框 ---

// renderAboutOverlay 渲染关于对话框的半透明遮罩与居中卡片。
func (a *App) renderAboutOverlay(gtx layout.Context) layout.Dimensions {
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, color.NRGBA{A: 0x99, R: 0, G: 0, B: 0})

	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = gtx.Dp(unit.Dp(320))
		return a.renderAboutCard(gtx)
	})
}

// renderAboutCard 渲染关于卡片内容。
func (a *App) renderAboutCard(gtx layout.Context) layout.Dimensions {
	if a.ui.aboutCloseBtn.Clicked(gtx) {
		a.ui.showAbout = false
	}

	border := widget.Border{Color: a.theme.Palette.ContrastBg, CornerRadius: unit.Dp(8), Width: unit.Dp(1)}
	return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fillRect(gtx, a.theme.Palette.Bg)
		inset := layout.UniformInset(unit.Dp(16))
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.H6(a.theme, "关于 bw-lite")
					lbl.Font.Weight = font.Bold
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(material.Body1(a.theme, fmt.Sprintf("bw-lite %s", a.version)).Layout),
				layout.Rigid(material.Body2(a.theme, "轻量级 Bitwarden SSH Agent").Layout),
				layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
				layout.Rigid(material.Caption(a.theme, "基于 Gio 原生 UI").Layout),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.ui.aboutCloseBtn, "关闭")
					btn.CornerRadius = unit.Dp(8)
					return btn.Layout(gtx)
				}),
			)
		})
	})
}

// --- 通用渲染辅助 ---

// renderLabeledEditor 渲染带标签的输入框。
func (a *App) renderLabeledEditor(gtx layout.Context, label string, editor *widget.Editor, hint string) layout.Dimensions {
	background := mdSurfaceContainerHigh
	if gtx.Focused(editor) {
		background = mdSurfaceContainer
	}
	return roundedSurface(gtx, background, unit.Dp(6), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Top: 9, Bottom: 8, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Caption(a.theme, label)
					lbl.Font.Weight = font.Medium
					lbl.Color = mdOnSurfaceVariant
					return lbl.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ed := material.Editor(a.theme, editor, hint)
					ed.Color = mdOnSurface
					ed.HintColor = color.NRGBA{R: 0x74, G: 0x77, B: 0x75, A: 0xff}
					ed.TextSize = unit.Sp(16)
					return ed.Layout(gtx)
				}),
			)
		})
	})
}

// renderError 渲染错误信息（空字符串时返回零尺寸）。
func (a *App) renderError(gtx layout.Context, msg string) layout.Dimensions {
	if msg == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return roundedSurface(gtx, mdErrorContainer, unit.Dp(12), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(a.theme, msg)
				lbl.Color = mdOnErrorContainer
				return lbl.Layout(gtx)
			})
		})
	})
}

// roundedSurface 先测量内容，再在内容后方绘制圆角背景。
func roundedSurface(gtx layout.Context, background color.NRGBA, radius unit.Dp, content layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()
	r := gtx.Dp(radius)
	clipStack := clip.RRect{
		Rect: image.Rectangle{Max: dims.Size},
		NE:   r,
		NW:   r,
		SE:   r,
		SW:   r,
	}.Push(gtx.Ops)
	paint.Fill(gtx.Ops, background)
	clipStack.Pop()
	call.Add(gtx.Ops)
	return dims
}

// fillRect 用指定颜色填充当前可绘制区域。
func fillRect(gtx layout.Context, c color.NRGBA) {
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, c)
}
