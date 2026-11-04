//go:build !viva

package app

import (
	"bw-lite/internal/logger"
	"bw-lite/internal/sshagent"
	"context"
	"github.com/wailsapp/wails/v3/pkg/application"
	"sync"
	"time"
)

type desktop struct {
	app                     *application.App
	window                  *application.WebviewWindow
	menu                    *MenuRefs
	lightweightMode         bool
	forceClose              bool
	lightweightCloseMu      sync.Mutex
	lightweightCloseWindows map[*application.WebviewWindow]struct{}
}

func (a *App) SetApp(app *application.App) {
	a.app = app
}

func (a *App) SetWindow(window *application.WebviewWindow) {
	a.window = window
}

func (a *App) SetMenu(refs *MenuRefs) {
	a.menu = refs
}

func (a *App) SetLightweightMode(enabled bool) {
	a.lightweightMode = enabled
	if a.menu != nil {
		a.menu.setLightweight(enabled)
	}
}

func (a *App) EnterLightweightMode() {
	a.SetLightweightMode(true)
	if a.window == nil {
		return
	}

	window := a.window
	a.lightweightCloseMu.Lock()
	if a.lightweightCloseWindows == nil {
		a.lightweightCloseWindows = make(map[*application.WebviewWindow]struct{})
	}
	a.lightweightCloseWindows[window] = struct{}{}
	a.lightweightCloseMu.Unlock()

	window.Close()
	if a.window == window {
		a.window = nil
	}
}

func (a *App) consumeLightweightCloseWindow(window *application.WebviewWindow) bool {
	a.lightweightCloseMu.Lock()
	defer a.lightweightCloseMu.Unlock()

	if _, ok := a.lightweightCloseWindows[window]; !ok {
		return false
	}
	delete(a.lightweightCloseWindows, window)
	return true
}

func (a *App) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	logger.Info("bw-lite 服务启动")
	return nil
}

func (a *App) QuitApp() {
	if a.socketPath != "" {
		sshagent.CleanupSocket(a.socketPath)
	}

	// 设置 forceClose 标志，使 WindowClosing hook 不再拦截关闭
	a.forceClose = true

	if a.app != nil {
		a.app.Quit()
	}
}

func (a *App) ShowWindow() {
	window := a.EnsureWindow()
	if window != nil {
		window.Show()
	}
}

func (a *App) ActivateWindow() {
	a.SetLightweightMode(false)
	window := a.EnsureWindow()
	if window == nil {
		return
	}
	window.Show()
	window.UnMinimise()
	window.Focus()
}

func (a *App) EnsureWindow() *application.WebviewWindow {
	if a.window != nil {
		return a.window
	}
	if a.app == nil {
		return nil
	}
	return createWindow(a.app, a)
}

func (a *App) HideWindow() {
	if a.window != nil {
		a.window.Hide()
	}
}

func (a *App) emitTrayUpdate(event string, data ...interface{}) {
	// 托盘状态更新通过自定义事件通知
	if a.app != nil {
		a.app.Event.Emit("tray-"+event, data...)
	}
}

func (a *App) emitMenuUpdate(loggedIn bool) {
	if a.menu != nil {
		a.menu.setLoggedIn(loggedIn)
		if a.window != nil {
			if loggedIn {
				a.window.SetMenu(a.menu.appMenu)
				a.window.ShowMenuBar()
			} else {
				a.window.HideMenuBar()
			}
		}
	}
}

func (a *App) emitEvent(event string, data ...any) {
	if a.app != nil {
		a.app.Event.Emit(event, data...)
	}
}

func (a *App) setRememberMenu(remember bool) {
	if a.menu != nil {
		a.menu.setRemember(remember)
	}
}

func (a *App) prepareSignWindow() {
	recreated := a.window == nil
	a.SetLightweightMode(false)
	a.ShowWindow()
	if recreated {
		time.Sleep(300 * time.Millisecond)
	}
}
