//go:build lbatest

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// This file reads the served model of a run through a lookup source (#384, H13):
// Hermes with the hosted endpoint logs only the asked model, and the id of each
// answer (id=gen-... on each "API call #<n>:" line of $HERMES_HOME/logs/agent.log).
// The generation record of OpenRouter for that id names the served model. The key
// goes only in the request header: no error text, log, or file of the runner holds
// it.

// The tries of one lookup. The record can come a few seconds after the answer, so a
// lookup tries again after a short wait; all tries end within lookupTotal (< 30 s).
var (
	lookupTries   = 4
	lookupWait    = 2 * time.Second
	lookupTimeout = 5 * time.Second
	lookupTotal   = 25 * time.Second
)

// lookupServed gives the served model of a run from a lookup source: the first id in
// the file of the source in home, then the model of the HTTP reply for it. On a
// failure model is "" and why names the cause, with no key value.
func lookupServed(s *Source, home string) (model, why string) {
	file := filepath.Join(home, s.File)
	id := ""
	for _, line := range readLines(file) {
		if m := s.re.FindStringSubmatch(line); m != nil && m[1] != "" {
			id = m[1]
			break
		}
	}
	if id == "" {
		return "", fmt.Sprintf("no id in %s", s.File)
	}
	key := os.Getenv(s.Lookup.KeyEnv)
	if key == "" {
		return "", fmt.Sprintf("%s is not set", s.Lookup.KeyEnv)
	}
	u := strings.ReplaceAll(s.Lookup.URL, "$id", url.QueryEscape(id))
	ctx, cancel := context.WithTimeout(context.Background(), lookupTotal)
	defer cancel()
	client := &http.Client{Timeout: lookupTimeout}
	for try := 1; ; try++ {
		model, why, again := lookupOnce(ctx, client, u, key, s.Lookup.Model)
		if why == "" {
			return model, ""
		}
		why = fmt.Sprintf("the lookup of %s: %s", id, why)
		if !again || try >= lookupTries {
			return "", why
		}
		select {
		case <-ctx.Done():
			return "", why
		case <-time.After(lookupWait):
		}
	}
}

// lookupOnce makes one request. again is true for a cause that a later try can
// change: no reply, a 404 (the record is not there yet), a 429, a 5xx, or a reply
// with no model.
func lookupOnce(ctx context.Context, client *http.Client, u, key, path string) (model, why string, again bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", "the url is not valid", false
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		// The error of the transport, without the url error around it.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Sprintf("no reply (%v)", err), true
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		c := resp.StatusCode
		return "", fmt.Sprintf("HTTP %d", c), c == http.StatusNotFound || c == http.StatusTooManyRequests || c >= 500
	}
	if err != nil {
		return "", "the reply was cut", true
	}
	var obj any
	if json.Unmarshal(data, &obj) != nil {
		return "", "the reply is no JSON", true
	}
	v, ok := pick(obj, path)
	if !ok || v == nil || textOf(v) == "" {
		return "", fmt.Sprintf("the reply has no %s", path), true
	}
	return textOf(v), "", false
}
