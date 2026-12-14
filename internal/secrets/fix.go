package secrets

import (
	"os"
	"path/filepath"
	"strings"
)

// Fix is one auto-fixable formatting change in a secrets file. Before and After
// always mask any secret value as "***" so callers can print suggestions safely.
type Fix struct {
	Line   int
	Reason string
	Before string
	After  string
}

// FixPlan holds the lint issues, suggested masked fixes, remaining manual issues,
// and rewritten file bytes for a secrets file.
type FixPlan struct {
	Issues    []Issue
	Changes   []Fix
	Remaining []Issue
	Fixed     []byte
}

// PlanFixes checks the secrets file of setting with the safety checks of Check and
// returns a FixPlan without modifying the file on disk.
func PlanFixes(setting string) (FixPlan, error) {
	path, err := Path(setting)
	if err != nil {
		return FixPlan{}, err
	}
	data, err := read(path)
	if err != nil {
		return FixPlan{}, err
	}
	return planFixes(data), nil
}

// ApplyFixes checks the secrets file of setting, computes formatting fixes, and
// atomically rewrites the file (preserving mode 0600, BOM, line endings, and
// symlinks) when at least one auto-fixable change exists.
func ApplyFixes(setting string) (FixPlan, error) {
	path, err := Path(setting)
	if err != nil {
		return FixPlan{}, err
	}
	data, err := read(path)
	if err != nil {
		return FixPlan{}, err
	}
	plan := planFixes(data)
	if len(plan.Changes) == 0 {
		return plan, nil
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return FixPlan{}, ErrUnsafe
	}
	if err := writeAtomicPrivate(target, plan.Fixed); err != nil {
		return FixPlan{}, err
	}
	return plan, nil
}

// writeAtomicPrivate writes data to a mode-0600 temporary file beside target, syncs
// it, and atomically renames it over target.
func writeAtomicPrivate(target string, data []byte) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".accounts-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	ok = true
	return nil
}

// planFixes computes all safe formatting fixes for data.
func planFixes(data []byte) FixPlan {
	issues := lint(data)
	hasBOM := strings.HasPrefix(string(data), byteOrderMark)
	text := strings.TrimPrefix(string(data), byteOrderMark)
	rawLines := strings.Split(text, "\n")
	outLines := make([]string, len(rawLines))
	var changes []Fix

	for i, raw := range rawLines {
		lineNum := i + 1
		hasCR := strings.HasSuffix(raw, "\r")
		line := strings.TrimSuffix(raw, "\r")

		fixed, beforeMasked, afterMasked, reason, ok := fixLine(line)
		if ok && fixed != line {
			changes = append(changes, Fix{
				Line:   lineNum,
				Reason: reason,
				Before: beforeMasked,
				After:  afterMasked,
			})
			line = fixed
		}
		if hasCR {
			outLines[i] = line + "\r"
		} else {
			outLines[i] = line
		}
	}

	var fixedBuf strings.Builder
	if hasBOM {
		fixedBuf.WriteString(byteOrderMark)
	}
	fixedBuf.WriteString(strings.Join(outLines, "\n"))
	fixedBytes := []byte(fixedBuf.String())

	return FixPlan{
		Issues:    issues,
		Changes:   changes,
		Remaining: lint(fixedBytes),
		Fixed:     fixedBytes,
	}
}

// fixLine returns a safe automatic rewrite for line, or ok == false if line is
// already valid or cannot be safely auto-fixed.
func fixLine(line string) (fixed, beforeMasked, afterMasked, reason string, ok bool) {
	if line == "" {
		return "", "", "", "", false
	}
	// Already a valid heading or valid entry: leave untouched.
	if strings.HasPrefix(line, sectionPrefix) {
		return "", "", "", "", false
	}
	if _, _, valid := entry(line); valid {
		return "", "", "", "", false
	}

	if f, b, a, r, ok := fixHeadingLine(line); ok {
		return f, b, a, r, true
	}
	return fixEntryLine(line)
}

// fixHeadingLine fixes indented "##" headings and missing spaces after "##"
// (without touching "###" subheadings, which may be intentional notes).
func fixHeadingLine(line string) (fixed, before, after, reason string, ok bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(trimmed, "##") || strings.HasPrefix(trimmed, "###") {
		return "", "", "", "", false
	}
	indented := len(trimmed) != len(line)
	rest := trimmed[2:]
	if rest == "" || trim(rest) == "" {
		return "", "", "", "", false
	}
	if strings.HasPrefix(rest, " ") {
		if !indented {
			return "", "", "", "", false
		}
		fixed = trimmed
		return fixed, line, fixed, "remove leading spaces before heading", true
	}
	fixed = "## " + rest
	if indented {
		return fixed, line, fixed, `remove leading spaces and add space after "##"`, true
	}
	return fixed, line, fixed, `add space after "##"`, true
}

// fixEntryLine fixes malformed entry lines while preserving the exact secret value
// in fixed and masking any secret value as "***" in beforeMasked and afterMasked.
func fixEntryLine(line string) (fixed, beforeMasked, afterMasked, reason string, ok bool) {
	trimmed := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(trimmed)]

	// Identify bullet prefix in trimmed line.
	var origBullet, body string
	switch {
	case strings.HasPrefix(trimmed, "- "):
		origBullet, body = "- ", trimmed[2:]
	case strings.HasPrefix(trimmed, "-**"):
		origBullet, body = "-", trimmed[1:]
	case strings.HasPrefix(trimmed, "* "):
		origBullet, body = "* ", trimmed[2:]
	default:
		return "", "", "", "", false
	}

	// Case 1: bolded key prefix "**..."
	if strings.HasPrefix(body, "**") {
		rest := body[2:]
		// 1a: valid "**Key:** value" (failed only due to indent, "* ", or "-**")
		if rawKey, rawVal, found := strings.Cut(rest, keyEnd); found {
			key := trim(rawKey)
			val := trim(rawVal)
			if key == "" {
				return "", "", "", "", false
			}
			fixed = formatEntry(key, val)
			if fixed == line {
				return "", "", "", "", false
			}
			beforeMasked = indent + origBullet + "**" + rawKey + keyEnd + maskTail(val)
			afterMasked = formatEntry(key, maskVal(val))
			return fixed, beforeMasked, afterMasked, `normalize entry format to "- **Key:** value"`, true
		}

		// 1b: colon outside bold "**Key**: value" or "**Key** : value"
		if rawKey, afterBold, found := strings.Cut(rest, "**"); found {
			key := trim(rawKey)
			afterTrim := strings.TrimLeft(afterBold, " \t")
			if key != "" && strings.HasPrefix(afterTrim, ":") && keyNameRE.MatchString(lowerASCII(key)) {
				val := trim(afterTrim[1:])
				fixed = formatEntry(key, val)
				colonGap := afterBold[:len(afterBold)-len(afterTrim)]
				beforeMasked = indent + origBullet + "**" + rawKey + "**" + colonGap + ":" + maskTail(val)
				afterMasked = formatEntry(key, maskVal(val))
				return fixed, beforeMasked, afterMasked, `move colon inside bold markers: "- **Key:** value"`, true
			}
			// 1c: missing colon "**Key** value"
			val := trim(afterBold)
			if key != "" && val != "" && !strings.Contains(key, ":") && keyNameRE.MatchString(lowerASCII(key)) {
				fixed = formatEntry(key, val)
				beforeMasked = indent + origBullet + "**" + rawKey + "** ***"
				afterMasked = formatEntry(key, "***")
				return fixed, beforeMasked, afterMasked, `add colon inside bold markers: "- **Key:** value"`, true
			}
		}
		return "", "", "", "", false
	}

	// Case 2: unbolded or single-star key ("Key: value", "*Key:* value", "*Key*: value")
	rawKey, rawVal, found := strings.Cut(body, ":")
	if !found {
		return "", "", "", "", false
	}
	cleanKey := rawKey
	cleanVal := rawVal
	origSep := ":"
	if strings.HasPrefix(cleanKey, "*") && strings.HasPrefix(cleanVal, "*") {
		// "*Key:* value"
		cleanKey = strings.TrimPrefix(cleanKey, "*")
		cleanVal = strings.TrimPrefix(cleanVal, "*")
		origSep = ":*"
	} else if strings.HasPrefix(cleanKey, "*") && strings.HasSuffix(cleanKey, "*") {
		// "*Key*: value"
		cleanKey = strings.TrimSuffix(strings.TrimPrefix(cleanKey, "*"), "*")
	}
	key := trim(cleanKey)
	val := trim(cleanVal)
	if key == "" || val == "" || !keyNameRE.MatchString(lowerASCII(key)) {
		return "", "", "", "", false
	}
	fixed = formatEntry(key, val)
	beforeMasked = indent + origBullet + rawKey + origSep + " ***"
	afterMasked = formatEntry(key, "***")
	return fixed, beforeMasked, afterMasked, `bold key and colon: "- **Key:** value"`, true
}

func formatEntry(key, val string) string {
	if val == "" {
		return "- **" + key + ":**"
	}
	return "- **" + key + ":** " + val
}

func maskVal(val string) string {
	if val == "" {
		return ""
	}
	return "***"
}

func maskTail(val string) string {
	if val == "" {
		return ""
	}
	return " ***"
}
