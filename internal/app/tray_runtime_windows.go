//go:build windows

package app

import (
	"runtime"

	"github.com/energye/systray"
)

// systemTrayLoop 在同一条锁定的 Win32 消息线程上创建并驱动托盘窗口。
func systemTrayLoop(onReady, onExit func()) (start, stop func()) {
	start = func() {
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			systray.Run(onReady, onExit)
		}()
	}
	return start, systray.Quit
}
