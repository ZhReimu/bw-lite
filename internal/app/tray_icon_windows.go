//go:build windows

package app

import _ "embed"

// Windows 托盘使用 ICO，让系统按实际 DPI 选择 16/20/24/32px 子图。
//
//go:embed tray_icon.ico
var trayIconBytes []byte
