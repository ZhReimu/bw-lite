package session

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	return &Manager{filePath: filepath.Join(t.TempDir(), ".bw-lite-session.json")}
}

func TestManagerLoadMissingFile(t *testing.T) {
	manager := newTestManager(t)
	session, err := manager.Load()
	if err != nil {
		t.Fatalf("读取不存在的会话文件返回错误: %v", err)
	}
	if session != nil {
		t.Fatalf("读取不存在的会话文件得到非空结果: %#v", session)
	}
}

func TestManagerSaveLoadAndClear(t *testing.T) {
	manager := newTestManager(t)
	want := &Session{
		ServerURL:              "https://vault.example.com",
		Email:                  "user@example.com",
		TwoFactorRememberToken: "remember-token",
	}
	if err := manager.Save(want); err != nil {
		t.Fatalf("保存会话失败: %v", err)
	}
	got, err := manager.Load()
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if got == nil || *got != *want {
		t.Fatalf("会话内容不一致: got %#v, want %#v", got, want)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(manager.filePath)
		if err != nil {
			t.Fatalf("读取会话文件权限失败: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("会话文件权限为 %o，期望 600", info.Mode().Perm())
		}
	}
	if err := manager.Clear(); err != nil {
		t.Fatalf("清除会话失败: %v", err)
	}
	if manager.Exists() {
		t.Fatal("清除后会话文件仍然存在")
	}
	if err := manager.Clear(); err != nil {
		t.Fatalf("重复清除不存在的会话文件返回错误: %v", err)
	}
}

func TestManagerLoadInvalidJSON(t *testing.T) {
	manager := newTestManager(t)
	invalid := []byte(`{"server_url":`)
	if err := os.WriteFile(manager.filePath, invalid, 0o600); err != nil {
		t.Fatalf("写入损坏会话文件失败: %v", err)
	}
	if _, err := manager.Load(); err == nil {
		t.Fatal("读取损坏 JSON 未返回错误")
	}
	data, err := os.ReadFile(manager.filePath)
	if err != nil {
		t.Fatalf("损坏文件被删除: %v", err)
	}
	if string(data) != string(invalid) {
		t.Fatalf("损坏文件被改写: %q", data)
	}
}

func TestSessionHasProfile(t *testing.T) {
	tests := []struct {
		name    string
		session *Session
		want    bool
	}{
		{name: "nil", session: nil, want: false},
		{name: "完整", session: &Session{ServerURL: "https://vault.example.com", Email: "user@example.com"}, want: true},
		{name: "缺少邮箱", session: &Session{ServerURL: "https://vault.example.com"}, want: false},
		{name: "缺少服务器", session: &Session{Email: "user@example.com"}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.session.HasProfile(); got != test.want {
				t.Fatalf("HasProfile() = %v, want %v", got, test.want)
			}
		})
	}
}
