//go:build !windows

package app

import _ "embed"

//go:embed tray_icon.png
var trayIconBytes []byte
