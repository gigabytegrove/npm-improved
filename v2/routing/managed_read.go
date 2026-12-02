package routing

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

// readRegular opens without following symlinks or blocking on special files.
// Inspect the opened descriptor, not a pathname that could change between
// stat and open. Read at most the configured limit even if a file grows.
func readRegular(path string) ([]byte, error) {
	const limit = 16 << 20
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() < 0 || st.Size() > limit {
		return nil, fmt.Errorf("invalid managed file %s", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit || int64(len(b)) != st.Size() {
		return nil, fmt.Errorf("managed file size changed: %s", path)
	}
	after, err := f.Stat()
	if err != nil || after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) {
		return nil, fmt.Errorf("managed file changed: %s", path)
	}
	return b, nil
}
