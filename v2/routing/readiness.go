package routing

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func readRevision(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("invalid managed configuration")
	}
	line, err := bufio.NewReaderSize(f, 128).ReadSlice('\n')
	if err != nil {
		return "", fmt.Errorf("managed revision unavailable")
	}
	return revision(line)
}

// ProbeActive is a bounded point-in-time observation, not a claim about every
// upstream. It never reloads traffic or clears recovery material. It observes
// the disk revision and journal before and after a live probe rather than
// holding the transaction lock; health polling cannot obstruct operator saves.
func ProbeActive(ctx context.Context, conf string, pid int) error {
	if filepath.Base(conf) != "active.conf" || !safePath.MatchString(conf) || filepath.Clean(conf) != conf {
		return fmt.Errorf("invalid managed configuration path")
	}
	e := Engine{Runtime: Runtime{Root: filepath.Dir(conf)}}
	st, err := os.Lstat(e.Runtime.Root)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("invalid managed runtime directory")
	}
	if err = e.noActivationIntent(); err != nil {
		return err
	}
	if _, err = os.Lstat(e.path("rollback.conf")); !os.IsNotExist(err) {
		return fmt.Errorf("pending or inaccessible rollback state")
	}
	master, err := e.master()
	if err != nil || master.pid != pid {
		return fmt.Errorf("managed master not observed")
	}
	rev, err := readRevision(conf)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", e.path("revision.sock"))
	}}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/", nil)
	if err != nil {
		return err
	}
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("managed revision not responding: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 128))
	if err != nil || response.StatusCode != 200 || string(body) != rev {
		return fmt.Errorf("managed revision not verified")
	}
	current, err := e.master()
	if err != nil || current.pid != pid || current.started != master.started {
		return fmt.Errorf("managed master changed during readiness check")
	}
	latest, err := readRevision(conf)
	if err != nil || latest != rev {
		return fmt.Errorf("managed configuration changed during readiness check")
	}
	if err = e.noActivationIntent(); err != nil {
		return err
	}
	if _, err = os.Lstat(e.path("rollback.conf")); !os.IsNotExist(err) {
		return fmt.Errorf("pending or inaccessible rollback state")
	}
	return nil
}
