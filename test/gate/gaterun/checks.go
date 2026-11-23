//go:build lbatest

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// This file holds the 14 check forms. A check reads only the lines of its row, but
// audit with pairs: "run" reads the audit logs of the whole run.

// cdpAccepted are the commands that each tool may send: the two of each attach, and
// the focus emulation of a call (spec 18.1, rule 2).
var cdpAccepted = []string{"Page.enable", "Target.setAutoAttach", "Emulation.setFocusEmulationEnabled"}

// expanded puts the values in the place of the references of one check, and runs it.
func expanded[T any](rr *rowRun, form *T, run func(*T) error) error {
	k, err := expandFields(form, rr.sc)
	if err != nil {
		return err
	}
	return run(k)
}

// check runs one check step. n is the number of the step, from 1.
func (rr *rowRun) check(n int, c *CheckStep) error {
	switch c.What {
	case ckAudit:
		return expanded(rr, c.Audit, rr.checkAudit)
	case ckReport:
		return expanded(rr, c.Report, rr.checkReport)
	case ckFile:
		return expanded(rr, c.File, checkFile)
	case ckStored:
		return expanded(rr, c.Stored, rr.checkStored)
	case ckNotification:
		return expanded(rr, c.Notification, rr.checkNotification)
	case ckBadge:
		return expanded(rr, c.Badge, rr.checkBadge)
	case ckAX:
		return expanded(rr, c.AX, func(k *CkAX) error { return rr.checkAX(n, k) })
	case ckNoText:
		return expanded(rr, c.NoText, rr.checkNoText)
	case ckPageOnly:
		return expanded(rr, c.PageOnly, rr.checkPageOnly)
	case ckWithinMS:
		return expanded(rr, c.WithinMS, rr.checkWithin)
	case ckCall:
		return expanded(rr, c.Call, rr.checkCall)
	case ckInitialize:
		return expanded(rr, c.Initialize, rr.checkInitialize)
	case ckCDP:
		return expanded(rr, c.CDP, rr.checkCDP)
	case ckImage:
		return expanded(rr, c.Image, rr.checkImage)
	}
	return fmt.Errorf("unknown check form %q", c.What)
}

// checkAudit wants an audit line of the row that matches, or with absent no such
// line. With pairs it reads the whole run.
func (rr *rowRun) checkAudit(k *CkAudit) error {
	if k.Pairs != "" {
		return rr.checkPairs()
	}
	match, err := matchOf(k.Match)
	if err != nil {
		return err
	}
	lines, err := rr.auditLines()
	if err != nil {
		return err
	}
	for _, line := range lines {
		if subset(match, line.obj) {
			if k.Absent {
				return fmt.Errorf("an audit line has %s: %s", k.Match, clip(line.raw, 300))
			}
			return nil
		}
	}
	if k.Absent {
		return nil
	}
	return fmt.Errorf("no audit line with %s in %d lines of the row", k.Match, len(lines))
}

// checkPairs reads the audit logs of the whole run: of each home that still exists,
// and the copies of the homes that are gone. Each start id has one end line with the
// same id, and no end line has no start line. It is rowT10 of M2.1.
func (rr *rowRun) checkPairs() error {
	e := rr.e
	files := append([]string{}, e.audits...)
	for _, h := range e.homes {
		if !h.gone {
			files = append(files, h.auditFile())
		}
	}
	// Two homes can use one id, so the file is a part of the key. The path of a file
	// can have a space, so the key is no joined text.
	type callKey struct{ file, id string }
	starts, ends := map[callKey]int{}, map[callKey]int{}
	total := 0
	for _, file := range files {
		lines, err := auditLines(file, 0)
		if err != nil {
			return err
		}
		for _, line := range lines {
			id, _ := line.obj["id"].(string)
			key := callKey{file, id}
			switch line.obj["event"] {
			case "start":
				starts[key]++
				total++
			case "end":
				ends[key]++
			}
		}
	}
	var faults []string
	for key, n := range starts {
		switch {
		case n != 1:
			faults = append(faults, fmt.Sprintf("%d start lines with the id %s", n, key.id))
		case ends[key] != 1:
			faults = append(faults, fmt.Sprintf("%d end lines for the start %s", ends[key], key.id))
		}
	}
	for key := range ends {
		if starts[key] == 0 {
			faults = append(faults, "an end line with no start line: "+key.id)
		}
	}
	if len(faults) > 0 {
		return fmt.Errorf("%d faults in %d calls of the run: %s", len(faults), total, clip(strings.Join(faults, "; "), 400))
	}
	if total == 0 {
		return errors.New("the audit logs of the run have no start line")
	}
	return nil
}

// checkReport counts the lines of the server log of the row that match. With no
// count, one line or more passes.
func (rr *rowRun) checkReport(k *CkReport) error {
	match, err := matchOf(k.Match)
	if err != nil {
		return err
	}
	lines, err := rr.serverLines()
	if err != nil {
		return err
	}
	count := 0
	for _, line := range lines {
		if reportMatch(line, match) {
			count++
		}
	}
	switch {
	case k.Count == nil && count == 0:
		return fmt.Errorf("no report line with %s", k.Match)
	case k.Count != nil && count != *k.Count:
		return fmt.Errorf("%d report lines with %s, want %d", count, k.Match, *k.Count)
	}
	return nil
}

// checkFile wants a file at a path or a glob, or no file there.
func checkFile(k *CkFile) error {
	found, err := filepath.Glob(k.Path)
	if err != nil {
		return fmt.Errorf("the path %s is a bad pattern", k.Path)
	}
	switch {
	case k.State == "present" && len(found) == 0:
		return fmt.Errorf("no file %s", k.Path)
	case k.State == "absent" && len(found) > 0:
		return fmt.Errorf("the file %s is there", found[0])
	}
	return nil
}

// lastTap returns the last tap line of the row that the pick takes.
func (rr *rowRun) lastTap(take func(map[string]any) bool) (map[string]any, error) {
	lines, err := rr.tapLines()
	if err != nil {
		return nil, err
	}
	var last map[string]any
	for _, line := range lines {
		if take(line) {
			last = line
		}
	}
	return last, nil
}

// checkStored reads the last stored line of the tap for one area and one key.
func (rr *rowRun) checkStored(k *CkStored) error {
	line, err := rr.lastTap(func(t map[string]any) bool {
		return t["kind"] == "stored" && t["area"] == k.Area && t["key"] == k.Key
	})
	if err != nil {
		return err
	}
	what := k.Area + " " + k.Key
	switch {
	case line == nil:
		return fmt.Errorf("the tap has no stored line for %s", what)
	case line["clipped"] != nil:
		return fmt.Errorf("the value of %s is over the limit of the tap, so the line has only a part of it", what)
	}
	value, has := line["value"] // A line with gone has no value.
	if len(k.Has) > 0 {
		var want any
		if err := json.Unmarshal(k.Has, &want); err != nil {
			return fmt.Errorf("has: %w", err)
		}
		if !has {
			return fmt.Errorf("the key %s is gone", what)
		}
		if where, ok := firstMiss(want, value, ""); !ok {
			return fmt.Errorf("the value of %s does not have %s: %s", what, where, clip(textOf(value), 300))
		}
	}
	for _, path := range k.Lacks {
		if _, ok := pick(value, path); has && ok {
			return fmt.Errorf("the value of %s has %s, which it must lack", what, path)
		}
	}
	return nil
}

// checkNotification reads the last notify_ids line of the tap, and counts the ids
// that equal id or start with it. With a title, the last notify_create line of each
// such id has that title. The id list of Chrome holds no title.
func (rr *rowRun) checkNotification(k *CkNotification) error {
	lines, err := rr.tapLines()
	if err != nil {
		return err
	}
	var last map[string]any
	titles := map[string]string{}
	for _, line := range lines {
		switch line["kind"] {
		case "notify_ids":
			last = line
		case "notify_create":
			id, _ := line["id"].(string)
			titles[id] = textOf(line["title"])
		}
	}
	if last == nil {
		return errors.New("the tap has no notify_ids line")
	}
	ids, ok := last["ids"].([]any)
	if !ok {
		// The read of the id list failed in the worker: n=failed, and no ids.
		return fmt.Errorf("the last notify_ids line has no id list: n=%s", textOf(last["n"]))
	}
	var found []string
	for _, v := range ids {
		if id, ok := v.(string); ok && strings.HasPrefix(id, k.ID) {
			found = append(found, id)
		}
	}
	switch {
	case k.Count == nil && len(found) == 0:
		return fmt.Errorf("no notification with the id %s in %s", k.ID, textOf(last["ids"]))
	case k.Count != nil && len(found) != *k.Count:
		return fmt.Errorf("%d notifications with the id %s in %s, want %d", len(found), k.ID, textOf(last["ids"]), *k.Count)
	}
	if k.Title == "" {
		return nil
	}
	for _, id := range found {
		title, ok := titles[id]
		switch {
		case !ok:
			return fmt.Errorf("the tap has no notify_create line for %s", id)
		case title != k.Title:
			return fmt.Errorf("the notification %s has the title %q, want %q", id, title, k.Title)
		}
	}
	return nil
}

// checkBadge reads the text of the last badge line of the tap. The tap writes none
// for an empty badge.
func (rr *rowRun) checkBadge(k *CkBadge) error {
	line, err := rr.lastTap(func(t map[string]any) bool { return t["kind"] == "badge" })
	if err != nil {
		return err
	}
	if line == nil {
		return errors.New("the tap has no badge line")
	}
	want := k.Text
	if want == "" {
		want = "none"
	}
	if got := textOf(line["text"]); got != want {
		return fmt.Errorf("the badge text is %q, want %q", got, want)
	}
	return nil
}

// checkAX reads the texts of one scope of the window. The list goes to step-<n>.ax.
func (rr *rowRun) checkAX(n int, k *CkAX) error {
	u, err := rr.needUI()
	if err != nil {
		return err
	}
	rows, out, err := u.dump()
	file := fmt.Sprintf("step-%02d.ax", n)
	rr.keep(file, []byte(out))
	if err != nil {
		return err
	}
	texts, ok := scopeTexts(rows, k.In)
	switch {
	case k.Contains != "" && !ok:
		return fmt.Errorf("the window has no %s, see %s", k.In, file)
	case k.Contains != "" && !hasText(texts, k.Contains):
		return fmt.Errorf("no text %q in %s, see %s", k.Contains, k.In, file)
	case k.Lacks != "" && hasText(texts, k.Lacks):
		return fmt.Errorf("the text %q is in %s, see %s", k.Lacks, k.In, file)
	}
	return nil
}

// checkNoText wants a text in none of the places.
func (rr *rowRun) checkNoText(k *CkNoText) error {
	for _, in := range k.In {
		switch in {
		case "results":
			for _, raw := range rr.inits {
				if strings.Contains(string(raw), k.Text) || inJSON(raw, k.Text) {
					return errors.New("the text is in an initialize result")
				}
			}
			for _, c := range rr.sent {
				if !c.isDone() {
					continue
				}
				if strings.Contains(string(c.raw), k.Text) || strings.Contains(c.text, k.Text) ||
					inJSON(c.raw, k.Text) || inValue(c.block, k.Text) {
					return fmt.Errorf("the text is in the result of step %d (%s)", c.stepN, c.tool)
				}
			}
		case "audit":
			lines, err := rr.auditLines()
			if err != nil {
				return err
			}
			for _, line := range lines {
				if strings.Contains(line.raw, k.Text) || inValue(line.obj, k.Text) {
					return fmt.Errorf("the text is in an audit line: %s", clip(line.raw, 200))
				}
			}
		case "panel":
			u, err := rr.needUI()
			if err != nil {
				return err
			}
			rows, _, err := u.dump()
			if err != nil {
				return err
			}
			texts, ok := scopeTexts(rows, "panel")
			if !ok {
				return errors.New("the window has no panel, so the check read nothing")
			}
			if hasText(texts, k.Text) {
				return errors.New("the text is in the panel")
			}
		case "stored":
			lines, err := rr.serverLines()
			if err != nil {
				return err
			}
			if _, err := tapLines(lines); err != nil {
				return err
			}
			for _, line := range lines {
				if line.Tap == nil || line.Tap["kind"] != "stored" {
					continue
				}
				path, err := url.PathUnescape(line.Path)
				if err != nil {
					path = line.Path
				}
				if strings.Contains(path, k.Text) || inValue(line.Tap["value"], k.Text) {
					return fmt.Errorf("the text is in the stored value of %s", textOf(line.Tap["key"]))
				}
				// The tap cut this value, and the text can lie in the part that is
				// gone. A check that read only a part must not pass.
				if line.Tap["clipped"] != nil {
					return fmt.Errorf("the stored value of %s is over the limit of the tap, so the check read only a part of it", textOf(line.Tap["key"]))
				}
			}
		}
	}
	return nil
}

// checkPageOnly wants a text in a saved result, with each place of it under a key
// page.
func (rr *rowRun) checkPageOnly(k *CkPageOnly) error {
	c := rr.calls[k.In]
	switch {
	case c == nil || !c.isDone() || c.gone:
		return fmt.Errorf("the call %s has no reply", k.In)
	case c.block == nil:
		return fmt.Errorf("the text block of the call %s is no JSON", k.In)
	}
	inside, outside := 0, 0
	textPlaces(c.block, k.Text, false, func(underPage bool) {
		if underPage {
			inside++
		} else {
			outside++
		}
	})
	switch {
	case outside > 0:
		return fmt.Errorf("the text is %d times in the result of %s outside a page block", outside, k.In)
	case inside == 0:
		return fmt.Errorf("the text is not in the result of %s", k.In)
	}
	return nil
}

// checkWithin compares two saved times in epoch milliseconds: to is at most ms after
// from, and not before it.
func (rr *rowRun) checkWithin(k *CkWithin) error {
	from, okFrom := asNumber(rr.sc.vals[k.From])
	to, okTo := asNumber(rr.sc.vals[k.To])
	switch {
	case !okFrom:
		return fmt.Errorf("%s is no number: %s", k.From, textOf(rr.sc.vals[k.From]))
	case !okTo:
		return fmt.Errorf("%s is no number: %s", k.To, textOf(rr.sc.vals[k.To]))
	}
	switch diff := to - from; {
	case diff < 0:
		return fmt.Errorf("%s is %.0f ms before %s", k.To, -diff, k.From)
	case diff > float64(k.MS):
		return fmt.Errorf("%s is %.0f ms after %s, want at most %d", k.To, diff, k.From, k.MS)
	}
	return nil
}

// checkCall reads the state of a call: open with no reply yet, or done.
func (rr *rowRun) checkCall(k *CkCall) error {
	c := rr.calls[k.As]
	if c == nil {
		return fmt.Errorf("no call %s", k.As)
	}
	switch {
	case k.State == "open" && c.isDone():
		return fmt.Errorf("the call %s is done, want open: %s", k.As, clip(c.text, 200))
	case k.State == "done" && (!c.isDone() || c.gone):
		return fmt.Errorf("the call %s has no reply, want done", k.As)
	}
	return nil
}

// checkInitialize compares the initialize result of a client.
func (rr *rowRun) checkInitialize(k *CkInitialize) error {
	d := rr.daemons[k.Client]
	if d == nil {
		return fmt.Errorf("no daemon of the client %s", k.Client)
	}
	var want, got any
	if err := json.Unmarshal(k.Has, &want); err != nil {
		return fmt.Errorf("has: %w", err)
	}
	if err := json.Unmarshal(d.initResult, &got); err != nil {
		return fmt.Errorf("the initialize result of %s is no JSON", k.Client)
	}
	if where, ok := firstMiss(want, got, ""); !ok {
		return fmt.Errorf("the initialize result of %s does not have %s", k.Client, where)
	}
	return nil
}

// checkCDP is the check of t20Reasons of M2.1, with the lists as data. For each end
// line of the row, the key is the tool, or for act the action from the start line
// with the same id. Each command of the line is in the list of that key or is one of
// the three accepted commands. Any other .enable fails. Each entry of cover has an
// end line.
func (rr *rowRun) checkCDP(k *CkCDP) error {
	lines, err := rr.auditLines()
	if err != nil {
		return err
	}
	actions := map[string]string{}
	for _, line := range lines {
		if line.obj["event"] == "start" {
			id, _ := line.obj["id"].(string)
			action, _ := pick(line.obj, "args.action")
			actions[id], _ = action.(string)
		}
	}
	seen := map[string]bool{}
	var faults []string
	for _, line := range lines {
		if line.obj["event"] != "end" {
			continue
		}
		id, _ := line.obj["id"].(string)
		key, _ := line.obj["tool"].(string)
		if key == "act" {
			key += " " + actions[id]
		}
		seen[key] = true
		allowed, known := k.Lists[key]
		if !known {
			faults = append(faults, "no command list for "+key)
			continue
		}
		commands, _ := line.obj["cdp"].([]any)
		for _, v := range commands {
			cmd, _ := v.(string)
			switch {
			case contains(cdpAccepted, cmd):
			case strings.HasSuffix(cmd, ".enable"):
				faults = append(faults, fmt.Sprintf("%s sent %s", key, cmd))
			case !contains(allowed, cmd):
				faults = append(faults, fmt.Sprintf("%s sent %s, which is not in its list", key, cmd))
			}
		}
	}
	for _, key := range k.Cover {
		if !seen[key] {
			faults = append(faults, "no end line of "+key)
		}
	}
	if len(faults) > 0 {
		return errors.New(clip(strings.Join(faults, "; "), 400))
	}
	return nil
}

// checkImage takes one image of a window of the scratch Chrome, and adds its line to
// images.md. The check passes when the image is written. The verdict on the image is
// the work of gate step IMG.
func (rr *rowRun) checkImage(k *CkImage) error {
	u, err := rr.needUI()
	if err != nil {
		return err
	}
	file := filepath.Join(rr.dir, k.Name+".png")
	if _, err := u.must("shot", file); err != nil {
		return err
	}
	if info, err := os.Stat(file); err != nil || info.Size() == 0 {
		return fmt.Errorf("the image %s.png is empty", k.Name)
	}
	return rr.e.imageLine(rr.row.ID, k.Name, file, k.Question)
}
