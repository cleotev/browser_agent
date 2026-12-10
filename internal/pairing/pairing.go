// Package pairing owns the pairing file. The file maps each browser_id to one
// Chrome profile directory (spec 17.1). All daemons share it.
//
// A write takes flock on a separate lock file, reads the list again, writes a
// temporary file, and renames it over the pairing file. The lock file is never
// deleted. The kernel drops the lock when a process dies, so a lock cannot go
// stale. flock excludes two open file descriptions, also in one process, so a
// Store needs no mutex. A stopped process keeps its lock, so a write polls the
// lock for a limited time and never blocks in flock.
//
// A write does not fsync the folder. A rename lost in a power cut gives the old
// list, so the next launch asks the user again.
package pairing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/sys/unix"

	"github.com/cleotev/browser_agent/internal/paths"
)

var (
	// ErrCorrupt means the pairing file is not a valid list of records. The file
	// stays as it is. This writer never makes one, so a person must look at it.
	ErrCorrupt = errors.New("pairing: corrupt file")

	// ErrEmpty means Upsert got an empty browser_id or profile_directory.
	ErrEmpty = errors.New("pairing: empty browser_id or profile_directory")

	// ErrLockBusy means another holder kept the write lock past the time limit.
	ErrLockBusy = errors.New("pairing: lock busy")
)

// lockPoll is the wait between two tries of the lock.
const lockPoll = 5 * time.Millisecond

var lockLimit = 5 * time.Second // replaced in tests

// Record is one entry of the pairing file.
type Record struct {
	BrowserID        string `json:"browser_id"`
	Label            string `json:"label"`
	ProfileDirectory string `json:"profile_directory"`
}

// Store is the pairing file. It is safe for concurrent use by goroutines and by
// processes. Every call reads the file, so one daemon sees the write of another.
type Store struct{ path, lockPath string }

// Open resolves the pairing paths and calls paths.EnsureDir on the state folder.
// It returns the errors of both.
func Open() (*Store, error) {
	dir, err := paths.StateDir()
	if err != nil {
		return nil, err
	}
	if err := paths.EnsureDir(dir); err != nil {
		return nil, err
	}
	path, err := paths.PairingPath()
	if err != nil {
		return nil, err
	}
	lockPath, err := paths.PairingLockPath()
	if err != nil {
		return nil, err
	}
	return &Store{path: path, lockPath: lockPath}, nil
}

// Read returns all records. A missing file is an empty list. A file that does not
// parse, a record with an empty browser_id or profile_directory, or a second
// record for one browser_id or one directory returns ErrCorrupt with the path in
// the text. A zero-byte file is corrupt, because this writer never makes one.
// Readers take no lock, because a write is a rename.
func (s *Store) Read() ([]Record, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pairing: read %q: %w", s.path, err)
	}
	var list []Record
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%w: %q: %v", ErrCorrupt, s.path, err)
	}
	if list == nil { // The JSON value null parses with no error.
		return nil, fmt.Errorf("%w: %q: not a list", ErrCorrupt, s.path)
	}
	ids, dirs := make(map[string]bool, len(list)), make(map[string]bool, len(list))
	for i, r := range list {
		if r.BrowserID == "" || r.ProfileDirectory == "" {
			return nil, fmt.Errorf("%w: %q: record %d: %v", ErrCorrupt, s.path, i, ErrEmpty)
		}
		if ids[r.BrowserID] || dirs[r.ProfileDirectory] {
			return nil, fmt.Errorf("%w: %q: record %d: repeats a browser_id or a directory",
				ErrCorrupt, s.path, i)
		}
		ids[r.BrowserID], dirs[r.ProfileDirectory] = true, true
	}
	return list, nil
}

// ByBrowserID returns the record of id. The bool is false if there is none. It
// returns the errors of Read.
func (s *Store) ByBrowserID(id string) (Record, bool, error) {
	return s.find(func(r Record) bool { return r.BrowserID == id })
}

// ByDirectory returns the record of a profile directory. The bool is false if
// there is none. It returns the errors of Read.
func (s *Store) ByDirectory(dir string) (Record, bool, error) {
	return s.find(func(r Record) bool { return r.ProfileDirectory == dir })
}

// find returns the first record that match accepts.
func (s *Store) find(match func(Record) bool) (Record, bool, error) {
	list, err := s.Read()
	if err != nil {
		return Record{}, false, err
	}
	i := slices.IndexFunc(list, match)
	if i < 0 {
		return Record{}, false, nil
	}
	return list[i], true, nil
}

// Upsert writes r under the lock and keeps one record for each browser_id and one
// for each directory. It drops every older record that has the id or the directory
// of r. The same record, with the same label, is no change and no write. A new
// label for the same pair is a change, and r replaces that record (spec 17.3,
// Profile pick, item 4). It returns ErrEmpty with nothing written. It returns the
// errors of Read, and a corrupt file stays as it is. If the lock is held, it
// returns ErrLockBusy at the time limit, or the error of ctx. A free lock ignores
// ctx, so a confirm at exit keeps its record.
func (s *Store) Upsert(ctx context.Context, r Record) error {
	return s.upsert(ctx, r, false)
}

// Confirm is Upsert for the confirm of a bind prompt: a stored record of the
// directory of r keeps its label, so a confirm never replaces a label that the
// person picked (spec 17.3, Profile pick, item 10). The stored label is read under
// the lock, so a pick that lands just before the confirm is not lost.
func (s *Store) Confirm(ctx context.Context, r Record) error {
	return s.upsert(ctx, r, true)
}

func (s *Store) upsert(ctx context.Context, r Record, keepLabel bool) error {
	if r.BrowserID == "" || r.ProfileDirectory == "" {
		return ErrEmpty
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	list, err := s.Read() // Read again, under the lock.
	if err != nil {
		return err
	}
	if keepLabel {
		sameDir := func(old Record) bool { return old.ProfileDirectory == r.ProfileDirectory }
		if i := slices.IndexFunc(list, sameDir); i >= 0 {
			r.Label = list[i].Label
		}
	}
	kept := make([]Record, 0, len(list)+1)
	for _, old := range list {
		if old == r { // Read keeps one record per id and per directory.
			return nil
		}
		sameID, sameDir := old.BrowserID == r.BrowserID, old.ProfileDirectory == r.ProfileDirectory
		if !sameID && !sameDir {
			kept = append(kept, old)
		}
	}
	return s.write(append(kept, r))
}

// lock takes the write lock and returns the function that drops it. It polls,
// because a blocking flock cannot end on ctx. The wait ends at ctx.Done or after
// lockLimit, with ErrLockBusy. All errors name the lock path.
func (s *Store) lock(ctx context.Context) (func(), error) {
	f, err := os.OpenFile(s.lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("pairing: open lock %q: %w", s.lockPath, err)
	}
	if err := flockWait(ctx, int(f.Fd())); err != nil {
		f.Close()
		return nil, fmt.Errorf("pairing: lock %q: %w", s.lockPath, err)
	}
	return func() { f.Close() }, nil
}

// Locked runs fn while this process holds the write lock of the pairing file. The
// audit cap uses it, so that two daemons that start at one time do not both rename
// the log (spec 17.6, S17). It returns the error of the lock (ErrLockBusy at the
// time limit, or the error of ctx) and does not run fn then. Else it returns the
// error of fn. fn must not call Upsert or Confirm: flock excludes a second open
// file description of the same process too, so that call waits to the time limit.
func (s *Store) Locked(ctx context.Context, fn func() error) error {
	unlock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}

// flockWait polls for flock on fd. It returns the error of ctx, ErrLockBusy after
// lockLimit, or an error of flock that a new try cannot fix.
func flockWait(ctx context.Context, fd int) error {
	limit := time.NewTimer(lockLimit)
	defer limit.Stop()
	for {
		err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return nil
		}
		if err != unix.EWOULDBLOCK && err != unix.EINTR {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-limit.C:
			return ErrLockBusy
		case <-time.After(lockPoll):
		}
	}
}

// write replaces the pairing file with list. The caller holds the lock. Any
// failure removes the temporary file and leaves the old file as it is.
func (s *Store) write(list []Record) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("pairing: encode: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), "pairing-*.tmp") // Mode 0600.
	if err != nil {
		return fmt.Errorf("pairing: write %q: %w", s.path, err)
	}
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), s.path)
	}
	if err != nil {
		os.Remove(f.Name())
		return fmt.Errorf("pairing: write %q: %w", s.path, err)
	}
	return nil
}
