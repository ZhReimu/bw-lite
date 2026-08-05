package app

import (
	"errors"
	"testing"
)

func TestCoreInitialState(t *testing.T) {
	core := NewCore("1.2.3")
	state := core.GetState()
	if state.LoggedIn || state.Locked || state.KeyCount != 0 {
		t.Fatalf("unexpected initial state: %#v", state)
	}
	if state.Version != "1.2.3" {
		t.Fatalf("version = %q, want 1.2.3", state.Version)
	}
	if state.Keys == nil {
		t.Fatal("initial key list must be an empty slice")
	}
}

func TestSetRememberWithoutAgent(t *testing.T) {
	core := NewCore("test")
	if state := core.SetRemember(true); !state.Remember {
		t.Fatal("remember state was not enabled")
	}
	if state := core.SetRemember(false); state.Remember {
		t.Fatal("remember state was not disabled")
	}
}

func TestExtractErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "plain", err: errors.New("连接失败"), want: "连接失败"},
		{name: "message", err: errors.New(`认证失败 (HTTP 400): {"message":"用户名或密码错误"}`), want: "用户名或密码错误"},
		{name: "description", err: errors.New(`HTTP 400: {"error_description":"验证码无效"}`), want: "验证码无效"},
		{name: "invalid json", err: errors.New(`认证失败 (HTTP 500): {invalid}`), want: "认证失败"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractErrorMessage(tt.err); got != tt.want {
				t.Fatalf("extractErrorMessage() = %q, want %q", got, tt.want)
			}
		})
	}
}
