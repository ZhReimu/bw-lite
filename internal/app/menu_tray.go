// Package app 的 menu_tray.go 实现 Gio 原生 UI 下的菜单与托盘。
//
// 在 Wails v3 中，菜单通过系统原生菜单栏（macOS）或窗口菜单栏（Windows/Linux）
// 实现，系统托盘通过 SystemTray API 实现。在 Gio 原生 UI 下：
//   - 菜单改为窗口内的水平按钮栏（在 ui.go 的 renderMenuBar 中渲染）
//   - 系统托盘简化为 no-op（保留 BuildSystemTrayInto 函数签名以维持 API 稳定）
//
// MenuRefs 持有菜单控件的引用，用于跨方法共享状态（如勾选、可见性）。
package app

import (
	"gioui.org/widget"
)

// MenuRefs 持有菜单控件引用与状态。
// 在 Gio 原生 UI 下，菜单项表现为 widget.Clickable / widget.Bool，
// 由 ui.go 的 renderMenuBar 渲染为水平按钮栏。
type MenuRefs struct {
	// 文件菜单项
	rememberChk widget.Bool      // 记住授权（复选框）
	quitBtn     widget.Clickable // 退出

	// 状态标记（由 setLoggedIn / setRemember / setLightweight 更新）
	loggedIn    bool
	remember    bool
	lightweight bool

	// 托盘相关（Gio 下未实现，保留字段）
	appMenu any
}

// newMenuRefs 创建并初始化 MenuRefs。
func newMenuRefs() *MenuRefs {
	return &MenuRefs{}
}

// setLoggedIn 根据登录状态更新菜单项可见性。
// 在 Gio 下菜单按钮的可见性由渲染逻辑根据 a.vault / a.locked 判断，
// 此方法仅更新内部状态标记。
func (r *MenuRefs) setLoggedIn(loggedIn bool) {
	r.loggedIn = loggedIn
}

// setRemember 更新"记住授权"复选框的勾选状态。
func (r *MenuRefs) setRemember(remember bool) {
	r.remember = remember
	r.rememberChk.Value = remember
}

// setLightweight 更新"轻量模式"勾选状态。
// 在 Gio 下轻量模式仅影响窗口最小化，此方法仅更新标记。
func (r *MenuRefs) setLightweight(lightweight bool) {
	r.lightweight = lightweight
}

// BuildAppMenu 在 Wails v3 中用于构建应用菜单。
// 在 Gio 原生 UI 下菜单栏由 UIState 内部渲染，此函数仅初始化 MenuRefs。
//
// 参数保留是为了兼容旧调用方；返回值为新建的 MenuRefs。
func BuildAppMenu(appService *App) *MenuRefs {
	refs := newMenuRefs()
	refs.setLoggedIn(false)
	return refs
}

// BuildSystemTrayInto 在 Wails v3 中用于构建系统托盘。
// 在 Gio 原生 UI 下未实现系统托盘（避免引入 GTK/Cairo 等重依赖），
// 此函数为 no-op，仅保留签名以维持 API 稳定。
func BuildSystemTrayInto(appService *App, refs *MenuRefs) {
	// Gio 原生 UI 下未实现系统托盘
	// 系统托盘相关功能（如最小化到托盘、托盘菜单）暂不提供
	// 如需恢复，可引入 fyne.io/systray 或 getlantern/systray
}

// RegisterMainWindowClosingHook 在 Wails v3 中注册窗口关闭拦截钩子。
// 在 Gio 下窗口关闭由 DestroyEvent 处理，此函数为 no-op。
func RegisterMainWindowClosingHook(appService *App) {
	// Gio 下窗口关闭直接走 DestroyEvent，无需拦截
}
