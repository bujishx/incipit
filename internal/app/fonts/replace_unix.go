//go:build !windows

package fonts

import "os"

func replaceFile(from, to string) error {
	return os.Rename(from, to)
}
