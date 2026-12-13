package storage

import "time"

const maxReplaceAttempts = 6

var replaceBackoffBase = 10 * time.Millisecond

// retryTransient runs op with bounded exponential backoff while isTransient(err)
// is true, letting brief external file locks (antivirus, indexer) settle.
func retryTransient(op func() error, isTransient func(error) bool, sleep func(time.Duration)) error {
	delay := replaceBackoffBase
	var err error
	for attempt := 0; attempt < maxReplaceAttempts; attempt++ {
		err = op()
		if err == nil || !isTransient(err) || attempt == maxReplaceAttempts-1 {
			return err
		}
		sleep(delay)
		delay *= 2
	}
	return err
}
