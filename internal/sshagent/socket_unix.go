//go:build !windows

package sshagent

import (
	"net"
	"os"
	"runtime"
)

// listenUnix 监听 Unix Domain Socket
func listenUnix(path string) (net.Listener, error) {
	return net.Listen("unix", path)
}

// CleanupSocket 清理 Socket 文件（Unix 专用）
func CleanupSocket(path string) {
	os.Remove(path)
}

// setSocketPermissions 设置 Socket 权限（Unix 专用）
func setSocketPermissions(path string) {
	os.Chmod(path, 0600)
}

// DefaultSocketPath 返回默认的 Socket 路径
func DefaultSocketPath() string {
	switch runtime.GOOS {
	case "darwin":
		return homeDir() + "/.bw-lite-ssh-agent.sock"
	default:
		return homeDir() + "/.bw-lite-ssh-agent.sock"
	}
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "/tmp"
	}
	return home
}
