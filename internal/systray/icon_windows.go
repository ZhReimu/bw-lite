//go:build windows

package systray

import _ "embed"

//go:embed icon.ico
var iconBytes []byte
