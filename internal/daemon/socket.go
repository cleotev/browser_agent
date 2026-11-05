package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/peer"
	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/internal/transport"
)

var checkPeer = peer.Check // replaced in tests

var (
	_ transport.Listener = (*unixListener)(nil)
	_ transport.Link     = (*unixLink)(nil)
)

// unixListener is the socket of this daemon.
type unixListener struct {
	ln        *net.UnixListener
	path      string
	logf      func(format string, args ...any)
	closeOnce sync.Once
	closeErr  error
}

// listenUnix makes the folders, removes a stale file of this pid, and binds
// SocketPath(pid) with mode 0600. Only this process owns that name, so the file
// is safe to remove. It returns the errors of paths, with ErrSocketPathLong
// before any umask change, and the errors of Remove and Listen. The folders come
// first because EnsureDir must not run under Umask(0o177).
func listenUnix(logf func(format string, args ...any)) (*unixListener, error) {
	for _, dir := range []func() (string, error){paths.StateDir, paths.SocketDir} {
		path, err := dir()
		if err != nil {
			return nil, err
		}
		if err := paths.EnsureDir(path); err != nil {
			return nil, err
		}
	}
	path, err := paths.SocketPath(os.Getpid())
	if err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("daemon: remove %s: %w", path, err)
	}
	// A child process inherits the umask, so it comes back at once.
	old := syscall.Umask(0o177)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	syscall.Umask(old)
	if err != nil {
		return nil, fmt.Errorf("daemon: listen %s: %w", path, err)
	}
	return &unixListener{ln: ln, path: path, logf: logf}, nil
}

// Accept returns the next link whose peer passed checkPeer. It closes a peer that
// fails, logs it, and goes on. It returns ctx.Err() when ctx ends. The deadline
// that wakes it stays on the listener, so the caller then only closes it.
func (u *unixListener) Accept(ctx context.Context) (transport.Link, error) {
	stop := context.AfterFunc(ctx, func() { u.ln.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	for {
		c, err := u.ln.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		if err := checkPeer(c); err != nil {
			c.Close()
			u.logf("peer refused: %v", err)
			continue
		}
		return &unixLink{c: c, lines: proto.NewLineReader(c)}, nil
	}
}

// Close stops the listener and removes the socket file. It returns the first
// result on each later call.
func (u *unixListener) Close() error {
	u.closeOnce.Do(func() {
		u.closeErr = u.ln.Close() // This also unlinks the file.
		if err := os.Remove(u.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			u.closeErr = cmp.Or(u.closeErr, err)
		}
	})
	return u.closeErr
}

// unixLink is one connection from a host. Each message is one line.
type unixLink struct {
	c     *net.UnixConn
	lines *proto.LineReader
}

// Read returns the next line. It skips blank lines. proto.ErrLineTooLong ends the
// link, because the rest of the stream is not a message.
func (u *unixLink) Read() ([]byte, error) {
	for {
		line, err := u.lines.ReadLine()
		if !errors.Is(err, proto.ErrEmptyMessage) {
			return line, err
		}
	}
}

// Write sends msg as one line.
func (u *unixLink) Write(msg []byte) error { return proto.WriteLine(u.c, msg) }

// Close closes the connection, which unblocks Read and Write.
func (u *unixLink) Close() error { return u.c.Close() }
