package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Session 登录配置数据
// 参考 Bitwarden 官方客户端行为：只保存邮箱/服务器/2FA令牌便于自动填充，
// 不保存 access_token 和解密密钥，每次启动需要重新输入主密码
type Session struct {
	ServerURL              string `json:"server_url"`
	Email                  string `json:"email"`
	TwoFactorRememberToken string `json:"two_factor_remember_token,omitempty"`
}

// Manager 会话管理器
type Manager struct {
	mu       sync.RWMutex
	filePath string
}

// NewManager 创建会话管理器
// 会话文件保存在 ~/.bw-lite-session.json
func NewManager() *Manager {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "/tmp"
	}
	return &Manager{
		filePath: filepath.Join(home, ".bw-lite-session.json"),
	}
}

// Save 保存会话配置到文件
func (m *Manager) Save(s *Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化会话失败: %w", err)
	}

	// 写入临时文件后重命名，确保原子性
	tmpFile := m.filePath + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0600); err != nil {
		// 写入失败时尝试清理可能部分写入的临时文件
		os.Remove(tmpFile)
		return fmt.Errorf("写入会话文件失败: %w", err)
	}

	if err := os.Rename(tmpFile, m.filePath); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("重命名会话文件失败: %w", err)
	}

	return nil
}

// Load 从文件加载会话配置
func (m *Manager) Load() (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, err := os.ReadFile(m.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取会话文件失败: %w", err)
	}

	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("解析会话文件失败: %w", err)
	}

	return &s, nil
}

// Clear 清除会话文件
func (m *Manager) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	err := os.Remove(m.filePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("清除会话文件失败: %w", err)
	}
	return nil
}

// Exists 检查会话文件是否存在
func (m *Manager) Exists() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	_, err := os.Stat(m.filePath)
	return err == nil
}

// HasProfile 检查是否有保存的登录配置
func (s *Session) HasProfile() bool {
	if s == nil {
		return false
	}
	return s.Email != "" && s.ServerURL != ""
}
