package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"bw-lite/internal/localdata"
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
	mu             sync.RWMutex
	filePath       string
	legacyFilePath string
}

// NewManager 创建会话管理器
// 会话文件保存在可执行文件同级的 data/session.json。
func NewManager() *Manager {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	legacyPath := ""
	if home != "" {
		legacyPath = filepath.Join(home, ".bw-lite-session.json")
	}
	return NewManagerAt(localdata.DefaultDir(), legacyPath)
}

// NewManagerAt 创建使用指定数据目录的会话管理器，主要用于测试。
func NewManagerAt(dataDir, legacyFilePath string) *Manager {
	return &Manager{
		filePath:       filepath.Join(dataDir, "session.json"),
		legacyFilePath: legacyFilePath,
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

	if err := localdata.AtomicWriteFile(m.filePath, data, 0600); err != nil {
		return fmt.Errorf("写入会话文件失败: %w", err)
	}
	if m.legacyFilePath != "" && m.legacyFilePath != m.filePath {
		if err := os.Remove(m.legacyFilePath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除旧会话文件失败: %w", err)
		}
	}
	return nil
}

// Load 从文件加载会话配置
func (m *Manager) Load() (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := os.ReadFile(m.filePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("读取会话文件失败: %w", err)
		}
		return m.loadLegacy()
	}

	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("解析会话文件失败: %w", err)
	}

	return &s, nil
}

func (m *Manager) loadLegacy() (*Session, error) {
	if m.legacyFilePath == "" || m.legacyFilePath == m.filePath {
		return nil, nil
	}
	data, err := os.ReadFile(m.legacyFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取旧会话文件失败: %w", err)
	}
	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("解析旧会话文件失败: %w", err)
	}
	if err := m.saveUnlocked(&s); err != nil {
		return nil, fmt.Errorf("迁移旧会话文件失败: %w", err)
	}
	return &s, nil
}

func (m *Manager) saveUnlocked(s *Session) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化会话失败: %w", err)
	}
	if err := localdata.AtomicWriteFile(m.filePath, data, 0600); err != nil {
		return fmt.Errorf("写入会话文件失败: %w", err)
	}
	if err := os.Remove(m.legacyFilePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("删除旧会话文件失败: %w", err)
	}
	return nil
}

// Clear 清除会话文件
func (m *Manager) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	err := os.Remove(m.filePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("清除会话文件失败: %w", err)
	}
	if m.legacyFilePath != "" {
		err = os.Remove(m.legacyFilePath)
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("清除旧会话文件失败: %w", err)
		}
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
