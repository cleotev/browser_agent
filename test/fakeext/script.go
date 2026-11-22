package fakeext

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
	"time"

	"github.com/cleotev/browser_agent/internal/proto"
)

// launchTool has no handler in the extension, so fakeext never serves it.
const launchTool = "browser_launch"

// Reply is one scripted answer to a tool or a control. The zero Reply is the
// default answer.
type Reply struct {
	Fixture string             `json:"fixture,omitempty"` // Default: the tool name.
	Result  json.RawMessage    `json:"result,omitempty"`  // Full inline result.
	Patch   json.RawMessage    `json:"patch,omitempty"`   // RFC 7386, on a fixture only.
	Error   *proto.Error       `json:"error,omitempty"`
	Page    *proto.FailurePage `json:"page,omitempty"` // The failure page of spec 17.3, with an error only.
	Masked  *bool              `json:"masked,omitempty"`
	CDP     []string           `json:"cdp,omitempty"`
	Delay   string             `json:"delay,omitempty"` // time.ParseDuration.
	Hold    bool               `json:"hold,omitempty"`  // Send no response.
	Events  []json.RawMessage  `json:"events,omitempty"`
}

// Script sets what the fake extension says. A queue of replies is consumed in
// order, and its last entry repeats.
type Script struct {
	BrowserID        string             `json:"browser_id,omitempty"`        // Default: browser_status.json.
	ExtensionVersion string             `json:"extension_version,omitempty"` // Default: browser_status.json.
	ProtocolVersion  int                `json:"protocol_version,omitempty"`  // Default: proto.ProtocolVersion.
	NoHello          bool               `json:"no_hello,omitempty"`
	Tools            map[string][]Reply `json:"tools,omitempty"`
	Controls         map[string][]Reply `json:"controls,omitempty"`
}

// ParseScript reads one script. It refuses unknown keys and anything that fails
// Script.check.
func ParseScript(data []byte) (*Script, error) {
	if t := bytes.TrimSpace(data); len(t) == 0 || t[0] != '{' {
		return nil, errors.New("fakeext: script is not a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s Script
	if err := decodeAll(dec, &s); err != nil {
		return nil, fmt.Errorf("fakeext: script: %w", err)
	}
	if err := s.check(); err != nil {
		return nil, err
	}
	return &s, nil
}

// LoadScript reads the script file at path.
func LoadScript(path string) (*Script, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("fakeext: script: %w", err)
	}
	return ParseScript(data)
}

func (s *Script) check() error {
	if s.ProtocolVersion < 0 {
		return fmt.Errorf("fakeext: script: protocol_version %d is negative", s.ProtocolVersion)
	}
	for name, replies := range s.Tools {
		if err := checkTool(name, replies); err != nil {
			return err
		}
	}
	for name, replies := range s.Controls {
		if err := checkControl(name, replies); err != nil {
			return err
		}
	}
	return nil
}

func checkTool(name string, replies []Reply) error {
	if isLaunch(name) {
		return fmt.Errorf("fakeext: tool %s has no handler in the extension", launchTool)
	}
	if filepath.Base(name) != name {
		return fmt.Errorf("fakeext: tool %q is not a plain name", name) // It can name a fixture.
	}
	for i, r := range replies {
		if err := checkReply(r, false); err != nil {
			return fmt.Errorf("fakeext: tool %s reply %d: %w", name, i, err)
		}
	}
	return nil
}

func checkControl(name string, replies []Reply) error {
	for i, r := range replies {
		if err := checkReply(r, true); err != nil {
			return fmt.Errorf("fakeext: control %s reply %d: %w", name, i, err)
		}
	}
	return nil
}

// checkReply applies the parse rules of one reply. control selects the stricter
// rules for a control: a control has no fixture.
func checkReply(r Reply, control bool) error {
	hasResult, hasError := len(r.Result) > 0, r.Error != nil
	switch {
	case hasResult && hasError:
		return errors.New("result with error")
	case len(r.Patch) > 0 && (hasResult || hasError):
		return errors.New("patch with result or error")
	case r.Fixture != "" && (hasResult || hasError):
		return errors.New("fixture with result or error")
	case r.Hold && (hasResult || hasError):
		return errors.New("hold with result or error")
	case r.Page != nil && !hasError:
		return errors.New("page with no error")
	case control && (r.Page != nil || r.Masked != nil):
		return errors.New("page or masked on a control")
	case control && r.Fixture != "":
		return errors.New("fixture on a control")
	case control && len(r.Patch) > 0:
		return errors.New("patch on a control")
	case isLaunch(r.Fixture):
		return fmt.Errorf("fixture %s is never served", launchTool)
	case r.Fixture != "" && filepath.Base(r.Fixture) != r.Fixture:
		return fmt.Errorf("fixture %q is not a plain name", r.Fixture)
	}
	if hasResult && !isObject(r.Result) {
		return errors.New("result is not a JSON object")
	}
	if len(r.Patch) > 0 && !isObject(r.Patch) {
		return errors.New("patch is not a JSON object")
	}
	if hasError {
		e := r.Error
		if _, err := proto.NewError(e.Code, e.Message, e.Fix, e.Source); err != nil {
			return err
		}
	}
	if r.Delay != "" {
		if d, err := time.ParseDuration(r.Delay); err != nil {
			return err
		} else if d < 0 {
			return fmt.Errorf("delay %s is negative", r.Delay)
		}
	}
	for i, ev := range r.Events {
		if err := checkEvent(ev); err != nil {
			return fmt.Errorf("event %d: %w", i, err)
		}
	}
	return nil
}

func checkEvent(raw json.RawMessage) error {
	var ev struct {
		Name string `json:"name"`
	}
	if !isObject(raw) {
		return errors.New("not a JSON object")
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return err
	}
	if ev.Name == "" {
		return errors.New("no name")
	}
	return nil
}

func isLaunch(name string) bool { return strings.EqualFold(name, launchTool) }

func isObject(raw []byte) bool {
	return json.Valid(raw) && bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{"))
}

// decodeAll decodes one value into v and fails on any data after it.
func decodeAll(dec *json.Decoder, v any) error {
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("data after the JSON value")
	}
	return nil
}

// queues holds the reply queue of each tool or control name.
type queues map[string][]Reply

// set replaces the queue of name. No replies restores the default answer.
func (q queues) set(name string, replies []Reply) {
	q[name] = slices.Clone(replies)
}

// take returns the next reply of name. It returns false if name has no queue.
func (q queues) take(name string) (Reply, bool) {
	s := q[name]
	if len(s) == 0 {
		return Reply{}, false
	}
	if len(s) > 1 {
		q[name] = s[1:]
	}
	return s[0], true
}
