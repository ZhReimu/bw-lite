//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const windowsAppUserModelID = "com.bw-lite.app"

var setCurrentProcessExplicitAppUserModelID = syscall.NewLazyDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")

func setPlatformAppIdentity() {
	appID, err := syscall.UTF16PtrFromString(windowsAppUserModelID)
	if err != nil {
		return
	}
	_, _, _ = setCurrentProcessExplicitAppUserModelID.Call(uintptr(unsafe.Pointer(appID)))
}
