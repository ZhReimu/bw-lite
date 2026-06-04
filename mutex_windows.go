//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procReleaseMutex = kernel32.NewProc("ReleaseMutex")
	procCloseHandle  = kernel32.NewProc("CloseHandle")
)

const (
	ERROR_ALREADY_EXISTS = 183
)

// singleInstanceLock 保存单实例命名 Mutex 句柄
var singleInstanceLock syscall.Handle

// acquireSingleInstanceLock 获取单实例锁，确保同一时刻只有一个 bw-lite 进程运行
// Windows 系统使用命名 Mutex 实现
func acquireSingleInstanceLock() bool {
	name, err := syscall.UTF16PtrFromString(`Local\bw-lite-single-instance`)
	if err != nil {
		return true
	}

	handle, _, callErr := procCreateMutexW.Call(
		0,
		1,
		uintptr(unsafe.Pointer(name)),
	)
	if handle == 0 {
		return true
	}

	if errno, ok := callErr.(syscall.Errno); ok && errno == ERROR_ALREADY_EXISTS {
		procCloseHandle.Call(handle)
		return false
	}

	singleInstanceLock = syscall.Handle(handle)
	return true
}

// releaseSingleInstanceLock 释放单实例锁
func releaseSingleInstanceLock() {
	if singleInstanceLock != 0 {
		procReleaseMutex.Call(uintptr(singleInstanceLock))
		procCloseHandle.Call(uintptr(singleInstanceLock))
		singleInstanceLock = 0
	}
}
