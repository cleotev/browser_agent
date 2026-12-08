package audit

import (
	"errors"
	"io/fs"
	"os"
)

// MaxBytes is the cap of the audit log: 50 MiB (spec 17.6, S17).
const MaxBytes = 50 << 20

// Over reports whether the file at path has more than maxBytes bytes. No file, and a
// file that Stat cannot read, are not over.
func Over(path string, maxBytes int64) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() > maxBytes
}

// Rotate renames path to old when the file at path has more than maxBytes bytes. The
// rename replaces a file at old, so one old file stays. It reports whether it made
// the rename. The caller holds the pairing lock (pairing.Store.Locked), and Rotate
// reads the size again, because another daemon can make the rename first. It sets the mode
// 0600 before the rename, as Open does: no later Open narrows the old file.
func Rotate(path, old string, maxBytes int64) (bool, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case info.Size() <= maxBytes:
		return false, nil
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return false, err
	}
	if err := os.Rename(path, old); err != nil {
		return false, err
	}
	return true, nil
}
