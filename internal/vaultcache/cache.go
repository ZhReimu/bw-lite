package vaultcache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bw-lite/internal/localdata"
	"bw-lite/internal/vault"
)

const CurrentVersion = 2

const (
	SourceRemote = "remote"
	SourceEdge   = "edge"
)

// KDFConfig 是离线派生主密钥所需的参数。
type KDFConfig struct {
	Type        int    `json:"type"`
	Iterations  int    `json:"iterations"`
	Memory      uint32 `json:"memory,omitempty"`
	Parallelism uint32 `json:"parallelism,omitempty"`
}

// Cache 统一保存账号设置、2FA 记住令牌和离线解锁所需的密文材料。
type Cache struct {
	Version                int            `json:"version"`
	ServerURL              string         `json:"serverURL"`
	Email                  string         `json:"email"`
	TwoFactorRememberToken string         `json:"twoFactorRememberToken,omitempty"`
	RememberAllow          bool           `json:"rememberAllow"`
	UserID                 string         `json:"userID,omitempty"`
	SyncedAt               time.Time      `json:"syncedAt,omitempty"`
	Source                 string         `json:"source,omitempty"`
	KDF                    KDFConfig      `json:"kdf,omitempty"`
	MasterPasswordSalt     string         `json:"masterPasswordSalt,omitempty"`
	EncryptedUserKey       string         `json:"encryptedUserKey,omitempty"`
	Ciphers                []vault.Cipher `json:"ciphers,omitempty"`
}

func (c *Cache) Validate() error {
	if c == nil {
		return fmt.Errorf("缓存为空")
	}
	if c.Version != CurrentVersion {
		return fmt.Errorf("不支持的缓存版本: %d", c.Version)
	}
	if strings.TrimSpace(c.ServerURL) == "" || strings.TrimSpace(c.Email) == "" {
		return fmt.Errorf("缓存账号信息不完整")
	}
	if !c.HasVaultData() {
		return nil
	}
	if c.KDF.Type != 0 && c.KDF.Type != 1 {
		return fmt.Errorf("不支持的 KDF 类型: %d", c.KDF.Type)
	}
	if c.KDF.Iterations <= 0 || c.EncryptedUserKey == "" || c.SyncedAt.IsZero() {
		return fmt.Errorf("缓存解锁信息不完整")
	}
	return nil
}

// HasVaultData 判断缓存是否包含可用于离线解锁的完整密码库材料。
func (c *Cache) HasVaultData() bool {
	if c == nil {
		return false
	}
	return !c.SyncedAt.IsZero() || c.Source != "" || c.KDF.Type != 0 || c.KDF.Iterations != 0 ||
		c.KDF.Memory != 0 || c.KDF.Parallelism != 0 || c.MasterPasswordSalt != "" ||
		c.EncryptedUserKey != "" || len(c.Ciphers) != 0
}

type Manager struct {
	mu       sync.RWMutex
	filePath string
}

func NewManager() *Manager {
	return NewManagerAt(localdata.DefaultDir())
}

func NewManagerAt(dataDir string) *Manager {
	return &Manager{filePath: filepath.Join(dataDir, "vault-cache.json")}
}

func (m *Manager) Path() string {
	return m.filePath
}

func (m *Manager) Save(cache *Cache) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := cache.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化密码库缓存失败: %w", err)
	}
	if err := localdata.AtomicWriteFile(m.filePath, data, 0600); err != nil {
		return fmt.Errorf("写入密码库缓存失败: %w", err)
	}
	return nil
}

func (m *Manager) Load() (*Cache, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取密码库缓存失败: %w", err)
	}
	var cache Cache
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, fmt.Errorf("解析密码库缓存失败: %w", err)
	}
	if err := cache.Validate(); err != nil {
		return nil, fmt.Errorf("密码库缓存无效: %w", err)
	}
	return &cache, nil
}

func (m *Manager) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.Remove(m.filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("清除密码库缓存失败: %w", err)
	}
	return nil
}
