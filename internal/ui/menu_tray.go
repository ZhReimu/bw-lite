package ui

import (
	"fmt"

	appcore "bw-lite/internal/app"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
)

// MenuTray 统一生成窗口主菜单和系统托盘菜单。
type MenuTray struct {
	controller *Controller
	deskApp    desktop.App
}

func NewMenuTray(controller *Controller, deskApp desktop.App) *MenuTray {
	menuTray := &MenuTray{controller: controller, deskApp: deskApp}
	deskApp.SetSystemTrayIcon(fyne.NewStaticResource("tray-icon.png", appcore.GetTrayIconBytes()))
	return menuTray
}

// BuildMainMenu 根据当前状态生成窗口菜单。
func (m *MenuTray) BuildMainMenu(state *appcore.State) *fyne.MainMenu {
	loggedIn := state != nil && state.LoggedIn
	locked := !loggedIn || state.Locked

	refreshItem := fyne.NewMenuItem("刷新密钥", m.controller.refreshKeys)
	refreshItem.Disabled = locked
	lockItem := fyne.NewMenuItem("锁定密码库", m.controller.lockVault)
	lockItem.Disabled = locked
	rememberItem := fyne.NewMenuItem("记住授权", func() {
		m.controller.setRemember(state == nil || !state.Remember)
	})
	rememberItem.Disabled = !loggedIn || state.Locked
	rememberItem.Checked = loggedIn && state.Remember
	logoutItem := fyne.NewMenuItem("注销", m.controller.logout)
	logoutItem.Disabled = !loggedIn
	quitItem := fyne.NewMenuItem("退出", m.controller.quit)
	quitItem.IsQuit = true

	fileMenu := fyne.NewMenu("文件",
		refreshItem,
		lockItem,
		rememberItem,
		fyne.NewMenuItemSeparator(),
		logoutItem,
		quitItem,
	)
	helpMenu := fyne.NewMenu("帮助", fyne.NewMenuItem("关于", func() {
		version := "dev"
		if state != nil && state.Version != "" {
			version = state.Version
		}
		dialog.ShowInformation("关于 bw-lite", fmt.Sprintf("bw-lite %s\n轻量级 Bitwarden SSH Agent\n基于 Fyne v2", version), m.controller.window)
	}))
	return fyne.NewMainMenu(fileMenu, helpMenu)
}

// Update 刷新系统托盘菜单。
func (m *MenuTray) Update(state *appcore.State) {
	items := []*fyne.MenuItem{
		fyne.NewMenuItem("显示主窗口", m.controller.showMainWindow),
		fyne.NewMenuItemSeparator(),
	}
	if state != nil && state.LoggedIn {
		if state.Locked {
			items = append(items, fyne.NewMenuItem("解锁密码库", m.controller.showMainWindow))
		} else {
			items = append(items, fyne.NewMenuItem("锁定密码库", m.controller.lockVault))
		}
		items = append(items, fyne.NewMenuItemSeparator())
	}
	quitItem := fyne.NewMenuItem("退出", m.controller.quit)
	quitItem.IsQuit = true
	items = append(items, quitItem)
	m.deskApp.SetSystemTrayMenu(fyne.NewMenu("", items...))
}
