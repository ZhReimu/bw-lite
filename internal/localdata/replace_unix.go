//go:build !windows

package localdata

import "os"

func replaceFile(source, target string) error {
	return os.Rename(source, target)
}
