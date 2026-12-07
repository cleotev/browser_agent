//go:build lbatest

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

// TestLookupServed is the one test of the lookup source of the served model (#384,
// step R2 part 3). Spec 10.1, rule 7: the reader sends a key over HTTP, and its
// fail-safe paths (no id, no key, an HTTP error) are conditions that a gate row cannot
// give on demand. It takes the source of served.hosted of the Hermes template, points
// its url at a fake server, and reads an agent.log in the form of fact H12.
func TestLookupServed(t *testing.T) {
	root, err := repo.Root()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "test", "acceptance", "m3", "clients", "hermes", "client.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tpl struct {
		Served map[string][]Source `json:"served"`
	}
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	list := tpl.Served["hosted"]
	if len(list) != 1 || list[0].Lookup == nil {
		t.Fatalf("served.hosted of the Hermes template is no single lookup source: %+v", list)
	}
	src := list[0]
	if !strings.HasPrefix(src.Lookup.URL, "https://openrouter.ai/api/v1/generation?id=$id") {
		t.Fatalf("lookup.url is %q", src.Lookup.URL)
	}

	const key = "test-key-value-0123456789"
	const served = "anthropic/claude-sonnet-5.5-20260928"
	var hits, notReady atomic.Int32
	notReady.Store(1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case r.Header.Get("Authorization") != "Bearer "+key:
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Query().Get("id") != "gen-1796162633-hK3QSBV3TmiI85o6bUhl":
			w.WriteHeader(http.StatusBadRequest)
		case notReady.Add(-1) >= 0:
			w.WriteHeader(http.StatusNotFound) // The record is not there yet.
		default:
			_, _ = w.Write([]byte(`{"data":{"id":"gen-1796162633-hK3QSBV3TmiI85o6bUhl","model":"` + served + `","provider_name":"Claude Platform on AWS"}}`))
		}
	}))
	defer srv.Close()
	list = []Source{src}
	if err := checkSources(list, false, true); err != nil {
		t.Fatal(err)
	}
	if err := checkSources(list, false, false); err == nil {
		t.Fatal("a lookup source passed the check of a request source")
	}
	s := &list[0]
	plain := *s
	plain.Lookup = &Lookup{URL: "http://openrouter.ai/api/v1/generation?id=$id", KeyEnv: s.Lookup.KeyEnv, Model: s.Lookup.Model}
	if err := checkSources([]Source{plain}, false, true); err == nil {
		t.Fatal("a lookup url with no https passed the check")
	}
	// The checked source, with its url on the fake server.
	s.Lookup = &Lookup{URL: srv.URL + "/api/v1/generation?id=$id", KeyEnv: s.Lookup.KeyEnv, Model: s.Lookup.Model}
	oldWait := lookupWait
	lookupWait = 10 * time.Millisecond
	t.Cleanup(func() { lookupWait = oldWait })

	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	log := "2026-12-01 14:03:52,100 INFO agent.conversation_loop: API call #1: model=anthropic/claude-sonnet-5.5 provider=openrouter in=12521 out=62 total=12583 latency=2.6s write=12517 id=gen-1796162633-hK3QSBV3TmiI85o6bUhl upstream=Claude Platform on AWS\n" +
		"2026-12-01 14:03:56,100 INFO agent.conversation_loop: API call #2: model=anthropic/claude-sonnet-5.5 provider=openrouter in=12668 out=74 total=12742 latency=3.4s id=gen-1796162637-IYukBARGhN9nXa4JIF7O upstream=Claude Platform on AWS\n"
	if err := os.WriteFile(filepath.Join(home, s.File), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}

	// No key: no request, and the cause names the variable.
	t.Setenv(s.Lookup.KeyEnv, "")
	if model, why := lookupServed(s, home); model != "" || !strings.Contains(why, s.Lookup.KeyEnv+" is not set") || hits.Load() != 0 {
		t.Fatalf("no key: model %q, why %q, %d requests", model, why, hits.Load())
	}

	// The first id of the log, a 404 first and then the record.
	t.Setenv(s.Lookup.KeyEnv, key)
	if model, why := lookupServed(s, home); model != served || why != "" || hits.Load() != 2 {
		t.Fatalf("the lookup: model %q, why %q, %d requests", model, why, hits.Load())
	}

	// An HTTP error that a try does not change: one request, and no key in the cause.
	t.Setenv(s.Lookup.KeyEnv, "another-key-value-987654")
	hits.Store(0)
	model, why := lookupServed(s, home)
	if model != "" || !strings.Contains(why, "HTTP 401") || strings.Contains(why, "another-key") || hits.Load() != 1 {
		t.Fatalf("HTTP 401: model %q, why %q, %d requests", model, why, hits.Load())
	}
	// The run is void with lookup_failed: no refusal of the endpoint explains the
	// missing answer (#470).
	if res, reason := judge(evidence{hasModel: true, hasServed: true, servedErr: why}, nil); res != resultVoid || reason != voidLookupFailed {
		t.Fatalf("judge with a lookup cause: %s %s", res, reason)
	}

	// No id in the log.
	if err := os.WriteFile(filepath.Join(home, s.File), []byte("API call #1: model=x provider=openrouter\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if model, why := lookupServed(s, home); model != "" || why != "no id in logs/agent.log" {
		t.Fatalf("no id: model %q, why %q", model, why)
	}
}
