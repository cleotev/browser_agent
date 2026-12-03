//go:build lbatest

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// This file writes the records of a run: the folder of each row, the record (M2.2.md
// by default, --record) with one line for each row, and images.md, the input of gate
// step IMG.

const (
	recordHead = "| Date | Chrome | ID | Result | Evidence |\n|---|---|---|---|---|\n"
	imagesHead = "| Step | Row | Image | File | Question |\n|---|---|---|---|---|\n"
	cellMax    = 300 // The characters that a reason keeps in a cell.
)

func (e *engine) recordFile() string { return filepath.Join(e.out, e.o.record) }
func (e *engine) imagesFile() string { return filepath.Join(e.m22, "images.md") }

// scrubCell makes a text fit for one cell of a table: one line, each | as \|, and a
// fixed word in the place of the home path, because the table can get committed.
func scrubCell(text string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		text = strings.ReplaceAll(text, strings.TrimSuffix(home, "/"), "[home]")
	}
	text = cutText(oneLine(text), cellMax)
	return strings.ReplaceAll(text, "|", `\|`)
}

// appendLine adds one line to a file, and writes the head first if the file is new.
func appendLine(file, head, line string) error {
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(file, []byte(head), 0o600); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// rowLine adds one line to the record (M2.2.md by default, --record), as m1_row of
// m1_chrome.sh does. The file is in append mode, so a second run adds lines.
func (e *engine) rowLine(id, result, evidence string) {
	line := fmt.Sprintf("| %s | %s | %s | %s | %s |\n", time.Now().Format("2006-01-02"), e.version, id, result, evidence)
	if err := appendLine(e.recordFile(), recordHead, line); err != nil {
		fmt.Fprintf(e.stdout, "NOTE %s: no line in %s: %v\n", id, e.o.record, err)
	}
}

// imageLine adds one line to images.md. It has the step, the row, the name, the path
// of the image, and the question of the check, and no result of the row. So the
// second subagent of IMG reads each image with the criterion text only.
func (e *engine) imageLine(row, name, file, question string) error {
	line := fmt.Sprintf("| %s | %s | %s | %s | %s |\n", e.o.step, row, name, file, question)
	return appendLine(e.imagesFile(), imagesHead, line)
}

// cleanImages removes the lines of one gate step from images.md, so a new run of that
// step leaves no line of an older run. With only, the ids of --only, it removes only
// the lines of those rows of the step. The other lines stay.
func cleanImages(file, step string, only []string) error {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	drop := func(line string) bool {
		if len(only) == 0 {
			return strings.HasPrefix(line, "| "+step+" |")
		}
		return slices.ContainsFunc(only, func(id string) bool { return strings.HasPrefix(line, "| "+step+" | "+id+" |") })
	}
	var keep []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if !drop(line) {
			keep = append(keep, line)
		}
	}
	return os.WriteFile(file, []byte(strings.Join(keep, "")), 0o600)
}

// verdict writes row.txt: the verdict of the row and the reason.
func (rr *rowRun) verdict(text string) {
	_ = os.WriteFile(filepath.Join(rr.dir, "row.txt"), []byte(rr.row.ID+": "+text+"\n"), 0o600)
}

// keep writes one evidence file of the row. A failed write is only a note in the log.
func (rr *rowRun) keep(name string, data []byte) {
	if err := os.WriteFile(filepath.Join(rr.dir, name), data, 0o600); err != nil {
		rr.e.logf("row %s: no file %s: %v", rr.row.ID, name, err)
	}
}

// keepLogs writes the lines of the row from the audit log and from the server log.
func (rr *rowRun) keepLogs() {
	for name, src := range map[string]struct {
		file string
		from int64
	}{
		"audit.jsonl": {rr.h.auditFile(), rr.marks.audit},
		"server.log":  {rr.serverLog(), rr.marks.server},
	} {
		lines, err := linesFrom(src.file, src.from)
		if err != nil {
			rr.e.logf("row %s: no %s: %v", rr.row.ID, name, err)
			continue
		}
		var data []byte
		for _, line := range lines {
			data = append(append(data, line...), '\n')
		}
		rr.keep(name, data)
	}
}

// keepReplies writes each reply of the row: step-<nn>-<as or tool>.json, or for a
// call of a cleanup step cleanup-<nn>-<as or tool>.json.
func (rr *rowRun) keepReplies() {
	for _, c := range rr.sent {
		if !c.isDone() || c.gone {
			continue
		}
		name := c.as
		if name == "" {
			name = c.tool
		}
		prefix := "step"
		if c.cleanup {
			prefix = "cleanup"
		}
		rr.keep(fmt.Sprintf("%s-%02d-%s.json", prefix, c.stepN, name), append([]byte(c.raw), '\n'))
	}
}

// keepFailure keeps what uidrive sees when the row failed and its Chrome still runs.
// It is best effort.
func (rr *rowRun) keepFailure() {
	if rr.ui == nil || rr.ui.pid == 0 {
		return
	}
	if res, err := rr.ui.run("list"); err == nil {
		rr.keep("fail.ax", []byte(res.out))
	}
	_, _ = rr.ui.run("shot", filepath.Join(rr.dir, "fail.png"))
}
