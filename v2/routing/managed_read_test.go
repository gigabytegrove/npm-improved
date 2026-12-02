package routing

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestManagedReadRejectsUnsafeFiles(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "good")
	if err := os.WriteFile(good, []byte("known-good"), 0600); err != nil {
		t.Fatal(err)
	}
	if b, err := readRegular(good); err != nil || !bytes.Equal(b, []byte("known-good")) {
		t.Fatal(string(b), err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(root, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	large := filepath.Join(root, "large")
	f, err := os.Create(large)
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate((16 << 20) + 1)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, link, fifo, large, filepath.Join(root, "missing")} {
		if _, err := readRegular(path); err == nil {
			t.Fatalf("accepted unsafe file: %s", path)
		}
	}
}
