package systray

import (
	"bw-lite/internal/logger"

	"fyne.io/systray"
)

// TrayManager 系统托盘管理器
type TrayManager struct {
	mLock     *systray.MenuItem
	mUnlock   *systray.MenuItem
	mRemember *systray.MenuItem
	mLogout   *systray.MenuItem
	mRefresh  *systray.MenuItem
	mQuit     *systray.MenuItem
	locked    bool
	remember  bool

	// Callbacks
	onLock     func()
	onUnlock   func()
	onShow     func()
	onLogout   func()
	onRefresh  func()
	onQuit     func()
	onRemember func(bool)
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
	onLogout func(),
	onRefresh func(),
	onQuit func(),
	onRemember func(bool),
) {
	t.onLock = onLock
	t.onUnlock = onUnlock
	t.onShow = onShow
	t.onLogout = onLogout
	t.onRefresh = onRefresh
	t.onQuit = onQuit
	t.onRemember = onRemember
}

// Init 初始化系统托盘，返回 start 和 end 函数
func (t *TrayManager) Init() (start func(), end func()) {
	return systray.RunWithExternalLoop(t.onReady, t.onExit)
}

func (t *TrayManager) onReady() {
	systray.SetIcon(iconBytes)
	systray.SetTitle("bw-lite")
	systray.SetTooltip("bw-lite SSH Agent")

	// 显示窗口
	mShow := systray.AddMenuItem("显示窗口", "显示主窗口")

	systray.AddSeparator()

	// 锁定 / 解锁（互斥显示）
	t.mLock = systray.AddMenuItem("锁定密码库", "锁定密码库")
	t.mUnlock = systray.AddMenuItem("解锁密码库", "解锁密码库")

	systray.AddSeparator()

	// 记住授权（checkbox）
	t.mRemember = systray.AddMenuItemCheckbox("记住授权", "允许过一次后自动签名", false)

	systray.AddSeparator()

	// 登出 & 刷新
	t.mLogout = systray.AddMenuItem("登出", "登出当前账号")
	t.mRefresh = systray.AddMenuItem("刷新", "刷新密钥列表")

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
			case <-t.mRemember.ClickedCh:
				newVal := !t.mRemember.Checked()
				if newVal {
					t.mRemember.Check()
				} else {
					t.mRemember.Uncheck()
				}
				if t.onRemember != nil {
					t.onRemember(newVal)
				}
			case <-t.mLogout.ClickedCh:
				if t.onLogout != nil {
					t.onLogout()
				}
			case <-t.mRefresh.ClickedCh:
				if t.onRefresh != nil {
					t.onRefresh()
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

// UpdateRememberState 更新记住授权状态
func (t *TrayManager) UpdateRememberState(remember bool) {
	t.remember = remember
	if remember {
		t.mRemember.Check()
	} else {
		t.mRemember.Uncheck()
	}
}

// SetLoggedIn 设置登录状态（未登录时禁用部分菜单）
func (t *TrayManager) SetLoggedIn(loggedIn bool) {
	if !loggedIn {
		t.mLock.Disable()
		t.mUnlock.Disable()
		t.mRemember.Disable()
		t.mLogout.Disable()
		t.mRefresh.Disable()
	} else {
		t.mRefresh.Enable()
		t.mLogout.Enable()
		t.mRemember.Enable()
		// lock/unlock enabled based on state
		t.UpdateLockState(t.locked)
	}
}
