//go:build !windows

package app

import "github.com/energye/systray"

func systemTrayLoop(onReady, onExit func()) (start, stop func()) {
	return systray.RunWithExternalLoop(onReady, onExit)
}
