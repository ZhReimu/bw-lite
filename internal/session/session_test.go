package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMigratesLegacySession(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "bin", "data")
	legacy := filepath.Join(root, ".bw-lite-session.json")
	want := &Session{ServerURL: "https://vault.example", Email: "user@example.com", TwoFactorRememberToken: "token"}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, data, 0600); err != nil {
		t.Fatal(err)
	}

	manager := NewManagerAt(dataDir, legacy)
	got, err := manager.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Email != want.Email || got.ServerURL != want.ServerURL {
		t.Fatalf("迁移结果不正确: %#v", got)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "session.json")); err != nil {
		t.Fatalf("新会话文件不存在: %v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("旧会话文件未删除: %v", err)
	}
}

func TestSaveOverwritesAtomicallyAndClearRemovesBothPaths(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "legacy.json")
	manager := NewManagerAt(filepath.Join(root, "data"), legacy)
	if err := manager.Save(&Session{ServerURL: "https://one", Email: "one@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := manager.Save(&Session{ServerURL: "https://two", Email: "two@example.com"}); err != nil {
		t.Fatal(err)
	}
	got, err := manager.Load()
	if err != nil || got.Email != "two@example.com" {
		t.Fatalf("覆盖保存失败: %#v, %v", got, err)
	}
	if err := os.WriteFile(legacy, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := manager.Clear(); err != nil {
		t.Fatal(err)
	}
	if manager.Exists() {
		t.Fatal("清除后会话仍存在")
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("清除后旧会话仍存在")
	}
}
