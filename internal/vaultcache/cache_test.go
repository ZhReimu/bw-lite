package vaultcache

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"bw-lite/internal/vault"
)

func TestManagerSaveLoadOverwriteAndClear(t *testing.T) {
	manager := NewManagerAt(filepath.Join(t.TempDir(), "data"))
	cache := &Cache{
		Version: CurrentVersion, ServerURL: "https://vault.example", Email: "user@example.com",
		TwoFactorRememberToken: "token", RememberAllow: true,
		SyncedAt: time.Now().UTC(), Source: SourceRemote,
		KDF: KDFConfig{Type: 0, Iterations: 600000}, EncryptedUserKey: "2.a|b|c",
		Ciphers: []vault.Cipher{{ID: "first", Type: 5, SshKey: &vault.SshKeyData{PrivateKey: "x"}}},
	}
	if err := manager.Save(cache); err != nil {
		t.Fatal(err)
	}
	cache.Ciphers[0].ID = "second"
	if err := manager.Save(cache); err != nil {
		t.Fatal(err)
	}
	got, err := manager.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ciphers) != 1 || got.Ciphers[0].ID != "second" || got.TwoFactorRememberToken != "token" || !got.RememberAllow {
		t.Fatalf("读取到错误缓存: %#v", got)
	}
	if err := manager.Clear(); err != nil {
		t.Fatal(err)
	}
	got, err = manager.Load()
	if err != nil || got != nil {
		t.Fatalf("清除缓存失败: %#v, %v", got, err)
	}
}

func TestCacheValidateRejectsIncompleteMaterial(t *testing.T) {
	cache := &Cache{Version: CurrentVersion, ServerURL: "https://vault.example", Email: "user@example.com", EncryptedUserKey: "partial"}
	if err := cache.Validate(); err == nil {
		t.Fatal("预期拒绝不完整缓存")
	}
}

func TestCacheValidateAllowsProfileOnlyData(t *testing.T) {
	cache := &Cache{Version: CurrentVersion, ServerURL: "https://vault.example", Email: "user@example.com", RememberAllow: true}
	if err := cache.Validate(); err != nil {
		t.Fatalf("账号配置应允许保存: %v", err)
	}
	if cache.HasVaultData() {
		t.Fatal("账号配置不应被识别为离线密码库")
	}
}

func TestManagerRejectsOldCacheVersion(t *testing.T) {
	manager := NewManagerAt(filepath.Join(t.TempDir(), "data"))
	if err := os.MkdirAll(filepath.Dir(manager.Path()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manager.Path(), []byte(`{"version":1,"serverURL":"https://vault.example","email":"user@example.com"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Load(); err == nil {
		t.Fatal("读取旧版缓存时应直接报错")
	}
}
