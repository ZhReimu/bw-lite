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
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/font"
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
	keyList    widget.List
	lockBtn    widget.Clickable
	refreshBtn widget.Clickable
	logoutBtn  widget.Clickable

	// --- 解锁页面 ---
	unlockInput         widget.Editor
	unlockBtn           widget.Clickable
	logoutFromUnlockBtn widget.Clickable
	unlockError         string

	// --- 签名确认对话框 ---
	signApproveBtn widget.Clickable
	signRejectBtn  widget.Clickable

	// --- 关于对话框 ---
	aboutBtn      widget.Clickable
	aboutCloseBtn widget.Clickable
	showAbout     bool
}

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

	return ui
}

// Run 启动 Gio 窗口事件循环。此方法阻塞直到窗口销毁。
// 应在单独的 goroutine 中调用，主 goroutine 调用 app.Main() 阻塞。
func (a *App) Run() {
	// 创建 Gio 窗口与 Material 主题
	a.window = new(app.Window)
	a.theme = material.NewTheme()
	// 使用 NoSystemFonts 避免在无系统字体的环境下出错；
	// gofont 已作为默认集合内嵌，可渲染中文（基础字形）
	a.theme.Shaper = text.NewShaper(text.NoSystemFonts())
	a.ui = newUIState()
	a.menu = newMenuRefs()

	// 配置窗口尺寸与标题
	a.window.Option(
		app.Size(unit.Dp(440), unit.Dp(640)),
		app.MinSize(unit.Dp(380), unit.Dp(520)),
		app.Title("bw-lite"),
	)

	// 启动服务（日志输出）
	a.Startup()

	// 恢复保存的登录配置，预填服务器地址与邮箱
	if saved := a.GetSavedSession(); saved != nil {
		a.ui.serverInput.SetText(saved.ServerURL)
		a.ui.emailInput.SetText(saved.Email)
	}

	// Gio 事件循环
	var ops op.Ops
	for {
		e := a.window.Event()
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

	// 使用 Stack 叠加模态对话框
	return layout.Stack{}.Layout(gtx,
		layout.Stacked(content),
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
		_ = a.ClearSession()
		a.ui.serverInput.SetText("")
		a.ui.emailInput.SetText("")
		a.ui.loginError = "已清除保存的登录配置"
	}

	inset := layout.UniformInset(unit.Dp(16))
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// 标题
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return material.H5(a.theme, "bw-lite 登录").Layout(gtx)
				})
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			// 服务器地址
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderLabeledEditor(gtx, "服务器地址", &a.ui.serverInput, "https://vault.example.com")
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			// 邮箱
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderLabeledEditor(gtx, "邮箱", &a.ui.emailInput, "user@example.com")
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			// 密码
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderLabeledEditor(gtx, "主密码", &a.ui.passwordInput, "")
			}),
			// 2FA 区域
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !a.ui.needs2FA {
					return layout.Dimensions{}
				}
				return a.renderTwoFactorArea(gtx)
			}),
			// 错误信息
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderError(gtx, a.ui.loginError)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			// 登录按钮 / 加载中提示
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.ui.loginLoading {
					return layout.Center.Layout(gtx, material.Loader(a.theme).Layout)
				}
				btn := material.Button(a.theme, &a.ui.loginBtn, "登录")
				btn.CornerRadius = unit.Dp(8)
				return btn.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			// 清除保存的配置
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.ui.clearSessionBtn, "清除保存的配置")
				btn.Background = transparentButtonBg(a.theme)
				btn.Color = a.theme.Palette.Fg
				btn.CornerRadius = unit.Dp(8)
				return btn.Layout(gtx)
			}),
		)
	})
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
	// 处理菜单与按钮事件
	a.handleMainEvents(gtx)

	state := a.GetState()

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// 顶部菜单栏
		layout.Rigid(a.renderMenuBar),
		// 状态信息
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.renderStatusInfo(gtx, state)
		}),
		// 密钥列表（占据剩余空间）
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.renderKeyList(gtx, state)
		}),
		// 底部操作栏
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.renderMainActions(gtx, state)
		}),
	)
}

// handleMainEvents 处理主页面的按钮点击事件。
func (a *App) handleMainEvents(gtx layout.Context) {
	if a.ui.lockBtn.Clicked(gtx) {
		a.LockVault()
		a.ui.page = PageAuto // 切换到解锁页面
	}
	if a.ui.refreshBtn.Clicked(gtx) {
		// 刷新 = 重新加载密钥（若已锁定则解锁流程）
		go func() {
			a.LoadKeys()
			a.postUI(func() { a.invalidate() })
		}()
	}
	if a.ui.logoutBtn.Clicked(gtx) {
		a.Logout()
		a.ui.page = PageAuto // 切换到登录页面
	}
	if a.ui.aboutBtn.Clicked(gtx) {
		a.ui.showAbout = true
	}
	// 记住授权开关
	if a.menu.rememberChk.Update(gtx) {
		a.SetRemember(a.menu.rememberChk.Value)
	}
	// 退出菜单
	if a.menu.quitBtn.Clicked(gtx) {
		a.QuitApp()
	}
}

// renderMenuBar 渲染顶部菜单栏（水平按钮组）。
func (a *App) renderMenuBar(gtx layout.Context) layout.Dimensions {
	// 仅在已登录时显示菜单
	if a.vault == nil {
		return layout.Dimensions{}
	}
	inset := layout.Inset{Top: 4, Bottom: 4, Left: 8, Right: 8}
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
			// 记住授权复选框
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.vault == nil || a.locked {
					return layout.Dimensions{}
				}
				chk := material.CheckBox(a.theme, &a.menu.rememberChk, "记住授权")
				chk.Color = a.theme.Palette.Fg
				return chk.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			// 锁定按钮
			layout.Rigid(a.menuButton(&a.ui.lockBtn, "锁定", !a.locked)),
			// 刷新按钮
			layout.Rigid(a.menuButton(&a.ui.refreshBtn, "刷新", !a.locked)),
			// 登出按钮
			layout.Rigid(a.menuButton(&a.ui.logoutBtn, "登出", true)),
			// 关于按钮
			layout.Rigid(a.menuButton(&a.ui.aboutBtn, "关于", true)),
			// 退出按钮
			layout.Rigid(a.menuButton(&a.menu.quitBtn, "退出", true)),
		)
	})
}

// menuButton 返回一个菜单按钮渲染函数。
// enabled 为 false 时按钮禁用。
func (a *App) menuButton(btn *widget.Clickable, text string, enabled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		b := material.Button(a.theme, btn, text)
		b.CornerRadius = unit.Dp(4)
		b.Inset = layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 10}
		if !enabled {
			b.Background = disabledButtonBg(a.theme)
		}
		if !enabled {
			gtx = gtx.Disabled()
		}
		return b.Layout(gtx)
	}
}

// renderStatusInfo 渲染状态信息（版本、Socket 路径、密钥数量）。
func (a *App) renderStatusInfo(gtx layout.Context, state *State) layout.Dimensions {
	inset := layout.Inset{Top: 8, Bottom: 8, Left: 16, Right: 16}
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.Body1(a.theme, fmt.Sprintf("bw-lite v%s", state.Version)).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if state.SocketPath == "" {
					return material.Body2(a.theme, "SSH Agent 未启动").Layout(gtx)
				}
				return material.Body2(a.theme, "Socket: "+state.SocketPath).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.Body2(a.theme, fmt.Sprintf("密钥数量: %d", state.KeyCount)).Layout(gtx)
			}),
		)
	})
}

// renderKeyList 渲染密钥列表。
func (a *App) renderKeyList(gtx layout.Context, state *State) layout.Dimensions {
	inset := layout.Inset{Left: 16, Right: 16}
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if len(state.Keys) == 0 {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return material.Body1(a.theme, "暂无 SSH 密钥").Layout(gtx)
			})
		}
		return material.List(a.theme, &a.ui.keyList).Layout(gtx, len(state.Keys), func(gtx layout.Context, index int) layout.Dimensions {
			k := state.Keys[index]
			return a.renderKeyItem(gtx, k)
		})
	})
}

// renderKeyItem 渲染单个密钥条目。
func (a *App) renderKeyItem(gtx layout.Context, k KeyInfo) layout.Dimensions {
	// 卡片背景
	cardInset := layout.Inset{Top: 4, Bottom: 4}
	return cardInset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		border := widget.Border{Color: borderColor(a.theme), CornerRadius: unit.Dp(4), Width: unit.Dp(1)}
		return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			inset := layout.UniformInset(unit.Dp(8))
			return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
}

// renderMainActions 渲染底部操作栏。
func (a *App) renderMainActions(gtx layout.Context, state *State) layout.Dimensions {
	inset := layout.Inset{Top: 8, Bottom: 8, Left: 16, Right: 16}
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		_ = state
		return layout.Dimensions{}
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

	inset := layout.UniformInset(unit.Dp(16))
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return material.H5(a.theme, "密码库已锁定").Layout(gtx)
				})
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderLabeledEditor(gtx, "主密码", &a.ui.unlockInput, "")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderError(gtx, a.ui.unlockError)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.ui.unlockBtn, "解锁")
				btn.CornerRadius = unit.Dp(8)
				return btn.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.ui.logoutFromUnlockBtn, "登出")
				btn.Background = transparentButtonBg(a.theme)
				btn.Color = a.theme.Palette.Fg
				btn.CornerRadius = unit.Dp(8)
				return btn.Layout(gtx)
			}),
		)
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
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(a.theme, label)
			lbl.Font.Weight = font.Medium
			return lbl.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ed := material.Editor(a.theme, editor, hint)
			ed.Color = a.theme.Palette.Fg
			ed.HintColor = mutedColor(a.theme.Palette.Fg)
			ed.TextSize = a.theme.TextSize
			return ed.Layout(gtx)
		}),
	)
}

// renderError 渲染错误信息（空字符串时返回零尺寸）。
func (a *App) renderError(gtx layout.Context, msg string) layout.Dimensions {
	if msg == "" {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(a.theme, msg)
			lbl.Color = color.NRGBA{A: 0xff, R: 0xc6, G: 0x28, B: 0x28}
			return lbl.Layout(gtx)
		}),
	)
}

// fillRect 用指定颜色填充当前可绘制区域。
func fillRect(gtx layout.Context, c color.NRGBA) {
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, c)
}

// transparentButtonBg 返回接近透明的按钮背景色。
func transparentButtonBg(th *material.Theme) color.NRGBA {
	return mutedColor(th.Palette.Fg)
}

// disabledButtonBg 返回禁用状态下的按钮背景色。
func disabledButtonBg(th *material.Theme) color.NRGBA {
	return mutedColor(th.Palette.ContrastBg)
}

// mutedColor 将颜色降低不透明度，呈现柔和效果。
func mutedColor(c color.NRGBA) color.NRGBA {
	return color.NRGBA{A: uint8(float32(c.A) * 0.3), R: c.R, G: c.G, B: c.B}
}

// borderColor 返回卡片边框颜色。
func borderColor(th *material.Theme) color.NRGBA {
	return mutedColor(th.Palette.Fg)
}

// registerQuitKey 注册 Ctrl+Q 退出快捷键（占位，Gio 需在 key.Filter 中处理）。
func registerQuitKey() {
	_ = time.Now // 保留 time 导入，便于后续扩展计时功能
}

// 确保 key 包被引用（用于后续扩展键盘快捷键）
var _ key.Event
