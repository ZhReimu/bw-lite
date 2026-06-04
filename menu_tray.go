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
        // 子菜单的 MenuItem（用于控制整个子菜单的可见性）
        mFileMenu   *application.MenuItem // “文件”子菜单
        mHelpMenu   *application.MenuItem // “帮助”子菜单

        // 文件菜单项
        mLockVault   *application.MenuItem
        mRemember    *application.MenuItem // checkbox 类型
        mRefreshKeys *application.MenuItem
        mLogout      *application.MenuItem
        mQuit        *application.MenuItem // 退出（始终可见）

        // 关于菜单项
        mAbout *application.MenuItem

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

        // “文件”子菜单
        fileMenu := menu.AddSubmenu("文件")

        refs.mLockVault = fileMenu.Add("锁定密码库").
                SetAccelerator("CmdOrCtrl+l").
                OnClick(func(ctx *application.Context) {
                        state := appService.LockVault()
                        app.Event.Emit("state-changed", state)
                })

        refs.mRemember = fileMenu.AddCheckbox("记住授权", false).
                OnClick(func(ctx *application.Context) {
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

        refs.mLogout = fileMenu.Add("登出").
                OnClick(func(ctx *application.Context) {
                        state := appService.Logout()
                        app.Event.Emit("state-changed", state)
                })

        // 退出始终可见
        refs.mQuit = fileMenu.Add("退出").
                SetAccelerator("CmdOrCtrl+q").
                OnClick(func(ctx *application.Context) {
                        appService.QuitApp()
                })

        if runtime.GOOS == "darwin" {
                menu.AddRole(application.EditMenu)
        }

        // “帮助”子菜单
        helpMenu := menu.AddSubmenu("帮助")
        refs.mAbout = helpMenu.Add("关于").
                OnClick(func(ctx *application.Context) {
                        app.Dialog.Info().
                                SetTitle("关于 bw-lite").
                                SetMessage(fmt.Sprintf("bw-lite %s\n轻量级 Bitwarden SSH Agent", appService.version)).
                                Show()
                })

        // 保存子菜单的 MenuItem 引用（用于控制整个子菜单的可见性）
        // menu 的 items 列表中，0=“文件”，1=“帮助”（darwin 可能有 EditMenu 在中间）
        refs.mFileMenu = menu.ItemAt(0)
        refs.mHelpMenu = menu.ItemAt(1)

        app.Menu.Set(menu)

        // Windows/Linux 需要显式将菜单设置到窗口上
        // macOS 的菜单是全局的，SetMenu 是 no-op
        window.SetMenu(menu)

        // 初始状态：未登录，只显示退出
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

        // 未登录时隐藏“帮助”子菜单，只显示“文件”下的退出
        if r.mHelpMenu != nil {
                r.mHelpMenu.SetHidden(hidden)
        }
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
                BackgroundColour: application.NewRGB(255, 255, 255),
                URL:              "/",
                Hidden:           false,
        })
        appService.SetWindow(newWindow)

        // 窗口关闭时隐藏而非退出（除非 forceClose 标志为 true）
        newWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
                if appService.forceClose {
                        return // 允许真正关闭
                }
                e.Cancel()
                newWindow.Hide()
        })

        return newWindow
}

// buildSystemTrayInto 构建系统托盘，将托盘菜单项合并到已有的 menuRefs
func buildSystemTrayInto(app *application.App, appService *App, window *application.WebviewWindow, refs *menuRefs) {
        tray := app.SystemTray.New()
        tray.SetIcon(trayIconBytes)
        tray.SetTooltip("bw-lite SSH Agent")

        trayMenu := app.NewMenu()

        refs.mTrayShow = trayMenu.Add("打开主界面")

        refs.mTrayLock = trayMenu.Add("锁定密码库")
        refs.mTrayUnlock = trayMenu.Add("解锁密码库")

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
}
