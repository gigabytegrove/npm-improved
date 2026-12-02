package routing

import (
	"fmt"
	"os"
	"syscall"
	"testing"
)

func TestProcessGone(t *testing.T) {
	for _, err := range []error{syscall.ENOENT, syscall.ESRCH, &os.PathError{Op: "read", Path: "/proc/123/cmdline", Err: syscall.ESRCH}, fmt.Errorf("wrapped: %w", os.ErrNotExist)} {
		if !processGone(err) {
			t.Fatalf("exited process treated as failure: %v", err)
		}
	}
	for _, err := range []error{nil, syscall.EACCES, syscall.EIO, syscall.EPERM} {
		if processGone(err) {
			t.Fatalf("unexpected process error ignored: %v", err)
		}
	}
}
