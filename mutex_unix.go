//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// singleInstanceLock 保存单实例锁的文件句柄
var singleInstanceLock *os.File

// acquireSingleInstanceLock 获取单实例锁，确保同一时刻只有一个 bw-lite 进程运行
// Unix 系统使用 flock 实现
func acquireSingleInstanceLock() bool {
	lockDir := getLockDir()
	if err := os.MkdirAll(lockDir, 0700); err != nil {
		// 无法创建锁目录，允许启动
		return true
	}

	lockPath := filepath.Join(lockDir, "bw-lite.lock")

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		// 无法打开锁文件，允许启动
		return true
	}

	// 尝试获取排他锁（非阻塞）
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		f.Close()
		return false
	}

	// 锁定成功，写入当前进程 PID
	f.Truncate(0)
	f.Seek(0, 0)
	f.WriteString(fmt.Sprintf("%d\n", os.Getpid()))
	f.Sync()

	singleInstanceLock = f
	return true
}

// releaseSingleInstanceLock 释放单实例锁
func releaseSingleInstanceLock() {
	if singleInstanceLock != nil {
		syscall.Flock(int(singleInstanceLock.Fd()), syscall.LOCK_UN)
		singleInstanceLock.Close()

		// 清理锁文件
		lockDir := getLockDir()
		lockPath := filepath.Join(lockDir, "bw-lite.lock")
		os.Remove(lockPath)

		singleInstanceLock = nil
	}
}

// getLockDir 获取锁文件目录
func getLockDir() string {
	// 优先使用 XDG_RUNTIME_DIR（用户级别的运行时目录）
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "bw-lite")
	}

	// 回退到用户主目录
	home, err := os.UserHomeDir()
	if err != nil {
		return "/tmp/bw-lite"
	}
	return filepath.Join(home, ".bw-lite")
}
