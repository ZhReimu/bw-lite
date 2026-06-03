package systray

import (
	"fyne.io/systray"
)

// Callbacks holds the callbacks for tray menu items
type Callbacks struct {
	OnShowWindow func()
	OnLockVault  func()
	OnUnlockVault func()
	OnQuit       func()
}

// Run starts the system tray icon and menu.
// This function blocks and should be called in a goroutine.
func Run(cb *Callbacks) {
	systray.Run(func() {
		systray.SetIcon(iconData)
		systray.SetTitle("")
		systray.SetTooltip("bw-lite - Bitwarden SSH Agent")

		mShow := systray.AddMenuItem("显示窗口", "显示 bw-lite 主窗口")
		systray.AddSeparator()
		mLock := systray.AddMenuItem("锁定密码库", "清空私钥")
		mUnlock := systray.AddMenuItem("解锁密码库", "重新加载私钥")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("退出", "退出 bw-lite")

		go func() {
			for {
				select {
				case <-mShow.ClickedCh:
					if cb.OnShowWindow != nil {
						cb.OnShowWindow()
					}
				case <-mLock.ClickedCh:
					if cb.OnLockVault != nil {
						cb.OnLockVault()
					}
				case <-mUnlock.ClickedCh:
					if cb.OnUnlockVault != nil {
						cb.OnUnlockVault()
					}
				case <-mQuit.ClickedCh:
					if cb.OnQuit != nil {
						cb.OnQuit()
					}
				}
			}
		}()
	}, func() {
		// onExit
	})
}

// Quit exits the system tray loop
func Quit() {
	systray.Quit()
}
