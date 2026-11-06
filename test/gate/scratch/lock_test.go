//go:build lbatest

package scratch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadLockTable(t *testing.T) {
	links := []struct {
		target string
		pid    int
		ok     bool
	}{
		{"host-123", 123, true},
		{"a-b-c-123", 123, true},
		{"-123", 0, false},
		{"host-", 0, false},
		{"host-0", 0, false},
		{"host--1", 0, false},
		{"host-abc", 0, false},
		{"host-+5", 0, false},
		{"host-007", 0, false},
		{"host", 0, false},
		{"host-2147483647", 2147483647, true},
		{"host-2147483648", 0, false},
	}
	for _, c := range links {
		t.Run(c.target, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Symlink(c.target, filepath.Join(dir, singletonLock)); err != nil {
				t.Fatal(err)
			}
			pid, ok := ReadLock(dir)
			if pid != c.pid || ok != c.ok {
				t.Errorf("ReadLock = %d, %v, want %d, %v", pid, ok, c.pid, c.ok)
			}
		})
	}
	t.Run("no lock", func(t *testing.T) {
		if pid, ok := ReadLock(t.TempDir()); ok {
			t.Errorf("ReadLock = %d, want no lock", pid)
		}
	})
	t.Run("regular file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, singletonLock), []byte("host-1"), 0o600); err != nil {
			t.Fatal(err)
		}
		if pid, ok := ReadLock(dir); ok {
			t.Errorf("ReadLock = %d, want no lock", pid)
		}
	})
	t.Run("directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, singletonLock), 0o700); err != nil {
			t.Fatal(err)
		}
		if pid, ok := ReadLock(dir); ok {
			t.Errorf("ReadLock = %d, want no lock", pid)
		}
	})
}
