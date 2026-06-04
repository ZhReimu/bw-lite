package main

import (
        _ "embed"
        "fmt"
        "runtime"

        "github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed icon.png
var trayIconBytes []byte

// buildAppMenu 构建应用菜单
func buildAppMenu(app *application.App, appService *App, window *application.WebviewWindow) {
        menu := app.NewMenu()

        fileMenu := menu.AddSubmenu("文件")

        fileMenu.Add("锁定密码库").
                SetAccelerator("CmdOrCtrl+l").
                OnClick(func(ctx *application.Context) {
                        state := appService.LockVault()
                        app.Event.Emit("state-changed", state)
                })

        fileMenu.AddSeparator()

        fileMenu.Add("记住授权").
                OnClick(func(ctx *application.Context) {
                        newVal := !appService.remember
                        appService.SetRemember(newVal)
                        app.Event.Emit("state-changed", appService.GetState())
                })

        fileMenu.Add("刷新密钥列表").
                SetAccelerator("CmdOrCtrl+r").
                OnClick(func(ctx *application.Context) {
                        state := appService.GetState()
                        app.Event.Emit("state-changed", state)
                })

        fileMenu.AddSeparator()

        fileMenu.Add("登出").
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
}

// buildSystemTray 构建系统托盘
func buildSystemTray(app *application.App, appService *App, window *application.WebviewWindow) {
        tray := app.SystemTray.New()
        tray.SetIcon(trayIconBytes)
        tray.SetTooltip("bw-lite SSH Agent")

        trayMenu := app.NewMenu()

        mShow := trayMenu.Add("显示窗口")
        trayMenu.AddSeparator()

        mLock := trayMenu.Add("锁定密码库")
        mUnlock := trayMenu.Add("解锁密码库")
        trayMenu.AddSeparator()

        mQuit := trayMenu.Add("退出")

        // 初始状态：显示解锁，隐藏锁定
        mLock.SetHidden(true)

        mShow.OnClick(func(ctx *application.Context) {
                window.Show()
        })

        mLock.OnClick(func(ctx *application.Context) {
                state := appService.LockVault()
                app.Event.Emit("state-changed", state)
                mLock.SetHidden(true)
                mUnlock.SetHidden(false)
        })

        mUnlock.OnClick(func(ctx *application.Context) {
                // 解锁需要主密码，弹出窗口让用户输入
                window.Show()
                app.Event.Emit("request-unlock")
        })

        mQuit.OnClick(func(ctx *application.Context) {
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
                        mLock.SetHidden(true)
                        mUnlock.SetHidden(false)
                } else {
                        mLock.SetHidden(false)
                        mUnlock.SetHidden(true)
                }
        })

        app.Event.On("tray-logged-in", func(e *application.CustomEvent) {
                loggedIn, ok := e.Data.(bool)
                if !ok {
                        return
                }
                if !loggedIn {
                        mLock.SetHidden(true)
                        mUnlock.SetHidden(true)
                }
                // 登录时锁定/解锁状态由 tray-lock-state 事件处理
        })
}
