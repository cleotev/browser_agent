package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestExistingSocketGetsConnection(t *testing.T) {
	dir := tempDir(t)
	a := startDaemon(t, dir)
	a.waitFor(t, "!bound")

	startHost(t, dir)
	a.hello(t)
}

func TestNewSocketGetsConnection(t *testing.T) {
	dir := tempDir(t)
	h := startHost(t, dir)

	// The host is at its first wait or near it. A hello now can come only from
	// the NOTE_WRITE of this bind, or from the first scan if that is still to run,
	// so prove the scan is over with a first daemon, then bind a second one.
	a := startDaemon(t, dir)
	a.hello(t)
	b := startDaemon(t, dir)
	b.hello(t)
	checkRelay(t, h, b)
}

func TestDaemonsStartingDuringHostStart(t *testing.T) {
	const count = 8
	dir := tempDir(t)
	ds := make([]*fakeDaemon, 0, count)
	for range count / 2 {
		ds = append(ds, startDaemon(t, dir))
	}
	startHost(t, dir)
	for range count / 2 {
		ds = append(ds, startDaemon(t, dir))
	}
	for _, d := range ds {
		d.hello(t)
	}
}

func TestNonCanonicalNamesIgnored(t *testing.T) {
	dir := tempDir(t)
	names := []string{
		"0.sock", "-1.sock", "007.sock", "abc.sock", ".sock",
		"4294967297.sock", "2147483648.sock", "plain",
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	h := startHost(t, dir)
	a := startDaemon(t, dir) // Its dial shows that a scan saw the names.
	a.hello(t)

	for _, line := range h.log.all() {
		if strings.HasPrefix(line, "dial ") && line != "dial "+a.client {
			t.Errorf("stderr has %q, want a dial for no name but the daemon's", line)
		}
	}
	for _, name := range names {
		if !exists(t, filepath.Join(dir, name)) {
			t.Errorf("%s was removed", name)
		}
	}
}

func TestRetryEINTR(t *testing.T) {
	calls := 0
	got, err := retryEINTR(func() (int, error) {
		calls++
		if calls <= 2 {
			return -1, unix.EINTR
		}
		return 42, nil
	})
	if got != 42 || err != nil || calls != 3 {
		t.Fatalf("got %d, %v after %d calls, want 42, nil after 3", got, err, calls)
	}

	cause := errors.New("other")
	if _, err := retryEINTR(func() (int, error) { return -1, cause }); err != cause {
		t.Fatalf("got %v, want the error returned at once", err)
	}
}
