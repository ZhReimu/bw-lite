package systray

import (
	"fyne.io/systray"
)

// Callbacks holds the callbacks for tray menu items
type Callbacks struct {
	OnShowWindow  func()
	OnLockVault   func()
	OnUnlockVault func()
	OnQuit        func()
	IsLocked      func() bool
}

var callbacks *Callbacks

var (
	mShow   *systray.MenuItem
	mLock   *systray.MenuItem
	mUnlock *systray.MenuItem
	mQuit   *systray.MenuItem
)

// Init sets up the system tray using RunWithExternalLoop.
// Call Start() after the application is ready, and End() on shutdown.
func Init(cb *Callbacks) (start func(), end func()) {
	callbacks = cb
	return systray.RunWithExternalLoop(onReady, onExit)
}

func onReady() {
	systray.SetIcon(iconData)
	systray.SetTooltip("bw-lite - Bitwarden SSH Agent")

	mShow = systray.AddMenuItem("显示窗口", "显示 bw-lite 主窗口")
	systray.AddSeparator()
	mLock = systray.AddMenuItem("锁定密码库", "清空私钥")
	mUnlock = systray.AddMenuItem("解锁密码库", "重新加载私钥")
	systray.AddSeparator()
	mQuit = systray.AddMenuItem("退出", "退出 bw-lite")

	// 初始化菜单状态
	UpdateMenuState()

	go func() {
		for {
			select {
			case <-mShow.ClickedCh:
				if callbacks.OnShowWindow != nil {
					callbacks.OnShowWindow()
				}
			case <-mLock.ClickedCh:
				if callbacks.OnLockVault != nil {
					callbacks.OnLockVault()
				}
			case <-mUnlock.ClickedCh:
				if callbacks.OnUnlockVault != nil {
					callbacks.OnUnlockVault()
				}
			case <-mQuit.ClickedCh:
				if callbacks.OnQuit != nil {
					callbacks.OnQuit()
				}
			}
		}
	}()
}

func onExit() {
	// cleanup
}

// UpdateMenuState updates tray menu items visibility based on lock state
func UpdateMenuState() {
	if callbacks == nil || callbacks.IsLocked == nil {
		return
	}
	locked := callbacks.IsLocked()
	if locked {
		mLock.Hide()
		mUnlock.Show()
	} else {
		mLock.Show()
		mUnlock.Hide()
	}
}

// Quit exits the system tray loop
func Quit() {
	systray.Quit()
}
