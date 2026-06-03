//go:build windows

package sshagent

import (
	"net"

	"github.com/Microsoft/go-winio"
)

// listenUnix 在 Windows 上监听 Named Pipe
func listenUnix(path string) (net.Listener, error) {
	cfg := &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;CO)(A;;GA;;;AU)", // Creator owner + Authenticated users
	}
	return winio.ListenPipe(path, cfg)
}

// CleanupSocket 清理 Socket（Windows Named Pipe 无需清理）
func CleanupSocket(path string) {
	// Named Pipe 不需要删除文件
}

// setSocketPermissions 设置 Socket 权限（Windows 通过 SecurityDescriptor 控制）
func setSocketPermissions(path string) {
	// 权限已在 listenUnix 中通过 SecurityDescriptor 设置
}

// DefaultSocketPath 返回默认的 Named Pipe 路径
func DefaultSocketPath() string {
	// OpenSSH for Windows 默认查找此 Named Pipe
	return `\\.\pipe\openssh-ssh-agent`
}
