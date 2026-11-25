//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// This test is outside rule 4 of spec 10.1 (no tests of test tools), and rule 7 asks
// for the reason (#329). The fault that it guards, a Chrome start before the row on
// the home of a row with profile_seed false, shows only as a false FAIL of T18-noseed
// in a live G2 on Chrome 158, and a dry run starts no Chrome: its HOME line is a text
// of homeActs, not the acts of the live code. So the order of the starts has no other
// check before the gate.

// recorder stands in for the engine as the chromeActs of a run. It records each act
// and starts nothing. Its pairing writes one audit line, as the daemon of the pairing
// does, so the test can see where the marks of the row are.
type recorder struct{ acts []string }

func (r *recorder) add(act string) error {
	r.acts = append(r.acts, act)
	return nil
}

// take returns the acts since the last take.
func (r *recorder) take() []string {
	acts := r.acts
	r.acts = nil
	return acts
}

func (r *recorder) startChrome(h *home, profile string, u *ui) error {
	return r.add("start " + profile)
}

func (r *recorder) waitReady(h *home, flags []string, errFile string) error {
	return r.add(strings.TrimSpace("ready " + strings.Join(flags, " ")))
}

func (r *recorder) pair(h *home, profile string, u *ui, errFile string) error {
	if err := os.MkdirAll(filepath.Dir(h.auditFile()), 0o700); err != nil {
		return err
	}
	line := []byte(`{"event":"end","client":"gate-pair","tool":"browser_launch"}` + "\n")
	f, err := os.OpenFile(h.auditFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(line); err != nil {
		return err
	}
	return r.add("pair " + profile)
}

func (r *recorder) seedSites(h *home, profile string, u *ui, errFile string) error {
	return r.add("seed " + profile)
}

func (r *recorder) stopChrome(h *home) error { return r.add("stop") }

// ownRow is a row with a home of its own. The first %s is the value of profile_seed,
// and the second is the text of a wait, which can name a host of the page server.
const ownRow = `{"id": "OWN", "step": "g2", "uc": ["UC7"], "title": "A row on a home of its own",
 "chrome": {"profile": "Default", "panel": "closed", "tap": false, "own_home": true, "profile_seed": %s},
 "clients": {}, "files": [],
 "steps": [{"kind": "wait", "for": "text", "in": "chrome", "contains": %q}]}`

// TestOwnHomeChromeStarts runs the setup of an own home (firstRuns) and the start of
// its row (rowRun.start) with a recorder in the place of the Chrome acts. A row with
// profile_seed false gets no Chrome start before its own, and that start pairs the
// home, with the seed only when the row names a host of the page server. A row with
// the seed keeps the first run of today: a start of its own for the pairing and the
// seed, a stop, and then the start of the row. A later start in the row (a ui step
// chrome_start) pairs no more. The dry run prints the same acts in its HOME line.
func TestOwnHomeChromeStarts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		seed     string // profile_seed
		text     string // The text of the wait step.
		setup    []string
		start    []string
		homeLine string
	}{
		{
			name: "no seed", seed: "false", text: "LBA-OWN",
			setup:    nil,
			start:    []string{"start Default", "ready", "pair Default", "ready --profile Default"},
			homeLine: "HOME own:OWN: setup --no-seed, then the row: start, pair",
		},
		{
			name: "no seed, a host of the page server", seed: "false", text: "$base/m2/empty.html",
			setup:    nil,
			start:    []string{"start Default", "ready", "pair Default", "seed Default", "ready --profile Default"},
			homeLine: "HOME own:OWN: setup --no-seed, then the row: start, pair, seed",
		},
		{
			name: "seed", seed: "true", text: "LBA-OWN",
			setup:    []string{"start Default", "ready", "pair Default", "seed Default", "stop"},
			start:    []string{"start Default", "ready --profile Default"},
			homeLine: "HOME own:OWN: setup, then start, pair, seed, stop, then the row: start",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var row Row
			if err := json.Unmarshal([]byte(fmt.Sprintf(ownRow, tc.seed, tc.text)), &row); err != nil {
				t.Fatal(err)
			}
			tmp := t.TempDir()
			rec := &recorder{}
			e := &engine{
				acts: rec, bin: tmp, out: tmp, m22: tmp, stdout: io.Discard,
				homes: map[string]*home{},
			}
			// The home as ensureHome has it after scratch prepare and setupHome.
			key := homeKey(&row)
			h := &home{key: key, home: filepath.Join(tmp, "home"), root: filepath.Join(tmp, "root")}
			e.homes[key] = h

			if err := e.firstRuns(h, !row.Chrome.seeded(), []string{row.Chrome.Profile}); err != nil {
				t.Fatalf("firstRuns: %v", err)
			}
			if got := rec.take(); !slices.Equal(got, tc.setup) {
				t.Errorf("acts before the row = %q, want %q", got, tc.setup)
			}

			rr := newRowRun(e, &row)
			if err := rr.start(); err != nil {
				t.Fatalf("start of the row: %v", err)
			}
			if got := rec.take(); !slices.Equal(got, tc.start) {
				t.Errorf("acts of the start of the row = %q, want %q", got, tc.start)
			}
			if h.unpaired {
				t.Error("the home is still unpaired after the start of the row")
			}
			if size := fileSize(h.auditFile()); rr.marks.audit != size {
				t.Errorf("the audit mark of the row is %d, want %d: the pairing is in the scope of the row", rr.marks.audit, size)
			}

			if err := rr.startChrome(); err != nil {
				t.Fatalf("a later start in the row: %v", err)
			}
			if got, want := rec.take(), []string{"start Default", "ready --profile Default"}; !slices.Equal(got, want) {
				t.Errorf("acts of a later start in the row = %q, want %q", got, want)
			}

			var dry bytes.Buffer
			if err := printDryRow(&row, &dry); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(strings.Split(dry.String(), "\n"), tc.homeLine) {
				t.Errorf("the dry run has no line %q:\n%s", tc.homeLine, dry.String())
			}
		})
	}
}
