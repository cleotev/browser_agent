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

// This test is outside rule 4 of spec 10.1, and test/gate/README.md, "Tests", gives
// the reason that rule 7 asks for (#329).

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
	if err := appendLine(h.auditFile(), "", `{"event":"end","client":"gate-pair","tool":"browser_launch"}`+"\n"); err != nil {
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
// its row (rowRun.start) with a recorder in the place of the Chrome acts, then a later
// start in the row (a ui step chrome_start), and the dry run of the row.
func TestOwnHomeChromeStarts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		seed     string // profile_seed
		text     string // The text of the wait step.
		setup    []string
		start    []string
		homeLine string // "": the dry run has no HOME line.
	}{
		{
			name: "no seed", seed: "false", text: "LBA-OWN",
			start:    []string{"start Default", "ready", "pair Default", "ready --profile Default"},
			homeLine: "HOME own:OWN: setup --no-seed, then the row: start, pair",
		},
		{
			name: "no seed, a host of the page server", seed: "false", text: "$base/m2/empty.html",
			start:    []string{"start Default", "ready", "pair Default", "seed Default", "ready --profile Default"},
			homeLine: "HOME own:OWN: setup --no-seed, then the row: start, pair, seed",
		},
		{
			name: "seed", seed: "true", text: "LBA-OWN",
			setup: []string{"start Default", "ready", "pair Default", "seed Default", "stop"},
			start: []string{"start Default", "ready --profile Default"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row, err := decodeRow(json.RawMessage(fmt.Sprintf(ownRow, tc.seed, tc.text)))
			if err == nil {
				err = validateRow(row)
			}
			if err != nil {
				t.Fatal(err)
			}
			tmp := t.TempDir()
			rec := &recorder{}
			e := &engine{
				acts: rec, bin: tmp, out: tmp, m22: tmp, stdout: io.Discard,
				homes: map[string]*home{},
			}
			// The home as ensureHome has it after scratch prepare and setupHome.
			key := homeKey(row)
			h := &home{key: key, home: filepath.Join(tmp, "home"), root: filepath.Join(tmp, "root")}
			e.homes[key] = h

			if err := e.firstRuns(h, !row.Chrome.seeded(), []string{row.Chrome.Profile}); err != nil {
				t.Fatalf("firstRuns: %v", err)
			}
			if got := rec.take(); !slices.Equal(got, tc.setup) {
				t.Errorf("acts before the row = %q, want %q", got, tc.setup)
			}

			rr := newRowRun(e, row)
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
			if err := printDryRow(row, &dry); err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, line := range strings.Split(dry.String(), "\n") {
				if strings.HasPrefix(line, "HOME ") {
					got = line
				}
			}
			if got != tc.homeLine {
				t.Errorf("the HOME line of the dry run = %q, want %q:\n%s", got, tc.homeLine, dry.String())
			}
		})
	}
}
