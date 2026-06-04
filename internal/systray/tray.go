package systray

import (
	"bw-lite/internal/logger"

	"fyne.io/systray"
)

// TrayManager 系统托盘管理器
// 托盘菜单仅保留：显示窗口、锁定/解锁、退出
// 登出、刷新、记住授权等功能放在应用文件菜单中
type TrayManager struct {
	mLock   *systray.MenuItem
	mUnlock *systray.MenuItem
	mQuit   *systray.MenuItem
	locked  bool

	// Callbacks
	onLock   func()
	onUnlock func()
	onShow   func()
	onQuit   func()
}

// NewTrayManager 创建托盘管理器
func NewTrayManager() *TrayManager {
	return &TrayManager{}
}

// SetCallbacks 设置回调函数
func (t *TrayManager) SetCallbacks(
	onLock func(),
	onUnlock func(),
	onShow func(),
	onQuit func(),
) {
	t.onLock = onLock
	t.onUnlock = onUnlock
	t.onShow = onShow
	t.onQuit = onQuit
}

// Init 初始化系统托盘，返回 start 和 end 函数
func (t *TrayManager) Init() (start func(), end func()) {
	return systray.RunWithExternalLoop(t.onReady, t.onExit)
}

func (t *TrayManager) onReady() {
	systray.SetIcon(iconBytes)
	systray.SetTooltip("bw-lite SSH Agent")

	// 显示窗口
	mShow := systray.AddMenuItem("显示窗口", "显示主窗口")

	systray.AddSeparator()

	// 锁定 / 解锁（互斥显示）
	t.mLock = systray.AddMenuItem("锁定密码库", "锁定密码库")
	t.mUnlock = systray.AddMenuItem("解锁密码库", "解锁密码库")

	systray.AddSeparator()

	// 退出
	t.mQuit = systray.AddMenuItem("退出", "退出应用")

	// 初始状态：已锁定
	t.locked = true
	t.mLock.Hide()
	t.mUnlock.Show()

	// 事件监听
	go func() {
		for {
			select {
			case <-mShow.ClickedCh:
				if t.onShow != nil {
					t.onShow()
				}
			case <-t.mLock.ClickedCh:
				if t.onLock != nil {
					t.onLock()
				}
			case <-t.mUnlock.ClickedCh:
				if t.onUnlock != nil {
					t.onUnlock()
				}
			case <-t.mQuit.ClickedCh:
				if t.onQuit != nil {
					t.onQuit()
				}
			}
		}
	}()

	logger.Info("系统托盘已初始化")
}

func (t *TrayManager) onExit() {
	logger.Info("系统托盘已退出")
}

// UpdateLockState 更新锁定状态（控制锁定/解锁菜单项的显示）
func (t *TrayManager) UpdateLockState(locked bool) {
	t.locked = locked
	if locked {
		t.mLock.Hide()
		t.mUnlock.Show()
	} else {
		t.mLock.Show()
		t.mUnlock.Hide()
	}
	logger.Debug("托盘锁定状态更新: locked=%v", locked)
}

// SetLoggedIn 设置登录状态（未登录时禁用锁定/解锁菜单）
func (t *TrayManager) SetLoggedIn(loggedIn bool) {
	if !loggedIn {
		t.mLock.Disable()
		t.mUnlock.Disable()
	} else {
		t.UpdateLockState(t.locked)
	}
}
