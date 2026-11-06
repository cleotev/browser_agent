package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Step kinds, as printed in the kind field of an output line.
const (
	kindInitialize   = "initialize"
	kindCall         = "call"
	kindMethod       = "method"
	kindNotification = "notification"
	kindRaw          = "raw"
	kindWait         = "wait"
)

// initializeID is the id of the handshake call.
const initializeID = 1

// step is one entry of the call list.
type step struct {
	Call     *string         `json:"call"`
	Method   *string         `json:"method"`
	Raw      *string         `json:"raw"`
	WaitFile *string         `json:"wait_file"`
	Args     json.RawMessage `json:"args"`
	Params   json.RawMessage `json:"params"`
	ID       *int            `json:"id"`
	NoWait   bool            `json:"no_wait"`
	Timeout  string          `json:"timeout"`
	Save     string          `json:"save"`

	n       int // Position in the list, from 1. The handshake is step 0.
	kind    string
	name    string
	timeout time.Duration // 0 means the --call-timeout value.
	status  string        // The final status of a pending step, set before done closes.
}

// awaits reports whether the step wants a reply.
func (s *step) awaits() bool {
	return s.ID != nil
}

// parseList reads and checks a call list and gives each step its number and id.
// handshake means the probe sends initialize, which takes id 1.
func parseList(data []byte, handshake bool) ([]*step, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var steps []*step
	if err := dec.Decode(&steps); err != nil {
		return nil, fmt.Errorf("call list: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("call list: data after the array")
	}
	if steps == nil {
		return nil, errors.New("call list: not an array")
	}
	for i, s := range steps {
		if s == nil {
			return nil, fmt.Errorf("call list: step %d: null", i+1)
		}
		s.n = i + 1
		if err := s.check(); err != nil {
			return nil, fmt.Errorf("call list: step %d: %w", s.n, err)
		}
	}
	if err := assignIDs(steps, handshake); err != nil {
		return nil, err
	}
	return steps, nil
}

// check sets the derived fields and refuses a field that the step kind cannot use.
func (s *step) check() error {
	actions := 0
	for _, present := range []bool{s.Call != nil, s.Method != nil, s.Raw != nil, s.WaitFile != nil} {
		if present {
			actions++
		}
	}
	if actions != 1 {
		return fmt.Errorf("has %d of call, method, raw, wait_file, want exactly one", actions)
	}

	switch {
	case s.Call != nil:
		s.kind, s.name = kindCall, *s.Call
	case s.Method != nil:
		s.kind, s.name = kindMethod, *s.Method
		if strings.HasPrefix(s.name, "notifications/") {
			s.kind = kindNotification
		}
	case s.Raw != nil:
		s.kind = kindRaw
	default:
		s.kind, s.name = kindWait, *s.WaitFile
	}
	if s.kind != kindRaw && s.name == "" {
		return errors.New("empty action value")
	}

	switch {
	case len(s.Args) > 0 && s.kind != kindCall:
		return errors.New("args needs call")
	case len(s.Params) > 0 && s.kind != kindMethod && s.kind != kindNotification:
		return errors.New("params needs method")
	case s.ID != nil && (s.kind == kindWait || s.kind == kindNotification):
		return fmt.Errorf("id does not apply to %s", s.kind)
	case s.Save != "" && s.kind != kindCall && s.kind != kindMethod:
		return errors.New("save needs call or method")
	case strings.ContainsAny(s.Save, ".$"):
		return fmt.Errorf("save name %q has a dot or a dollar", s.Save)
	case s.NoWait && (s.kind == kindWait || s.kind == kindNotification || (s.kind == kindRaw && s.ID == nil)):
		return errors.New("no_wait needs a step that has a reply")
	case s.Timeout != "" && (s.kind == kindNotification || (s.kind == kindRaw && s.ID == nil)):
		return errors.New("timeout needs a step that waits")
	}
	if s.Timeout != "" {
		d, err := time.ParseDuration(s.Timeout)
		if err != nil {
			return fmt.Errorf("timeout: %w", err)
		}
		if d <= 0 {
			return fmt.Errorf("timeout %s is not positive", s.Timeout)
		}
		s.timeout = d
	}
	if s.kind == kindCall && len(s.Args) == 0 {
		s.Args = json.RawMessage("{}")
	}
	return nil
}

// assignIDs refuses a duplicate id and numbers the call and method steps with no
// explicit id, from 2 upward, skipping the explicit ones.
func assignIDs(steps []*step, handshake bool) error {
	used := map[int]bool{}
	if handshake {
		used[initializeID] = true
	}
	for _, s := range steps {
		if s.ID == nil {
			continue
		}
		if used[*s.ID] {
			return fmt.Errorf("call list: step %d: duplicate id %d", s.n, *s.ID)
		}
		used[*s.ID] = true
	}
	next := initializeID + 1
	for _, s := range steps {
		if s.ID != nil || (s.kind != kindCall && s.kind != kindMethod) {
			continue
		}
		for used[next] {
			next++
		}
		s.ID = new(next)
		next++
	}
	return nil
}

// resolve returns raw with each string value that starts with $ replaced. Key
// order and number text stay as written, because #11 sends key-order variants.
// The result is compact.
func resolve(raw json.RawMessage, vars map[string]any) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out bytes.Buffer
	if err := resolveValue(dec, &out, vars); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func resolveValue(dec *json.Decoder, out *bytes.Buffer, vars map[string]any) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case json.Delim:
		object := t == '{'
		out.WriteString(t.String())
		for i := 0; dec.More(); i++ {
			if i > 0 {
				out.WriteByte(',')
			}
			if object {
				key, err := dec.Token()
				if err != nil {
					return err
				}
				if err := writeValue(out, key); err != nil {
					return err
				}
				out.WriteByte(':')
			}
			if err := resolveValue(dec, out, vars); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		out.WriteString(end.(json.Delim).String())
		return nil
	case string:
		value, err := expand(t, vars)
		if err != nil {
			return err
		}
		return writeValue(out, value)
	default:
		return writeValue(out, tok)
	}
}

func writeValue(out *bytes.Buffer, value any) error {
	data, err := encodeJSON(value)
	if err != nil {
		return err
	}
	out.Write(bytes.TrimSuffix(data, []byte("\n")))
	return nil
}

// expand returns the value of a string in a call list. $name.a.0.b walks a saved
// value and keeps its JSON type. $$x is the literal $x.
func expand(text string, vars map[string]any) (any, error) {
	if !strings.HasPrefix(text, "$") {
		return text, nil
	}
	if strings.HasPrefix(text, "$$") {
		return text[1:], nil
	}
	path := strings.Split(text[1:], ".")
	value, ok := vars[path[0]]
	if !ok {
		return nil, fmt.Errorf("%s: no saved value %q", text, path[0])
	}
	for _, segment := range path[1:] {
		switch c := value.(type) {
		case map[string]any:
			if value, ok = c[segment]; !ok {
				return nil, fmt.Errorf("%s: no key %q", text, segment)
			}
		case []any:
			i, err := strconv.Atoi(segment)
			if err != nil || i < 0 || i >= len(c) {
				return nil, fmt.Errorf("%s: no index %q", text, segment)
			}
			value = c[i]
		default:
			return nil, fmt.Errorf("%s: %q is under a scalar", text, segment)
		}
	}
	return value, nil
}

// parseSaved decodes data for later references. It reports false if data is not
// one JSON value, as the text of a plain error is not.
func parseSaved(data []byte) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	return value, true
}

// encodeJSON returns value as one line of JSON with its newline and no HTML
// escapes. A json.RawMessage inside value keeps its key order.
func encodeJSON(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
