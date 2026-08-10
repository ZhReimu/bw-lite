package vaultcache

import (
	"path/filepath"
	"testing"
	"time"

	"bw-lite/internal/vault"
)

func TestManagerSaveLoadOverwriteAndClear(t *testing.T) {
	manager := NewManagerAt(filepath.Join(t.TempDir(), "data"))
	cache := &Cache{
		Version: CurrentVersion, ServerURL: "https://vault.example", Email: "user@example.com",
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
	if len(got.Ciphers) != 1 || got.Ciphers[0].ID != "second" {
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
	cache := &Cache{Version: CurrentVersion}
	if err := cache.Validate(); err == nil {
		t.Fatal("预期拒绝不完整缓存")
	}
}
