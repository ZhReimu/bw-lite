//go:build windows

package main

import (
        "fmt"
        "os"
        "path/filepath"
        "syscall"
        "unsafe"
)

var (
        kernel32          = syscall.NewLazyDLL("kernel32.dll")
        procCreateFileW   = kernel32.NewProc("CreateFileW")
        procLockFileEx    = kernel32.NewProc("LockFileEx")
        procUnlockFileEx  = kernel32.NewProc("UnlockFileEx")
        procCloseHandle   = kernel32.NewProc("CloseHandle")
)

const (
        LOCKFILE_EXCLUSIVE_LOCK = 0x00000002
        LOCKFILE_FAIL_IMMEDIATELY = 0x00000001
        INVALID_HANDLE_VALUE   = ^uintptr(0)
        GENERIC_READ           = 0x80000000
        GENERIC_WRITE          = 0x40000000
        FILE_SHARE_READ        = 0x00000001
        FILE_SHARE_WRITE       = 0x00000002
        OPEN_ALWAYS            = 4
        FILE_ATTRIBUTE_NORMAL  = 0x00000080
)

// singleInstanceLock 保存单实例锁的文件句柄
var singleInstanceLock syscall.Handle

// acquireSingleInstanceLock 获取单实例锁，确保同一时刻只有一个 bw-lite 进程运行
// Windows 系统使用 LockFileEx 实现
func acquireSingleInstanceLock() bool {
        lockDir := getLockDir()
        if err := os.MkdirAll(lockDir, 0700); err != nil {
                // 无法创建锁目录，允许启动
                return true
        }

        lockPath := filepath.Join(lockDir, "bw-lite.lock")

        lockPathPtr, _ := syscall.UTF16PtrFromString(lockPath)

        // 创建或打开锁文件
        handle, _, _ := procCreateFileW.Call(
                uintptr(unsafe.Pointer(lockPathPtr)),
                GENERIC_READ|GENERIC_WRITE,
                FILE_SHARE_READ|FILE_SHARE_WRITE,
                0,
                OPEN_ALWAYS,
                FILE_ATTRIBUTE_NORMAL,
                0,
        )
        if handle == INVALID_HANDLE_VALUE {
                // 无法打开锁文件，允许启动
                return true
        }

        // 尝试获取排他锁（非阻塞）
        var overlapped syscall.Overlapped
        ret, _, _ := procLockFileEx.Call(
                handle,
                LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY,
                0,
                0, 0,
                uintptr(unsafe.Pointer(&overlapped)),
        )
        if ret == 0 {
                // 锁定失败，已有其他实例运行
                procCloseHandle.Call(handle)
                return false
        }

        // 锁定成功，写入当前进程 PID
        h := os.File{}
        _ = h // 仅用于获取 PID
        pidStr := fmt.Sprintf("%d\n", os.Getpid())
        var written uint32
        syscall.WriteFile(syscall.Handle(handle), []byte(pidStr), &written, nil)

        singleInstanceLock = syscall.Handle(handle)
        return true
}

// releaseSingleInstanceLock 释放单实例锁
func releaseSingleInstanceLock() {
        if singleInstanceLock != 0 {
                var overlapped syscall.Overlapped
                // 解锁文件
                procUnlockFileEx.Call(
                        uintptr(singleInstanceLock),
                        0,
                        0, 0,
                        0,
                        uintptr(unsafe.Pointer(&overlapped)),
                )
                procCloseHandle.Call(uintptr(singleInstanceLock))

                // 清理锁文件
                lockDir := getLockDir()
                lockPath := filepath.Join(lockDir, "bw-lite.lock")
                os.Remove(lockPath)

                singleInstanceLock = 0
        }
}

// getLockDir 获取锁文件目录
func getLockDir() string {
        // Windows 使用 LOCALAPPDATA 目录
        if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
                return filepath.Join(dir, "bw-lite")
        }

        // 回退到用户主目录
        home, err := os.UserHomeDir()
        if err != nil {
                temp := os.Getenv("TEMP")
                if temp == "" {
                        temp = os.Getenv("TMP")
                }
                return filepath.Join(temp, "bw-lite")
        }
        return filepath.Join(home, ".bw-lite")
}
