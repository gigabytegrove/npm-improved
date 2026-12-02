package routing

import (
	"errors"
	"os"
	"syscall"
)

// Linux procfs can return ESRCH after a task exits between opening its file
// and reading it. That is disappearance, not an unverified live worker.
func processGone(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}
