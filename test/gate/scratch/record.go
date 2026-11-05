//go:build lbatest

package scratch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// ErrCorruptRecords means pids.json does not parse. No signal follows from it.
var ErrCorruptRecords = errors.New("scratch: corrupt pid records")

// Record kinds.
const (
	KindStart = "start"
	KindSetup = "setup"
	KindDebug = "debug"
	KindAdopt = "adopt"
)

// Record is one scratch Chrome. Started is the process start time, so a reused
// pid does not match. OwnerStarted does the same for the owner.
type Record struct {
	PID          int       `json:"pid"`
	Started      int64     `json:"started"`
	Owner        int       `json:"owner"`
	OwnerStarted int64     `json:"owner_started"`
	Kind         string    `json:"kind"`
	Spawned      time.Time `json:"spawned"`
}

// Same reports whether r and o name one process.
func (r Record) Same(o Record) bool { return r.PID == o.PID && r.Started == o.Started }

func (l Layout) recordPath() string { return filepath.Join(l.Gate(), "pids.json") }
func (l Layout) recordLock() string { return filepath.Join(l.Gate(), "pids.lock") }

// ReadRecords returns the list. A missing file is an empty list. It takes no lock,
// because a write is a rename, and it creates nothing, so a watcher cannot rebuild
// a removed home. A file that does not parse returns ErrCorruptRecords.
func ReadRecords(l Layout) ([]Record, error) {
	data, err := os.ReadFile(l.recordPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("scratch: read records: %w", err)
	}
	var list []Record
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrCorruptRecords, l.recordPath(), err)
	}
	if list == nil {
		return nil, fmt.Errorf("%w: %s: not a list", ErrCorruptRecords, l.recordPath())
	}
	return list, nil
}

// UpdateRecords changes the list under the lock: flock on a separate file, read
// again, write a temporary file, rename. It fails if the gate folder is gone, and
// it does not make that folder.
func UpdateRecords(l Layout, change func([]Record) []Record) error {
	f, err := os.OpenFile(l.recordLock(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("scratch: open lock: %w", err)
	}
	defer f.Close() // The close drops the lock.
	for {
		err = unix.Flock(int(f.Fd()), unix.LOCK_EX)
		if err != unix.EINTR {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("scratch: lock records: %w", err)
	}
	list, err := ReadRecords(l)
	if err != nil {
		return err
	}
	return writeRecords(l, change(list))
}

// writeRecords replaces the file. The caller holds the lock. Any failure removes
// the temporary file and leaves the old file as it is.
func writeRecords(l Layout, list []Record) error {
	if list == nil {
		list = []Record{}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("scratch: encode records: %w", err)
	}
	f, err := os.CreateTemp(l.Gate(), "pids-*.tmp") // Mode 0600.
	if err != nil {
		return fmt.Errorf("scratch: write records: %w", err)
	}
	_, err = f.Write(append(data, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), l.recordPath())
	}
	if err != nil {
		os.Remove(f.Name())
		return fmt.Errorf("scratch: write records: %w", err)
	}
	return nil
}

// addRecord appends r.
func addRecord(l Layout, r Record) error {
	return UpdateRecords(l, func(list []Record) []Record { return append(list, r) })
}

// dropRecord removes r.
func dropRecord(l Layout, r Record) error {
	return UpdateRecords(l, func(list []Record) []Record {
		kept := list[:0:0]
		for _, old := range list {
			if !old.Same(r) {
				kept = append(kept, old)
			}
		}
		return kept
	})
}
