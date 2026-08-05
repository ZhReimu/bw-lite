package ui

import (
	"fmt"

	appcore "bw-lite/internal/app"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
)

const applicationID = "com.github.hakuro.bw-lite"

// Backend 描述 Fyne 界面需要的业务能力，并允许使用内存实现进行界面测试。
type Backend interface {
	SetSignConfirmFn(appcore.SignConfirmFunc)
	GetSavedSession() *appcore.LoginRequest
	Login(appcore.LoginRequest) appcore.LoginResponse
	SendTwoFactorEmail(appcore.SendTwoFactorEmailRequest) error
	LoadKeys() (*appcore.State, error)
	StartAgent() *appcore.State
	LockVault() *appcore.State
	UnlockVault(appcore.UnlockVaultRequest) (*appcore.State, error)
	SetRemember(bool) *appcore.State
	GetState() *appcore.State
	Logout() *appcore.State
	ClearSession() error
	Cleanup()
}

// Controller 管理唯一主窗口、页面状态和系统托盘。
type Controller struct {
	fyneApp fyne.App
	backend Backend
	window  fyne.Window
	state   *appcore.State

	loginView     *LoginView
	dashboardView *DashboardView
	menuTray      *MenuTray
}

// NewController 使用生产 Fyne 应用创建控制器。
func NewController(backend Backend) *Controller {
	return NewControllerWithApp(backend, fyneapp.NewWithID(applicationID))
}

// NewControllerWithApp 使用指定的 Fyne 应用创建控制器，主要供测试使用。
func NewControllerWithApp(backend Backend, application fyne.App) *Controller {
	icon := appIconResource()
	application.SetIcon(icon)
	application.Settings().SetTheme(NewMaterialTheme())

	c := &Controller{
		fyneApp: application,
		backend: backend,
		state:   backend.GetState(),
	}
	c.window = application.NewWindow("bw-lite")
	c.window.SetIcon(icon)
	// 仅作为常驻托盘应用的辅助主窗口，不设置为 Master，避免抢占焦点或被当作主入口。
	// 尺寸 380x640 接近 iPhone 竖屏比例，与 iOS 设置应用的视觉密度对齐。
	c.window.Resize(fyne.NewSize(380, 640))
	c.window.SetFixedSize(true)
	c.window.CenterOnScreen()
	c.window.SetCloseIntercept(c.window.Hide)

	if deskApp, ok := application.(desktop.App); ok {
		c.menuTray = NewMenuTray(c, deskApp)
	}
	backend.SetSignConfirmFn(c.ConfirmSign)
	return c
}

// Run 初始化页面并启动 Fyne 主循环。
func (c *Controller) Run() {
	if c.state != nil && c.state.LoggedIn {
		c.showDashboard(c.state)
	} else {
		c.showLogin(nil)
	}
	c.window.Show()
	c.fyneApp.Run()
	c.backend.Cleanup()
}

func (c *Controller) showLogin(existing *LoginView) {
	if existing == nil {
		existing = NewLoginView(c, c.backend.GetSavedSession())
	}
	c.loginView = existing
	c.dashboardView = nil
	c.state = c.backend.GetState()
	c.window.SetTitle("bw-lite - 登录")
	c.window.Resize(fyne.NewSize(380, 640))
	c.window.SetContent(existing.Build())
	c.refreshMenus()
}

func (c *Controller) showDashboard(state *appcore.State) {
	if state == nil {
		state = c.backend.GetState()
	}
	c.state = state
	c.loginView = nil
	c.dashboardView = NewDashboardView(c, state)
	c.window.SetTitle("bw-lite")
	c.window.Resize(fyne.NewSize(380, 640))
	c.window.SetContent(c.dashboardView.Build())
	c.refreshMenus()
	c.window.Show()
	c.window.RequestFocus()
}

func (c *Controller) finishLogin(warning string) {
	go func() {
		state, err := c.backend.LoadKeys()
		if err == nil {
			state = c.backend.StartAgent()
		}
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(fmt.Errorf("加载密钥失败: %w", err), c.window)
			}
			c.showDashboard(state)
			if warning != "" {
				dialog.ShowInformation("提示", warning, c.window)
			}
		})
	}()
}

func (c *Controller) refreshKeys() {
	if c.state == nil || !c.state.LoggedIn || c.state.Locked {
		return
	}
	go func() {
		state, err := c.backend.LoadKeys()
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(fmt.Errorf("刷新密钥失败: %w", err), c.window)
				return
			}
			c.showDashboard(state)
		})
	}()
}

func (c *Controller) lockVault() {
	if c.state == nil || !c.state.LoggedIn || c.state.Locked {
		return
	}
	c.showDashboard(c.backend.LockVault())
}

func (c *Controller) unlockVault(password string) {
	go func() {
		state, err := c.backend.UnlockVault(appcore.UnlockVaultRequest{Password: password})
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(fmt.Errorf("解锁失败: %w", err), c.window)
				return
			}
			c.showDashboard(state)
		})
	}()
}

func (c *Controller) setRemember(remember bool) {
	c.showDashboard(c.backend.SetRemember(remember))
}

func (c *Controller) logout() {
	c.backend.Logout()
	c.showLogin(nil)
}

func (c *Controller) refreshMenus() {
	if c.menuTray == nil {
		return
	}
	c.window.SetMainMenu(c.menuTray.BuildMainMenu(c.state))
	c.menuTray.Update(c.state)
}

func (c *Controller) showMainWindow() {
	c.window.Show()
	c.window.RequestFocus()
}

func (c *Controller) quit() {
	c.backend.Cleanup()
	c.fyneApp.Quit()
}

func (c *Controller) copyToClipboard(value, label string) {
	writeClipboard(c.window.Clipboard(), value)
	dialog.ShowInformation("已复制", label+"已复制到剪贴板", c.window)
}

func writeClipboard(clipboard fyne.Clipboard, value string) {
	clipboard.SetContent(value)
}

func appIconResource() fyne.Resource {
	return fyne.NewStaticResource("app-icon.png", appcore.GetAppIconBytes())
}
