//go:build windows

package updater

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"
)

func replaceFile(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	delay := 10 * time.Millisecond
	for attempt := 0; attempt < 6; attempt++ {
		err = windows.MoveFileEx(
			source,
			target,
			windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
		)
		if err == nil {
			return nil
		}
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return err
		}
		if attempt < 5 {
			time.Sleep(delay)
			delay *= 2
		}
	}
	return err
}

// Windows has no portable directory fsync; MOVEFILE_WRITE_THROUGH handles durability.
func syncDir(string) error { return nil }
