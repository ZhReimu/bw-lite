// Package app 的 menu_tray.go 实现 Gio 窗口菜单状态与系统托盘。
package app

import (
	"sync"

	"gioui.org/widget"
	"github.com/energye/systray"
)

type openMenu uint8

const (
	menuClosed openMenu = iota
	menuFile
	menuHelp
)

// MenuRefs 持有窗口菜单控件、状态和托盘菜单项引用。
type MenuRefs struct {
	fileBtn     widget.Clickable
	helpBtn     widget.Clickable
	dismissBtn  widget.Clickable
	lockBtn     widget.Clickable
	refreshBtn  widget.Clickable
	logoutBtn   widget.Clickable
	aboutBtn    widget.Clickable
	quitBtn     widget.Clickable
	rememberChk widget.Bool
	open        openMenu

	mu         sync.RWMutex
	loggedIn   bool
	remember   bool
	trayLock   *systray.MenuItem
	trayUnlock *systray.MenuItem
}

func newMenuRefs() *MenuRefs { return &MenuRefs{} }

func (r *MenuRefs) setLoggedIn(loggedIn bool) {
	r.mu.Lock()
	r.loggedIn = loggedIn
	trayLock, trayUnlock := r.trayLock, r.trayUnlock
	r.mu.Unlock()
	if !loggedIn {
		if trayLock != nil {
			trayLock.Hide()
		}
		if trayUnlock != nil {
			trayUnlock.Hide()
		}
	}
}

func (r *MenuRefs) setRemember(remember bool) {
	r.mu.Lock()
	r.remember = remember
	r.mu.Unlock()
	r.rememberChk.Value = remember
}

func (r *MenuRefs) state() (loggedIn, remember bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.loggedIn, r.remember
}

func (r *MenuRefs) setLocked(locked bool) {
	r.mu.RLock()
	loggedIn, trayLock, trayUnlock := r.loggedIn, r.trayLock, r.trayUnlock
	r.mu.RUnlock()
	if trayLock == nil || trayUnlock == nil {
		return
	}
	if !loggedIn {
		trayLock.Hide()
		trayUnlock.Hide()
		return
	}
	if locked {
		trayLock.Hide()
		trayUnlock.Show()
	} else {
		trayLock.Show()
		trayUnlock.Hide()
	}
}

// BuildAppMenu 初始化窗口菜单状态。
func BuildAppMenu(appService *App) *MenuRefs {
	refs := newMenuRefs()
	refs.setLoggedIn(false)
	appService.menu = refs
	return refs
}

// BuildSystemTrayInto 创建系统托盘，并返回由 main 在 Gio 主循环前调用的启动函数。
func BuildSystemTrayInto(appService *App, refs *MenuRefs) func() {
	start, stop := systemTrayLoop(func() {
		systray.SetIcon(trayIconBytes)
		systray.SetTooltip("bw-lite SSH Agent")

		showItem := systray.AddMenuItem("打开主界面", "显示 bw-lite 主窗口")
		systray.AddSeparator()
		lockItem := systray.AddMenuItem("锁定密码库", "清除内存中的密码库密钥")
		unlockItem := systray.AddMenuItem("解锁密码库", "打开主界面并解锁密码库")
		systray.AddSeparator()
		quitItem := systray.AddMenuItem("退出", "退出 bw-lite")

		refs.mu.Lock()
		refs.trayLock = lockItem
		refs.trayUnlock = unlockItem
		loggedIn := refs.loggedIn
		refs.mu.Unlock()
		if !loggedIn {
			lockItem.Hide()
			unlockItem.Hide()
		} else {
			refs.setLocked(appService.locked)
		}

		showWindow := func() { appService.ShowWindow() }
		systray.SetOnClick(func(systray.IMenu) { showWindow() })
		showItem.Click(showWindow)
		lockItem.Click(func() {
			appService.LockVault()
		})
		unlockItem.Click(func() {
			appService.ShowWindow()
		})
		quitItem.Click(appService.QuitApp)
	}, func() {
		appService.exitProcess(0)
	})
	appService.trayStop = stop
	return start
}
