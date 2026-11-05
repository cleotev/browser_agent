//go:build lbatest

package scratch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestRecordRoundTrip(t *testing.T) {
	l := markedLayout(t)
	want := Record{PID: 7, Started: 8, Owner: 9, OwnerStarted: 10, Kind: kindSetup,
		Spawned: time.Date(2026, 11, 5, 1, 2, 3, 4, time.UTC)}
	if err := addRecord(l, want); err != nil {
		t.Fatal(err)
	}
	list, err := ReadRecords(l)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0] != want {
		t.Fatalf("ReadRecords = %+v, want one %+v", list, want)
	}
	if err := dropRecord(l, want); err != nil {
		t.Fatal(err)
	}
	if list, err = ReadRecords(l); err != nil || len(list) != 0 {
		t.Fatalf("after drop: %+v, %v", list, err)
	}
}

func TestRecordConcurrentWriters(t *testing.T) {
	l := markedLayout(t)
	const writers = 30
	var wg sync.WaitGroup
	for pid := 1; pid <= writers; pid++ {
		wg.Go(func() {
			if err := addRecord(l, Record{PID: pid}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	list, err := ReadRecords(l)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != writers {
		t.Fatalf("%d records, want %d", len(list), writers)
	}
}

func TestRecordMissingIsEmpty(t *testing.T) {
	list, err := ReadRecords(markedLayout(t))
	if err != nil || len(list) != 0 {
		t.Fatalf("ReadRecords = %+v, %v", list, err)
	}
}

func TestRecordCorruptIsError(t *testing.T) {
	for _, body := range []string{"{not json", "null", "{}"} {
		l := markedLayout(t)
		if err := os.WriteFile(l.recordPath(), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadRecords(l); !errors.Is(err, errCorruptRecords) {
			t.Errorf("body %q: err = %v, want errCorruptRecords", body, err)
		}
	}
}

func TestRecordReadCreatesNothing(t *testing.T) {
	l := newLayout(t)
	if list, err := ReadRecords(l); err != nil || len(list) != 0 {
		t.Fatalf("ReadRecords = %+v, %v", list, err)
	}
	if err := addRecord(l, Record{PID: 1}); err == nil {
		t.Error("a write to a missing home worked")
	}
	if exists(l.Home) {
		t.Error("the home came back")
	}
}

func TestRecordTempRemovedOnFailure(t *testing.T) {
	l := markedLayout(t)
	// A rename over a folder with an entry fails.
	if err := os.MkdirAll(filepath.Join(l.recordPath(), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeRecords(l, []Record{{PID: 1}}); err == nil {
		t.Fatal("writeRecords worked over a folder")
	}
	entries, err := os.ReadDir(l.Gate())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	want := []string{homeMarker, "pids.json"}
	if !slices.Equal(names, want) {
		t.Errorf("gate holds %v, want %v", names, want)
	}
}
