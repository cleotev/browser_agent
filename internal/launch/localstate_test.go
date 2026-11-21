package launch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// These tests read temporary files through loadProfiles. No test in this file may
// call ReadProfiles, because it reads the real Local State file.

const twoProfiles = `{
	"browser": {"enabled_labs_experiments": []},
	"profile": {
		"info_cache": {
			"Default": {"name": "Home", "avatar_icon": "x", "is_ephemeral": false},
			"Profile 1": {"name": "Work"}
		},
		"last_used": "Profile 1"
	}
}`

// profilesFrom loads Local State content from a temporary file.
func profilesFrom(t *testing.T, content string) (Profiles, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Local State")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return loadProfiles(path)
}

// mustProfiles is profilesFrom for good content.
func mustProfiles(t *testing.T, content string) Profiles {
	t.Helper()
	p, err := profilesFrom(t, content)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return p
}

func TestLoadProfilesGood(t *testing.T) {
	p := mustProfiles(t, twoProfiles)
	if got, want := p.Directories(), []string{"Default", "Profile 1"}; !slices.Equal(got, want) {
		t.Errorf("directories %q, want %q", got, want)
	}
}

func TestLoadProfilesBad(t *testing.T) {
	tests := []struct{ name, content string }{
		{"empty file", ""},
		{"bad JSON", "{"},
		{"text after JSON", "{} x"},
		{"not an object", "[]"},
		{"no profile", `{"browser": {}}`},
		{"null profile", `{"profile": null}`},
		{"profile wrong type", `{"profile": "x"}`},
		{"no info_cache", `{"profile": {"last_used": "Default"}}`},
		{"null info_cache", `{"profile": {"info_cache": null}}`},
		{"empty info_cache", `{"profile": {"info_cache": {}}}`},
		{"info_cache wrong type", `{"profile": {"info_cache": []}}`},
		{"entry wrong type", `{"profile": {"info_cache": {"Default": 1}}}`},
		{"name wrong type", `{"profile": {"info_cache": {"Default": {"name": 1}}}}`},
		{"last_used wrong type", `{"profile": {"info_cache": {"Default": {}}, "last_used": 1}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := profilesFrom(t, tt.content); !errors.Is(err, ErrLocalState) {
				t.Fatalf("got %v, want ErrLocalState", err)
			}
		})
	}
}

func TestLoadProfilesMissingFile(t *testing.T) {
	if _, err := loadProfiles(filepath.Join(t.TempDir(), "Local State")); !errors.Is(err, ErrLocalState) {
		t.Fatalf("got %v, want ErrLocalState", err)
	}
}

func TestResolve(t *testing.T) {
	const content = `{"profile": {"info_cache": {
		"Default": {"name": "Home"},
		"Profile 1": {"name": "Work"},
		"Profile 2": {"name": "Same"},
		"Profile 3": {"name": "Same"},
		"Profile 4": {"name": "Default"},
		"Profile 5": {},
		"Profile 6": {"name": ""}
	}}}`
	p := mustProfiles(t, content)
	tests := []struct {
		name, value, dir string
		ok               bool
	}{
		{"directory", "Profile 1", "Profile 1", true},
		{"display name", "Work", "Profile 1", true},
		{"directory wins over a name", "Default", "Default", true},
		{"name held twice", "Same", "", false},
		{"unknown", "Nobody", "", false},
		{"case differs", "work", "", false},
		{"empty value and empty names", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if dir, ok := p.Resolve(tt.value); dir != tt.dir || ok != tt.ok {
				t.Errorf("Resolve(%q) = %q, %v, want %q, %v", tt.value, dir, ok, tt.dir, tt.ok)
			}
		})
	}
}

func TestLastUsed(t *testing.T) {
	tests := []struct {
		name, content, dir string
		ok                 bool
	}{
		{"set", twoProfiles, "Profile 1", true},
		{"absent, one entry", `{"profile": {"info_cache": {"Default": {}}}}`, "Default", true},
		{
			"not in info_cache, one entry",
			`{"profile": {"info_cache": {"Default": {}}, "last_used": "Gone"}}`,
			"Default", true,
		},
		{"absent, two entries", `{"profile": {"info_cache": {"Default": {}, "Profile 1": {}}}}`, "", false},
		{
			"not in info_cache, two entries",
			`{"profile": {"info_cache": {"Default": {}, "Profile 1": {}}, "last_used": "Gone"}}`,
			"", false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if dir, ok := mustProfiles(t, tt.content).LastUsed(); dir != tt.dir || ok != tt.ok {
				t.Errorf("got %q, %v, want %q, %v", dir, ok, tt.dir, tt.ok)
			}
		})
	}
}

func TestEntries(t *testing.T) {
	p := mustProfiles(t, `{"profile": {"info_cache": {
		"Profile 2": {"name": "Test"},
		"Default": {"name": "Home"},
		"Profile 1": {}
	}}}`)
	want := []Entry{
		{Directory: "Default", Name: "Home"},
		{Directory: "Profile 1", Name: ""}, // An entry with no name keeps the raw name.
		{Directory: "Profile 2", Name: "Test"},
	}
	if got := p.Entries(); !slices.Equal(got, want) {
		t.Errorf("Entries() = %q, want %q", got, want)
	}
}

func TestLabel(t *testing.T) {
	p := mustProfiles(t, `{"profile": {"info_cache": {"Default": {"name": "Home"}, "Profile 1": {}}}}`)
	for dir, want := range map[string]string{
		"Default":   "Home",
		"Profile 1": "Profile 1", // An entry with no name.
		"Profile 9": "Profile 9", // No entry.
	} {
		if got := p.Label(dir); got != want {
			t.Errorf("Label(%q) = %q, want %q", dir, got, want)
		}
	}
}
