package app

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"bw-lite/internal/logger"

	native "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/app/iconpng"
	"github.com/vivaui/viva/app/singleinstance"
	"github.com/vivaui/viva/flex"
	"github.com/vivaui/viva/ui"
)

func (a *App) emitEvent(event string, data ...any) {
	if a.onEvent != nil {
		a.onEvent(event, data...)
	}
}

var vivaTree ui.Tree
var vivaPage = vivaTree.Feature("vault")
var vivaKeys = vivaTree.Feature("keys")
var vivaProviders = vivaTree.Feature("providers")
var vivaKeyRows = vivaTree.Feature("key-rows")
var vivaKeyMenus = vivaTree.Feature("key-menus")
var vivaMenus = vivaTree.Feature("menus")

//go:embed icon.png
var vivaIconPNG []byte

func vivaID(name string) ui.ID { return vivaTree.ID(vivaPage, name) }

type vivaUI struct {
	service                        *App
	state                          *State
	window                         *native.Window
	invalidator                    native.Invalidator
	updateMu                       sync.Mutex
	updates                        []func()
	application                    *native.Application
	view                           flex.View
	workers                        sync.WaitGroup
	server, email, password, token flex.Field
	challenge                      *LoginResponse
	provider                       int
	providerMenu                   flex.SelectState
	remember2FA                    bool
	refresh                        bool
	busy                           bool
	message                        string
	signRequest                    map[string]string
	logoutConfirm                  bool
	tray                           *native.StatusItem
	icon                           native.WindowIcon
	keyMenu                        int
	showPassword                   bool
	menuOpen                       int
	about                          bool
	savedSession                   bool
}

// RunViva 启动独立的原生界面，业务调用在后台串行执行。
func RunViva(version string, verbose bool) error {
	m := newVivaUI(NewApp(version))
	icon, err := iconpng.Decode(vivaIconPNG)
	if err != nil {
		return err
	}
	m.icon = icon
	m.service.SetVerbose(verbose)
	// 在窗口创建前处理重复启动，窗口就绪后再投递激活消息。
	var launchMu sync.Mutex
	var activate func()
	launchPending := false
	claim, primary, err := singleinstance.SingleInstance("com.bw-lite.desktop", os.Args[1:], func([]string) {
		launchMu.Lock()
		defer launchMu.Unlock()
		if activate != nil {
			activate()
		} else {
			launchPending = true
		}
	})
	if err != nil {
		return err
	}
	if !primary {
		return nil
	}
	defer claim.Close()
	defer func() {
		m.service.RespondSignRequest(false)
		m.workers.Wait()
		if m.service.agentCancel != nil {
			m.service.agentCancel()
		}
		_ = m.service.ServiceShutdown()
	}()
	return native.RunApplication(func(application *native.Application) error {
		m.application = application
		var canvas ui.Canvas
		window, err := application.OpenWindow(m.config(), &canvas)
		if err != nil {
			return err
		}
		m.window = window
		m.service.onEvent = func(event string, data ...any) {
			m.post(func() { m.event(event, data...) })
		}
		m.tray, err = application.AddStatusItem(native.StatusItemConfig{
			Tooltip: "bw-lite SSH Agent", Icon: m.icon.StatusIcon(32),
			OnClick: func(native.StatusClick) { window.Show() }, Menu: m.trayMenu,
		})
		if err != nil {
			logger.Warn("托盘不可用: %v", err)
			m.message = "系统托盘不可用，关闭窗口将退出应用"
		}
		launchMu.Lock()
		activate = func() { m.post(window.Show) }
		if launchPending {
			activate()
		}
		launchMu.Unlock()
		m.run(func() func() {
			saved, err := m.service.GetSavedSession()
			state := m.service.GetState()
			return func() {
				m.state = state
				if err != nil {
					m.message = err.Error()
				}
				if saved != nil {
					m.savedSession = true
					m.server.SetText(saved.ServerURL)
					m.email.SetText(saved.Email)
				}
			}
		})
		return nil
	})
}

func newVivaUI(service *App) *vivaUI {
	m := &vivaUI{service: service, state: service.GetState(), keyMenu: -1, menuOpen: -1, remember2FA: true}
	m.password.Secure = true
	return m
}

func (m *vivaUI) config() native.Config {
	return native.Config{
		Tree: &vivaTree, Title: "bw-lite", Icon: m.icon, Width: 420, Height: 700, MinWidth: 420, MinHeight: 600,
		Paint: m.paint, TextInput: flex.Fields(&m.server, &m.email, &m.password, &m.token),
		OnShortcut: func(event ui.KeyEvent) ui.EventResult {
			if event.Modifiers&(ui.ModifierControl|ui.ModifierMeta) == 0 {
				return ui.EventResult{}
			}
			switch strings.ToLower(event.Text) {
			case "q":
				m.application.Quit()
			case "l":
				if m.state.LoggedIn && !m.state.Locked && !m.busy {
					m.lock()
				}
			case "r":
				if m.state.LoggedIn && !m.busy {
					m.requestRefresh()
				}
			default:
				return ui.EventResult{}
			}
			return ui.EventResult{Handled: true, Repaint: true}
		},
		OnScroll: func(event ui.ScrollEvent) ui.EventResult {
			if m.providerMenu.Open {
				return m.providerMenu.Wheel(event)
			}
			return m.view.Wheel(event)
		},
		OnKey: func(event ui.KeyEvent) ui.EventResult {
			if m.menuOpen >= 0 && event.Key == ui.KeyEscape {
				m.menuOpen = -1
				return ui.EventResult{Handled: true, Repaint: true}
			}
			if m.keyMenu >= 0 && event.Key == ui.KeyEscape {
				m.keyMenu = -1
				return ui.EventResult{Handled: true, Repaint: true}
			}
			return m.providerMenu.Key(event)
		},
		OnPointer: func(event ui.PointerEvent) ui.EventResult {
			if event.Kind == ui.PointerDown && m.menuOpen >= 0 && event.Target.Scope() != vivaMenus {
				m.menuOpen = -1
				return ui.EventResult{Repaint: true}
			}
			if event.Kind == ui.PointerDown && m.keyMenu >= 0 && event.Target.Scope() != vivaKeys && event.Target.Scope() != vivaKeyMenus && event.Target.Scope() != vivaKeyRows {
				m.keyMenu = -1
				return ui.EventResult{Repaint: true}
			}
			if event.Kind == ui.PointerDown && event.Button == ui.PointerButtonSecondary {
				if i, ok := event.Target.In(vivaKeyRows); ok {
					m.keyMenu = i
					return ui.EventResult{Handled: true, Repaint: true}
				}
			}
			return ui.EventResult{}
		},
		Invalidator: &m.invalidator,
		OnWake: func() {
			m.updateMu.Lock()
			updates := m.updates
			m.updates = nil
			m.updateMu.Unlock()
			for _, update := range updates {
				update()
			}
		},
		OnCloseRequest: func(allow func()) {
			if m.tray != nil {
				m.window.Hide()
			} else {
				allow()
			}
		},
	}
}

func (m *vivaUI) post(update func()) {
	m.updateMu.Lock()
	m.updates = append(m.updates, update)
	m.updateMu.Unlock()
	m.invalidator.Invalidate()
}

func (m *vivaUI) run(work func() func()) {
	if m.busy {
		return
	}
	m.busy = true
	m.message = ""
	m.workers.Go(func() {
		complete := work()
		m.post(func() { m.busy = false; complete() })
	})
}

func (m *vivaUI) event(event string, data ...any) {
	switch event {
	case "show-window":
		m.window.Show()
	case "unlock-error":
		if len(data) > 0 {
			m.message = fmt.Sprint(data[0])
		}
	case "sign-request":
		var request map[string]string
		if len(data) == 0 || json.Unmarshal([]byte(fmt.Sprint(data[0])), &request) != nil {
			m.service.RespondSignRequest(false)
			return
		}
		m.signRequest = request
		m.window.Show()
	case "sign-request-done":
		m.signRequest = nil
	}
}

func (m *vivaUI) login(importEdge bool) {
	if m.busy {
		return
	}
	req := LoginRequest{ServerURL: m.server.Text(), Email: m.email.Text(), Password: m.password.Text()}
	if m.refresh {
		req.ServerURL, req.Email = m.state.ServerURL, m.state.Email
	}
	if m.challenge != nil {
		providers := m.challenge.TwoFactorProviders
		if m.provider < 0 || m.provider >= len(providers) || !providers[m.provider].SupportsCode {
			m.message = "该验证方式需要外部交互，请选择支持验证码的方式"
			return
		}
		req.HasTwoFactorRequest, req.TwoFactorProvider = true, providers[m.provider].ID
		req.TwoFactorToken, req.RememberTwoFactor = m.token.Text(), m.remember2FA
	}
	refresh := m.refresh
	m.run(func() func() {
		var response LoginResponse
		switch {
		case importEdge:
			response = m.service.ImportEdgeCache(req)
		case refresh:
			response = m.service.RefreshKeys(req)
		default:
			response = m.service.Login(req)
		}
		if response.Success && !refresh {
			state := m.service.LoadKeys()
			if state.Locked {
				response.Error = "加载密钥失败，请解锁后重试"
			} else if state.KeyCount > 0 {
				m.service.StartAgent()
			}
		}
		state := m.service.GetState()
		return func() {
			m.state, m.message = state, response.Error
			if response.Needs2FA {
				m.challenge = &response
				m.provider = 0
				for i, provider := range response.TwoFactorProviders {
					if provider.ID == response.DefaultTwoFactorProvider {
						m.provider = i
						break
					}
				}
				m.token.SetText("")
			} else if response.Success {
				m.resetAuth()
				if importEdge && m.message == "" {
					m.message = fmt.Sprintf("已导入 %d 个个人 SSH Key，跳过 %d 个组织 SSH Key", response.ImportedKeys, response.OrganizationSkipped)
				}
				if state.KeyCount > 0 && state.SocketPath == "" && !state.Locked {
					m.message = "SSH Agent 启动失败，请检查日志和系统 SSH Agent 是否占用套接字"
				}
			}
		}
	})
}

func (m *vivaUI) resetAuth() {
	m.password.SetText("")
	m.password.Secure, m.showPassword = true, false
	m.token.SetText("")
	m.challenge, m.refresh = nil, false
	m.providerMenu = flex.SelectState{}
}

func (m *vivaUI) sendEmail() {
	req := SendTwoFactorEmailRequest{ServerURL: m.server.Text(), Email: m.email.Text(), Password: m.password.Text()}
	if m.refresh {
		req.ServerURL, req.Email = m.state.ServerURL, m.state.Email
	}
	m.run(func() func() {
		err := m.service.SendTwoFactorEmail(req)
		return func() {
			if err != nil {
				m.message = err.Error()
			} else {
				m.message = "验证码已发送，请检查邮箱"
			}
		}
	})
}

func (m *vivaUI) lock() {
	m.run(func() func() {
		state := m.service.LockVault()
		return func() { m.state = state; m.keyMenu = -1; m.resetAuth() }
	})
}

func (m *vivaUI) unlock() {
	req := UnlockVaultRequest{Password: m.password.Text()}
	m.run(func() func() {
		state := m.service.UnlockVault(req)
		if !state.Locked && state.KeyCount > 0 && state.SocketPath == "" {
			state = m.service.StartAgent()
		}
		return func() { m.state = state; m.password.SetText("") }
	})
}

func (m *vivaUI) setRemember() {
	remember := !m.state.Remember
	m.run(func() func() {
		state, err := m.service.SetRemember(remember)
		return func() {
			m.state = state
			if err != nil {
				m.message = err.Error()
			}
		}
	})
}

func (m *vivaUI) requestRefresh() {
	if m.busy {
		return
	}
	if m.state.Offline || m.state.Locked {
		m.resetAuth()
		m.refresh = true
		return
	}
	m.run(func() func() {
		response := m.service.RefreshKeys(LoginRequest{})
		state := m.service.GetState()
		return func() {
			m.state, m.message = state, response.Error
			if !response.Success {
				m.resetAuth()
				m.refresh = true
			}
		}
	})
}

func (m *vivaUI) copy(value string) {
	if err := native.SetClipboardText(value); err != nil {
		m.message = err.Error()
	} else {
		m.message = "已复制到剪贴板"
	}
}

func (m *vivaUI) trayMenu() []native.MenuItem {
	items := []native.MenuItem{
		{Title: "打开主界面", OnSelect: m.window.Show},
	}
	items = append(items, native.MenuItem{Separator: true})
	if m.state.LoggedIn {
		item := native.MenuItem{Title: "锁定密码库", Disabled: m.busy, OnSelect: m.lock}
		if m.state.Locked {
			item.Title = "解锁密码库"
			item.OnSelect = m.window.Show
		}
		items = append(items, item, native.MenuItem{Separator: true})
	}
	return append(items, native.MenuItem{Title: "退出", OnSelect: m.application.Quit})
}

func (m *vivaUI) fileMenu() []native.MenuItem {
	var items []native.MenuItem
	if m.state.LoggedIn {
		if m.state.Locked {
			items = append(items, native.MenuItem{Title: "解锁密码库", Disabled: m.busy, OnSelect: m.window.Show})
		} else {
			items = append(items, native.MenuItem{Title: "锁定密码库", Disabled: m.busy, OnSelect: m.lock})
		}
		items = append(items, native.MenuItem{Title: "记住授权", Checked: m.state.Remember, Disabled: m.busy, OnSelect: m.setRemember})
		items = append(items,
			native.MenuItem{Title: "刷新密钥列表", Disabled: m.busy, OnSelect: func() { m.requestRefresh(); m.window.Show() }},
			native.MenuItem{Title: "登出", Disabled: m.busy, OnSelect: func() { m.logoutConfirm = true; m.window.Show() }},
		)
	}
	return items
}
