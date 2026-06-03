//go:build linux || darwin

package systray

import (
	_ "embed"
)

//go:embed icon.png
var iconData []byte
