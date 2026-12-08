// Package launch reads Chrome's profile data and starts Chrome (spec 7.6 and 7.7).
// It holds no daemon state. Rule R9 applies: Command is the one place that sets
// the arguments of Chrome.
package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"

	"github.com/cleotev/browser_agent/internal/paths"
)

// ErrLocalState means the Local State file is missing, cannot be read, or has no
// usable profile data. The format is internal to Chrome and can change.
var ErrLocalState = errors.New("launch: bad Chrome profile data")

// Refused reports whether macOS or the file mode refused the read of Local
// State. macOS gives "Operation not permitted" (EPERM) when the app that
// started the client has no Full Disk Access (spec 17.6, S19).
func Refused(err error) bool { return errors.Is(err, fs.ErrPermission) }

// Profiles is the profile data of one read of Local State.
type Profiles struct {
	names    map[string]string // Directory to display name. A name can be empty.
	lastUsed string
}

// ReadProfiles reads Chrome's Local State file. All failures wrap ErrLocalState. A
// failed read of the path or of the file also keeps its cause (%w), so Refused can
// see a refusal. An untagged test must not call it, because it reads the real file.
func ReadProfiles() (Profiles, error) {
	path, err := paths.LocalStatePath()
	if err != nil {
		return Profiles{}, fmt.Errorf("%w: %w", ErrLocalState, err)
	}
	return loadProfiles(path)
}

// loadProfiles reads the file at path. A missing file, an unreadable file, bad
// JSON, a wrong type, no profile key, or no entry in info_cache returns
// ErrLocalState.
func loadProfiles(path string) (Profiles, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Profiles{}, fmt.Errorf("%w: %w", ErrLocalState, err)
	}
	var state struct {
		Profile struct {
			InfoCache map[string]struct {
				Name string `json:"name"`
			} `json:"info_cache"`
			LastUsed string `json:"last_used"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return Profiles{}, fmt.Errorf("%w: %q: %v", ErrLocalState, path, err)
	}
	if len(state.Profile.InfoCache) == 0 {
		return Profiles{}, fmt.Errorf("%w: %q: no profile in info_cache", ErrLocalState, path)
	}
	names := make(map[string]string, len(state.Profile.InfoCache))
	for dir, entry := range state.Profile.InfoCache {
		names[dir] = entry.Name
	}
	return Profiles{names: names, lastUsed: state.Profile.LastUsed}, nil
}

// Resolve returns the directory of value. value is a directory, or a display name
// that exactly one entry holds. A directory wins over a display name.
func (p Profiles) Resolve(value string) (dir string, ok bool) {
	if _, ok := p.names[value]; ok {
		return value, true
	}
	if value == "" {
		return "", false
	}
	for d, name := range p.names {
		if name != value {
			continue
		}
		if ok {
			return "", false
		}
		dir, ok = d, true
	}
	return dir, ok
}

// Label returns the display name of dir, else dir.
func (p Profiles) Label(dir string) string {
	if name := p.names[dir]; name != "" {
		return name
	}
	return dir
}

// LastUsed returns the last directory. If last_used is absent or is not in
// info_cache, it returns the only directory. With two or more, the bool is false.
func (p Profiles) LastUsed() (string, bool) {
	if _, ok := p.names[p.lastUsed]; ok {
		return p.lastUsed, true
	}
	if dirs := p.Directories(); len(dirs) == 1 {
		return dirs[0], true
	}
	return "", false
}

// Directories returns all directories, sorted.
func (p Profiles) Directories() []string {
	return slices.Sorted(maps.Keys(p.names))
}

// Has reports whether dir is a key of info_cache.
func (p Profiles) Has(dir string) bool {
	_, ok := p.names[dir]
	return ok
}

// Entry is one profile of Local State: its directory and its display name. The
// name can be empty.
type Entry struct{ Directory, Name string }

// Entries returns every profile, sorted by directory. Each name is the raw display
// name, with no fallback to the directory (Label has that rule).
func (p Profiles) Entries() []Entry {
	dirs := p.Directories()
	entries := make([]Entry, len(dirs))
	for i, dir := range dirs {
		entries[i] = Entry{Directory: dir, Name: p.names[dir]}
	}
	return entries
}
