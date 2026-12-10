package pairing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// These tests build a Store under t.TempDir and never call Open, so they do not
// touch the real state folder. Only open_lbatest_test.go calls Open.

const (
	childEnv = "LBA_PAIRING_CHILD" // Holds the JSON of a childJob.

	processCount = 8
	perProcess   = 10

	quickReturn = 2 * time.Second // A wide bound, for a loaded computer.
)

var (
	recA = Record{BrowserID: "id-a", Label: "Work", ProfileDirectory: "Default"}
	recB = Record{BrowserID: "id-b", Label: "Home", ProfileDirectory: "Profile 1"}
)

// childJob is the work of one child process.
type childJob struct {
	Path     string
	LockPath string
	Records  []Record
}

// TestMain runs a child job in place of the tests when childEnv is set.
func TestMain(m *testing.M) {
	if job := os.Getenv(childEnv); job != "" {
		if err := runChild(job); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runChild waits for stdin to close, so that all children start together. Then it
// upserts the records of the job.
func runChild(job string) error {
	var j childJob
	if err := json.Unmarshal([]byte(job), &j); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return err
	}
	// Polling is not fair the way a blocking flock is. These jobs prove the lock,
	// not the limit.
	lockLimit = time.Minute
	s := &Store{path: j.Path, lockPath: j.LockPath}
	for _, r := range j.Records {
		if err := s.Upsert(context.Background(), r); err != nil {
			return err
		}
	}
	return nil
}

// runChildren starts one child for each list of records. It releases them
// together and waits for all of them.
func runChildren(t *testing.T, s *Store, lists [][]Record) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	cmds := make([]*exec.Cmd, len(lists))
	outs := make([]bytes.Buffer, len(lists))
	stdins := make([]io.Closer, len(lists))
	for i, records := range lists {
		job, err := json.Marshal(childJob{Path: s.path, LockPath: s.lockPath, Records: records})
		if err != nil {
			t.Fatalf("encode job: %v", err)
		}
		cmd := exec.CommandContext(t.Context(), exe)
		cmd.Env = append(os.Environ(), childEnv+"="+string(job))
		cmd.Stdout, cmd.Stderr = &outs[i], &outs[i]
		if stdins[i], err = cmd.StdinPipe(); err != nil {
			t.Fatalf("stdin pipe: %v", err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatalf("start child: %v", err)
		}
		cmds[i] = cmd
	}
	for _, c := range stdins {
		c.Close()
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Errorf("child %d: %v: %s", i, err, outs[i].String())
		}
	}
}

// newStore returns a Store in a new temporary folder. The folder has no files.
func newStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	return &Store{
		path:     filepath.Join(dir, "pairing.json"),
		lockPath: filepath.Join(dir, "pairing.lock"),
	}
}

// upsert calls Upsert for each record and fails the test on an error.
func upsert(t *testing.T, s *Store, records ...Record) {
	t.Helper()
	for _, r := range records {
		if err := s.Upsert(t.Context(), r); err != nil {
			t.Fatalf("Upsert(%+v): %v", r, err)
		}
	}
}

// holdLock takes the write lock of s on its own open file description, the way
// another daemon does. It returns the function that drops the lock.
func holdLock(t *testing.T, s *Store) func() {
	t.Helper()
	unlock, err := s.lock(t.Context())
	if err != nil {
		t.Fatalf("lock: %v", err)
	}
	t.Cleanup(unlock)
	return unlock
}

// setLockLimit replaces lockLimit for one test.
func setLockLimit(t *testing.T, limit time.Duration) {
	t.Helper()
	old := lockLimit
	lockLimit = limit
	t.Cleanup(func() { lockLimit = old })
}

// wantRecords checks the exact list in the file, in order.
func wantRecords(t *testing.T, s *Store, want ...Record) {
	t.Helper()
	got, err := s.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("records %+v, want %+v", got, want)
	}
}

// wantNames checks the exact list of file names in the folder of s.
func wantNames(t *testing.T, s *Store, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(s.path))
	if err != nil {
		t.Fatalf("read folder: %v", err)
	}
	got := make([]string, 0, len(entries))
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("files %q, want %q", got, want)
	}
}

// wantMode checks the permission bits of path.
func wantMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s has mode %04o, want %04o", path, got, want)
	}
}

// readBytes returns the content of path.
func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return b
}

// writeFile writes the pairing file with an exact mode.
func writeFile(t *testing.T, s *Store, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(s.path, []byte(content), mode); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.Chmod(s.path, mode); err != nil { // The umask limits WriteFile.
		t.Fatalf("chmod: %v", err)
	}
}

// wantError checks that err wraps target and names path.
func wantError(t *testing.T, err, target error, path string) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("got %v, want %v", err, target)
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q does not name %s", err, path)
	}
}

func TestReadMissingIsEmpty(t *testing.T) {
	s := newStore(t)
	wantRecords(t, s)
	wantNames(t, s) // A read makes no file.
}

func TestDeletedFileReadsEmpty(t *testing.T) {
	s := newStore(t)
	upsert(t, s, recA)
	if err := os.Remove(s.path); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, ok, err := s.ByBrowserID(recA.BrowserID); ok || err != nil {
		t.Errorf("ByBrowserID: found %v, error %v, want false, nil", ok, err)
	}
}

func TestLookups(t *testing.T) {
	missing, full := newStore(t), newStore(t)
	upsert(t, full, recA, recB)
	byID := (*Store).ByBrowserID
	byDir := (*Store).ByDirectory
	tests := []struct {
		name   string
		store  *Store
		lookup func(*Store, string) (Record, bool, error)
		key    string
		want   Record
		found  bool
	}{
		{"id hit", full, byID, recB.BrowserID, recB, true},
		{"id miss", full, byID, "id-c", Record{}, false},
		{"id on missing file", missing, byID, recA.BrowserID, Record{}, false},
		{"directory hit", full, byDir, recB.ProfileDirectory, recB, true},
		{"directory miss", full, byDir, "Profile 9", Record{}, false},
		{"directory on missing file", missing, byDir, recA.ProfileDirectory, Record{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found, err := tt.lookup(tt.store, tt.key)
			if err != nil {
				t.Fatalf("lookup: %v", err)
			}
			if got != tt.want || found != tt.found {
				t.Errorf("got %+v, %v, want %+v, %v", got, found, tt.want, tt.found)
			}
		})
	}
}

func TestFileShape(t *testing.T) {
	s := newStore(t)
	upsert(t, s, recA)
	want := `[
  {
    "browser_id": "id-a",
    "label": "Work",
    "profile_directory": "Default"
  }
]
`
	if got := string(readBytes(t, s.path)); got != want {
		t.Errorf("file\n%s\nwant\n%s", got, want)
	}
}

func TestUpsertTwoIDsBothStay(t *testing.T) {
	s := newStore(t)
	upsert(t, s, recA, recB)
	wantRecords(t, s, recA, recB)
}

func TestUpsertNewIDReplacesDirectory(t *testing.T) {
	s := newStore(t)
	next := Record{BrowserID: "id-new", Label: "Work 2", ProfileDirectory: recA.ProfileDirectory}
	upsert(t, s, recA, recB, next)
	wantRecords(t, s, recB, next)
}

func TestUpsertNewDirectoryMovesBrowser(t *testing.T) {
	s := newStore(t)
	next := Record{BrowserID: recA.BrowserID, Label: "Moved", ProfileDirectory: "Profile 2"}
	upsert(t, s, recA, recB, next)
	wantRecords(t, s, recB, next)
}

func TestUpsertDropsBothConflicts(t *testing.T) {
	s := newStore(t)
	next := Record{BrowserID: recA.BrowserID, Label: "Both", ProfileDirectory: recB.ProfileDirectory}
	upsert(t, s, recA, recB, next)
	wantRecords(t, s, next)
}

func TestUpsertSamePairSameLabelNoWrite(t *testing.T) {
	s := newStore(t)
	upsert(t, s, recA)
	before := readBytes(t, s.path)
	beforeInfo, err := os.Stat(s.path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	upsert(t, s, recA)
	if got := readBytes(t, s.path); !bytes.Equal(got, before) {
		t.Errorf("file changed:\n%s", got)
	}
	afterInfo, err := os.Stat(s.path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if !os.SameFile(beforeInfo, afterInfo) { // A rename gives a new file.
		t.Error("file was replaced")
	}
}

// TestUpsertSamePairNewLabelWrites shows spec 17.3 (Profile pick, item 4): a new
// label is a change, so the record is replaced and moves to the end of the list.
func TestUpsertSamePairNewLabelWrites(t *testing.T) {
	s := newStore(t)
	upsert(t, s, recA, recB)
	beforeInfo, err := os.Stat(s.path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	relabeled := recA
	relabeled.Label = "New label"
	upsert(t, s, relabeled)
	wantRecords(t, s, recB, relabeled)
	wantMode(t, s.path, 0o600)
	afterInfo, err := os.Stat(s.path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if os.SameFile(beforeInfo, afterInfo) { // A rename gives a new file.
		t.Error("file was not replaced")
	}
}

// TestConfirmKeepsStoredLabel shows spec 17.3 (Profile pick, item 10): a confirm
// keeps the label of the stored record of its directory, read under the lock, also
// for a new browser_id, and a directory with no record takes the label of r.
func TestConfirmKeepsStoredLabel(t *testing.T) {
	s := newStore(t)
	upsert(t, s, recA, recB)
	reinstall := Record{BrowserID: "id-c", Label: "Person 1", ProfileDirectory: recA.ProfileDirectory}
	if err := s.Confirm(t.Context(), reinstall); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	kept := reinstall
	kept.Label = recA.Label
	wantRecords(t, s, recB, kept)

	fresh := Record{BrowserID: "id-d", Label: "Test", ProfileDirectory: "Profile 2"}
	if err := s.Confirm(t.Context(), fresh); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	wantRecords(t, s, recB, kept, fresh)
}

func TestUpsertFileMode(t *testing.T) {
	t.Run("new file", func(t *testing.T) {
		s := newStore(t)
		upsert(t, s, recA)
		wantMode(t, s.path, 0o600)
		wantMode(t, s.lockPath, 0o600)
	})
	t.Run("older open file", func(t *testing.T) {
		s := newStore(t)
		older, err := json.Marshal([]Record{recA})
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		writeFile(t, s, string(older), 0o644)
		upsert(t, s, recB)
		wantMode(t, s.path, 0o600)
		wantRecords(t, s, recA, recB)
	})
}

func TestUpsertLeavesNoTemp(t *testing.T) {
	s := newStore(t)
	upsert(t, s, recA, recB)
	wantNames(t, s, "pairing.json", "pairing.lock")
}

func TestUpsertRejectsEmpty(t *testing.T) {
	tests := []struct {
		name string
		r    Record
	}{
		{"empty id", Record{Label: "x", ProfileDirectory: "Default"}},
		{"empty directory", Record{BrowserID: "id", Label: "x"}},
		{"both empty", Record{Label: "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newStore(t)
			if err := s.Upsert(t.Context(), tt.r); !errors.Is(err, ErrEmpty) {
				t.Fatalf("got %v, want ErrEmpty", err)
			}
			wantNames(t, s)
		})
	}
}

// corruptFiles lists the contents that Read must refuse.
var corruptFiles = []struct {
	name    string
	content string
}{
	{"garbage", "not json"},
	{"zero bytes", ""},
	{"object", "{}"},
	{"null", "null"},
	{"empty record", "[{}]"},
	{"no directory", `[{"browser_id": "id-a"}]`},
	{"no id", `[{"profile_directory": "Default"}]`},
	{"list then text", "[] x"},
	{"two records for one id", `[
		{"browser_id": "id-a", "profile_directory": "Default"},
		{"browser_id": "id-a", "profile_directory": "Profile 1"}]`},
	{"two records for one directory", `[
		{"browser_id": "id-a", "profile_directory": "Default"},
		{"browser_id": "id-b", "profile_directory": "Default"}]`},
}

func TestReadCorrupt(t *testing.T) {
	for _, tt := range corruptFiles {
		t.Run(tt.name, func(t *testing.T) {
			s := newStore(t)
			writeFile(t, s, tt.content, 0o600)
			_, err := s.Read()
			wantError(t, err, ErrCorrupt, s.path)
			if _, _, err := s.ByBrowserID("id-a"); !errors.Is(err, ErrCorrupt) {
				t.Errorf("ByBrowserID: got %v, want ErrCorrupt", err)
			}
			if _, _, err := s.ByDirectory("Default"); !errors.Is(err, ErrCorrupt) {
				t.Errorf("ByDirectory: got %v, want ErrCorrupt", err)
			}
		})
	}
}

func TestReadEmptyList(t *testing.T) {
	s := newStore(t)
	writeFile(t, s, "[]\n", 0o600)
	wantRecords(t, s)
}

func TestReadFolderIsError(t *testing.T) {
	s := newStore(t)
	if err := os.Mkdir(s.path, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	_, err := s.Read()
	wantError(t, err, syscall.EISDIR, s.path)
}

func TestUpsertCorruptNeverOverwrites(t *testing.T) {
	for _, tt := range corruptFiles {
		t.Run(tt.name, func(t *testing.T) {
			s := newStore(t)
			writeFile(t, s, tt.content, 0o600)
			wantError(t, s.Upsert(t.Context(), recA), ErrCorrupt, s.path)
			if got := string(readBytes(t, s.path)); got != tt.content {
				t.Errorf("file is %q, want %q", got, tt.content)
			}
			wantNames(t, s, "pairing.json", "pairing.lock")
		})
	}
}

func TestUpsertMissingFolder(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	tests := []struct {
		name  string
		store *Store
		named string
	}{
		{
			"no folder for the lock",
			&Store{path: filepath.Join(missing, "pairing.json"), lockPath: filepath.Join(missing, "pairing.lock")},
			filepath.Join(missing, "pairing.lock"),
		},
		{
			"no folder for the file",
			&Store{path: filepath.Join(missing, "pairing.json"), lockPath: filepath.Join(dir, "pairing.lock")},
			filepath.Join(missing, "pairing.json"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantError(t, tt.store.Upsert(t.Context(), recA), os.ErrNotExist, tt.named)
		})
	}
}

func TestWriteFailureRemovesTemp(t *testing.T) {
	s := newStore(t)
	if err := os.Mkdir(s.path, 0o700); err != nil { // A rename onto a folder fails.
		t.Fatalf("mkdir: %v", err)
	}
	wantError(t, s.write([]Record{recA}), fs.ErrExist, s.path)
	wantNames(t, s, "pairing.json") // The folder, and no temporary file.
}

func TestUpsertGoroutines(t *testing.T) {
	s := newStore(t)
	want := distinctRecords(0, 2*processCount)
	var wg sync.WaitGroup
	for _, r := range want {
		wg.Go(func() {
			if err := s.Upsert(t.Context(), r); err != nil {
				t.Errorf("Upsert(%+v): %v", r, err)
			}
		})
	}
	wg.Wait()
	wantSameSet(t, s, want)
}

func TestUpsertLockBusy(t *testing.T) {
	const limit = 50 * time.Millisecond
	s := newStore(t)
	holdLock(t, s)
	setLockLimit(t, limit)
	start := time.Now()
	err := s.Upsert(t.Context(), recA)
	took := time.Since(start)
	wantError(t, err, ErrLockBusy, s.lockPath)
	if took < limit || took > quickReturn {
		t.Errorf("took %v, want at least %v and at most %v", took, limit, quickReturn)
	}
	wantNames(t, s, "pairing.lock")
}

func TestUpsertCancelledCtxReturnsAtOnce(t *testing.T) {
	t.Run("before the call", func(t *testing.T) {
		s := newStore(t)
		holdLock(t, s)
		setLockLimit(t, time.Minute)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		start := time.Now()
		err := s.Upsert(ctx, recA)
		wantError(t, err, context.Canceled, s.lockPath)
		if took := time.Since(start); took > quickReturn {
			t.Errorf("took %v, want at most %v", took, quickReturn)
		}
		wantNames(t, s, "pairing.lock")
	})
	t.Run("during the wait", func(t *testing.T) {
		s := newStore(t)
		holdLock(t, s)
		setLockLimit(t, time.Minute)
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(20*time.Millisecond, cancel)
		start := time.Now()
		err := s.Upsert(ctx, recA)
		wantError(t, err, context.Canceled, s.lockPath)
		if took := time.Since(start); took > quickReturn {
			t.Errorf("took %v, want at most %v", took, quickReturn)
		}
	})
	t.Run("free lock still writes", func(t *testing.T) {
		s := newStore(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := s.Upsert(ctx, recA); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
		wantRecords(t, s, recA)
	})
}

func TestUpsertWaitsForFreeLock(t *testing.T) {
	s := newStore(t)
	unlock := holdLock(t, s)
	setLockLimit(t, time.Minute)
	done := make(chan error, 1)
	go func() { done <- s.Upsert(context.Background(), recA) }()
	select {
	case err := <-done:
		t.Fatalf("Upsert returned %v while the lock was held", err)
	case <-time.After(10 * lockPoll):
	}
	wantRecords(t, s)
	unlock()
	if err := <-done; err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	wantRecords(t, s, recA)
}

// TestLocked shows the lock of the audit cap (spec 17.6, Audit cap). The second
// Store has the same two paths, as another daemon has.
func TestLocked(t *testing.T) {
	t.Run("the second waits", func(t *testing.T) {
		s := newStore(t)
		other := &Store{path: s.path, lockPath: s.lockPath}
		setLockLimit(t, time.Minute)
		inside, release := make(chan struct{}), make(chan struct{})
		first := make(chan error, 1)
		go func() {
			first <- s.Locked(context.Background(), func() error {
				close(inside)
				<-release
				return nil
			})
		}()
		select {
		case <-inside:
		case err := <-first:
			t.Fatalf("the first Locked returned %v with no run of fn", err)
		}
		ran := make(chan struct{})
		second := make(chan error, 1)
		go func() {
			second <- other.Locked(context.Background(), func() error {
				close(ran)
				return nil
			})
		}()
		select {
		case <-ran:
			t.Fatal("the second fn ran while the first held the lock")
		case err := <-second:
			t.Fatalf("the second Locked returned %v while the first held the lock", err)
		case <-time.After(10 * lockPoll):
		}
		close(release)
		if err := <-first; err != nil {
			t.Fatalf("the first Locked: %v", err)
		}
		if err := <-second; err != nil {
			t.Fatalf("the second Locked: %v", err)
		}
		select {
		case <-ran:
		default:
			t.Fatal("the second fn did not run")
		}
	})
	t.Run("busy", func(t *testing.T) {
		s := newStore(t)
		other := &Store{path: s.path, lockPath: s.lockPath}
		holdLock(t, s)
		setLockLimit(t, 50*time.Millisecond)
		ran := false
		err := other.Locked(t.Context(), func() error {
			ran = true
			return nil
		})
		wantError(t, err, ErrLockBusy, s.lockPath)
		if ran {
			t.Error("fn ran with a busy lock")
		}
	})
	t.Run("the error of fn", func(t *testing.T) {
		s := newStore(t)
		sentinel := errors.New("fn failed")
		if err := s.Locked(t.Context(), func() error { return sentinel }); err != sentinel {
			t.Fatalf("got %v, want the error of fn", err)
		}
		// The lock is free again after the return.
		if err := s.Locked(t.Context(), func() error { return nil }); err != nil {
			t.Fatalf("a second Locked: %v", err)
		}
	})
}

// TestUpsertProcessesOneRecord shows the rule of spec 17.1: two daemons on one
// bind_result give one record. Children that write the same record cannot catch a
// missing lock. TestUpsertProcessesKeepEveryRecord does that.
func TestUpsertProcessesOneRecord(t *testing.T) {
	s := newStore(t)
	same := make([][]Record, processCount)
	moved := make([][]Record, processCount)
	dirs := make([]string, processCount)
	for i := range same {
		same[i] = []Record{recA}
		dirs[i] = fmt.Sprintf("Profile %d", i)
		moved[i] = []Record{{BrowserID: recA.BrowserID, Label: recA.Label, ProfileDirectory: dirs[i]}}
	}
	runChildren(t, s, same)
	wantRecords(t, s, recA)

	runChildren(t, s, moved) // The same id with different directories.
	got, err := s.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(got) != 1 || got[0].BrowserID != recA.BrowserID || !slices.Contains(dirs, got[0].ProfileDirectory) {
		t.Errorf("records %+v, want one record of %s in one of %q", got, recA.BrowserID, dirs)
	}
}

// TestUpsertProcessesKeepEveryRecord is the lock test. Without the lock, a child
// reads the list, another child renames a longer list over it, and the first
// child's rename drops that record.
func TestUpsertProcessesKeepEveryRecord(t *testing.T) {
	s := newStore(t)
	lists := make([][]Record, processCount)
	var want []Record
	for i := range lists {
		lists[i] = distinctRecords(i*perProcess, perProcess)
		want = append(want, lists[i]...)
	}
	runChildren(t, s, lists)
	wantSameSet(t, s, want)
}

// distinctRecords returns count records with their own ids and directories,
// numbered from first.
func distinctRecords(first, count int) []Record {
	list := make([]Record, count)
	for i := range list {
		n := first + i
		list[i] = Record{
			BrowserID:        fmt.Sprintf("id-%d", n),
			Label:            fmt.Sprintf("label %d", n),
			ProfileDirectory: fmt.Sprintf("Profile %d", n),
		}
	}
	return list
}

// wantSameSet checks the records in the file, in any order.
func wantSameSet(t *testing.T, s *Store, want []Record) {
	t.Helper()
	got, err := s.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(got) != len(want) {
		t.Errorf("got %d records, want %d", len(got), len(want))
	}
	for _, r := range want {
		if !slices.Contains(got, r) {
			t.Errorf("record %+v is missing", r)
		}
	}
}
