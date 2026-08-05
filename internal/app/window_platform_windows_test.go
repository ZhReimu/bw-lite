//go:build windows

package app

import "testing"

func TestCreateIconFromEmbeddedICO(t *testing.T) {
	icon := createIconFromICO(trayIconBytes, 16, 16)
	if icon == 0 {
		t.Fatal("无法从内嵌 ICO 创建 Windows 标题栏图标")
	}
	procDestroyIcon.Call(icon)
}
