//go:build lbatest

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// This test is outside rule 4 of spec 10.1, and test/gate/README.md, "Tests", gives
// the reason that rule 7 asks for (#329, #337).

// recorder stands in for the engine as the chromeActs of a run. It records each act
// and starts nothing. Its pairing writes one audit line, as the daemon of the pairing
// does, so the test can see where the marks of the row are. On a home with the tap it
// also writes the server lines of the tap copy of the extension: the start line when
// the worker loads, in each start, and the two badge lines of the bind prompt in the
// pairing. silent writes no tap line, as a tap that does not run.
type recorder struct {
	acts    []string
	log     string // The server log of the run.
	silent  bool
	seq, ms int
}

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

// tap writes one line of the tap to the server log, as the page server logs the GET
// of gate_tap.js: /gate-tap/<kind>/seq=<n>/ms=<n>/<fields>.
func (r *recorder) tap(h *home, kind string, fields ...string) error {
	if !h.tap || r.silent {
		return nil
	}
	r.seq++
	r.ms++
	path := strings.Join(append([]string{"/gate-tap/" + kind, fmt.Sprintf("seq=%d", r.seq), fmt.Sprintf("ms=%d", r.ms)}, fields...), "/")
	return appendLine(r.log, "", fmt.Sprintf(`{"host":"127.0.0.1:1","path":%q}`+"\n", path))
}

func (r *recorder) startChrome(h *home, profile string, u *ui) error {
	r.seq = 0 // A new worker counts from 1 again.
	if err := r.tap(h, "start"); err != nil {
		return err
	}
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
	for _, text := range []string{"%3F", "none"} {
		if err := r.tap(h, "badge", "text="+text); err != nil {
			return err
		}
	}
	return r.add("pair " + profile)
}

func (r *recorder) seedSites(h *home, profile string, u *ui, errFile string) error {
	return r.add("seed " + profile)
}

func (r *recorder) stopChrome(h *home) error { return r.add("stop") }

// ownRow is a row with a home of its own and the tap, as T18-noseed. The first %s is
// the value of profile_seed, and the second is the text of a wait, which can name a
// host of the page server. Its badge check is step 9 of T18-noseed.
const ownRow = `{"id": "OWN", "step": "g2", "uc": ["UC7"], "title": "A row on a home of its own",
 "chrome": {"profile": "Default", "panel": "closed", "tap": true, "own_home": true, "profile_seed": %s},
 "clients": {}, "files": [],
 "steps": [{"kind": "wait", "for": "text", "in": "chrome", "contains": %q},
   {"kind": "check", "what": "badge", "text": "?"}]}`

// TestOwnHomeChromeStarts runs the setup of an own home (firstRuns) and the start of
// its row (rowRun.start) with a recorder in the place of the Chrome acts, then the
// reads of the tap in the row, a later start in the row (a ui step chrome_start), and
// the dry run of the row.
func TestOwnHomeChromeStarts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		seed     string // profile_seed
		text     string // The text of the wait step.
		silent   bool   // The tap writes no line.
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
		{
			name: "no seed, a silent tap", seed: "false", text: "LBA-OWN", silent: true,
			start:    []string{"start Default", "ready", "pair Default", "ready --profile Default"},
			homeLine: "HOME own:OWN: setup --no-seed, then the row: start, pair",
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
			rec := &recorder{silent: tc.silent}
			e := &engine{
				acts: rec, bin: tmp, out: tmp, m22: tmp, stdout: io.Discard,
				homes: map[string]*home{},
			}
			rec.log = e.serverLog()
			// The home as ensureHome has it after scratch prepare and setupHome.
			key := homeKey(row)
			h := &home{key: key, home: filepath.Join(tmp, "home"), root: filepath.Join(tmp, "root"), tap: row.Chrome.Tap}
			e.homes[key] = h
			// A start line of the tap of an earlier row is in the log, and it must not
			// count for this row.
			if err := appendLine(rec.log, "", `{"host":"127.0.0.1:1","path":"/gate-tap/start/seq=1/ms=0"}`+"\n"); err != nil {
				t.Fatal(err)
			}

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

			// The reads of the tap. The start line of the Chrome of the row counts, also
			// on an unpaired home, where it came before the pairing and so before the
			// marks. The badge lines of the pairing stay outside the row.
			taps, err := rr.tapLines()
			switch {
			case tc.silent:
				if !errors.Is(err, errTapSilent) {
					t.Errorf("the read of a silent tap gave %v, want %v", err, errTapSilent)
				}
			case err != nil:
				t.Errorf("the read of the tap: %v", err)
			default:
				for _, tap := range taps {
					if tap["kind"] == "badge" {
						t.Errorf("the row has the tap line %v of the pairing", tap)
					}
				}
				// The site prompt of the row sets the badge, as before step 9 of
				// T18-noseed, and the check of that step reads it.
				if err := rec.tap(h, "badge", "text=%3F"); err != nil {
					t.Fatal(err)
				}
				if err := rr.check(2, row.Steps[1].Check); err != nil {
					t.Errorf("the badge check of the row: %v", err)
				}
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
