//go:build windows

package storage

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"
)

func isTransientReplaceErr(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func replaceFile(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return retryTransient(func() error {
		return windows.MoveFileEx(
			source,
			target,
			windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
		)
	}, isTransientReplaceErr, time.Sleep)
}
