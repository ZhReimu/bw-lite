package main

import (
        _ "embed"
        "fmt"
        "runtime"

        "github.com/wailsapp/wails/v3/pkg/application"
        "github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icon.png
var trayIconBytes []byte

// 菜单项引用（用于动态更新状态）
type menuRefs struct {
        // 文件菜单项
        mLockVault   *application.MenuItem
        mRemember    *application.MenuItem // checkbox 类型
        mRefreshKeys *application.MenuItem
        mLogout      *application.MenuItem

        // 托盘菜单项
        mTrayShow   *application.MenuItem
        mTrayLock   *application.MenuItem
        mTrayUnlock *application.MenuItem
        mTrayLight  *application.MenuItem // 轻量模式 checkbox
        mTrayQuit   *application.MenuItem
}

// buildAppMenu 构建应用菜单
func buildAppMenu(app *application.App, appService *App, window *application.WebviewWindow) *menuRefs {
        menu := app.NewMenu()
        refs := &menuRefs{}

        fileMenu := menu.AddSubmenu("文件")

        refs.mLockVault = fileMenu.Add("锁定密码库").
                SetAccelerator("CmdOrCtrl+l").
                OnClick(func(ctx *application.Context) {
                        state := appService.LockVault()
                        app.Event.Emit("state-changed", state)
                })

        fileMenu.AddSeparator()

        // 使用 checkbox 类型，点击时自动切换勾选状态
        refs.mRemember = fileMenu.AddCheckbox("记住授权", false).
                OnClick(func(ctx *application.Context) {
                        // checkbox 类型会自动切换 checked 状态
                        newVal := refs.mRemember.Checked()
                        appService.SetRemember(newVal)
                        app.Event.Emit("state-changed", appService.GetState())
                })

        refs.mRefreshKeys = fileMenu.Add("刷新密钥列表").
                SetAccelerator("CmdOrCtrl+r").
                OnClick(func(ctx *application.Context) {
                        state := appService.GetState()
                        app.Event.Emit("state-changed", state)
                })

        fileMenu.AddSeparator()

        refs.mLogout = fileMenu.Add("登出").
                OnClick(func(ctx *application.Context) {
                        state := appService.Logout()
                        app.Event.Emit("state-changed", state)
                })

        fileMenu.AddSeparator()

        fileMenu.Add("退出").
                SetAccelerator("CmdOrCtrl+q").
                OnClick(func(ctx *application.Context) {
                        appService.QuitApp()
                })

        if runtime.GOOS == "darwin" {
                menu.AddRole(application.EditMenu)
        }

        helpMenu := menu.AddSubmenu("帮助")
        helpMenu.Add("关于").
                OnClick(func(ctx *application.Context) {
                        app.Dialog.Info().
                                SetTitle("关于 bw-lite").
                                SetMessage(fmt.Sprintf("bw-lite %s\n轻量级 Bitwarden SSH Agent", appService.version)).
                                Show()
                })

        app.Menu.Set(menu)

        // Windows/Linux 需要显式将菜单设置到窗口上
        // macOS 的菜单是全局的，SetMenu 是 no-op
        window.SetMenu(menu)

        // 初始状态：未登录，隐藏登录后才能用的菜单项
        refs.setLoggedIn(false)

        return refs
}

// setLoggedIn 根据登录状态显示/隐藏菜单项
func (r *menuRefs) setLoggedIn(loggedIn bool) {
        hidden := !loggedIn
        r.mLockVault.SetHidden(hidden)
        r.mRemember.SetHidden(hidden)
        r.mRefreshKeys.SetHidden(hidden)
        r.mLogout.SetHidden(hidden)
}

// setRemember 更新记住授权菜单的勾选状态
func (r *menuRefs) setRemember(remember bool) {
        r.mRemember.SetChecked(remember)
}

// createWindow 创建新的主窗口
func createWindow(app *application.App, appService *App) *application.WebviewWindow {
        newWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
                Title:            "bw-lite",
                Width:            420,
                Height:           600,
                MinWidth:         360,
                MinHeight:        500,
                BackgroundColour: application.NewRGB(253, 248, 245),
                URL:              "/",
                Hidden:           false,
        })
        appService.SetWindow(newWindow)

        // 窗口关闭时隐藏而非退出
        newWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
                e.Cancel()
                newWindow.Hide()
        })

        return newWindow
}

// buildSystemTray 构建系统托盘
func buildSystemTray(app *application.App, appService *App, window *application.WebviewWindow) *menuRefs {
        refs := &menuRefs{}

        tray := app.SystemTray.New()
        tray.SetIcon(trayIconBytes)
        tray.SetTooltip("bw-lite SSH Agent")

        trayMenu := app.NewMenu()

        refs.mTrayShow = trayMenu.Add("打开主界面")
        trayMenu.AddSeparator()

        refs.mTrayLock = trayMenu.Add("锁定密码库")
        refs.mTrayUnlock = trayMenu.Add("解锁密码库")
        trayMenu.AddSeparator()

        // 轻量模式 checkbox
        refs.mTrayLight = trayMenu.AddCheckbox("轻量模式", false).
                OnClick(func(ctx *application.Context) {
                        lightMode := refs.mTrayLight.Checked()
                        if lightMode {
                                // 进入轻量模式：隐藏窗口并释放 WebView2 资源
                                if appService.window != nil {
                                        appService.window.SetURL("about:blank")
                                        appService.window.Hide()
                                }
                                appService.SetLightweightMode(true)
                        } else {
                                // 退出轻量模式：恢复窗口和 WebView2
                                appService.SetLightweightMode(false)
                                if appService.window != nil {
                                        appService.window.SetURL("/")
                                        appService.window.Show()
                                }
                        }
                })

        trayMenu.AddSeparator()

        refs.mTrayQuit = trayMenu.Add("退出")

        // 初始状态：未登录，隐藏锁定/解锁
        refs.mTrayLock.SetHidden(true)
        refs.mTrayUnlock.SetHidden(true)

        // 托盘左键点击：显示窗口（与右键菜单的"打开主界面"行为一致）
        tray.OnClick(func() {
                if refs.mTrayLight.Checked() {
                        refs.mTrayLight.SetChecked(false)
                        appService.SetLightweightMode(false)
                        if appService.window != nil {
                                appService.window.SetURL("/")
                        }
                }
                if appService.window != nil {
                        appService.window.Show()
                }
        })

        refs.mTrayShow.OnClick(func(ctx *application.Context) {
                // 如果处于轻量模式，先恢复窗口
                if refs.mTrayLight.Checked() {
                        refs.mTrayLight.SetChecked(false)
                        appService.SetLightweightMode(false)
                        if appService.window != nil {
                                appService.window.SetURL("/")
                        }
                }
                if appService.window != nil {
                        appService.window.Show()
                }
        })

        refs.mTrayLock.OnClick(func(ctx *application.Context) {
                state := appService.LockVault()
                app.Event.Emit("state-changed", state)
                refs.mTrayLock.SetHidden(true)
                refs.mTrayUnlock.SetHidden(false)
        })

        refs.mTrayUnlock.OnClick(func(ctx *application.Context) {
                // 解锁需要主密码，弹出窗口让用户输入
                if appService.window != nil {
                        appService.window.Show()
                }
                app.Event.Emit("request-unlock")
        })

        refs.mTrayQuit.OnClick(func(ctx *application.Context) {
                appService.QuitApp()
        })

        tray.SetMenu(trayMenu)

        // 监听托盘状态更新事件
        app.Event.On("tray-lock-state", func(e *application.CustomEvent) {
                locked, ok := e.Data.(bool)
                if !ok {
                        return
                }
                if locked {
                        refs.mTrayLock.SetHidden(true)
                        refs.mTrayUnlock.SetHidden(false)
                } else {
                        refs.mTrayLock.SetHidden(false)
                        refs.mTrayUnlock.SetHidden(true)
                }
        })

        app.Event.On("tray-logged-in", func(e *application.CustomEvent) {
                loggedIn, ok := e.Data.(bool)
                if !ok {
                        return
                }
                if !loggedIn {
                        refs.mTrayLock.SetHidden(true)
                        refs.mTrayUnlock.SetHidden(true)
                }
                // 登录时锁定/解锁状态由 tray-lock-state 事件处理
        })

        return refs
}
