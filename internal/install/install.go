// Package install writes, reads, and removes the native messaging registration file. The
// file tells Chrome which executable to start for the host name and which extension
// may connect (spec 17.1). The caller gives the folder and the executable path, so
// this package reads no environment variable and finds no real folder.
//
// A write is a temporary file and a rename. Chrome reads the file on demand, so it
// sees the old file or the new file, never a part of one.
package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// HostName is the native messaging host name that the extension connects to.
	HostName = "lba.host"

	// ExtensionID comes from the key in extension/manifest.json, not from the folder
	// of the extension. docs/DEV_SETUP.md records it, and a test ties the two.
	ExtensionID = "agmbedgicndepfbaimjnlidgbflgijio"

	// OriginPrefix starts every extension origin. Chrome gives the origin as the
	// first argument when it starts the host.
	OriginPrefix = "chrome-extension://"

	// Origin is the one value of allowed_origins. Chrome permits no wildcard there.
	// The trailing slash follows the example in the Chrome docs, and Chrome gives the
	// origin to the host in this form, so AllowedOrigin needs the slash.
	Origin = OriginPrefix + ExtensionID + "/"
)

// AllowedOrigin reports whether arg, the first argument of a host start, is the origin
// of the LBA extension. Chrome gives the origin of the extension that asked for the
// host, with the slash at its end, as its only argument (row K13 of
// test/investigate/m5/records-m5.md, Chrome 158). So only that form passes.
func AllowedOrigin(arg string) bool { return arg == Origin }

const description = "Local Browser Agent native host"

// manifest is the registration file. Chrome requires all five fields.
type manifest struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Path           string   `json:"path"`
	Type           string   `json:"type"`
	AllowedOrigins []string `json:"allowed_origins"`
}

// File returns the path of the registration file in dir. Chrome requires the name
// <host name>.json.
func File(dir string) string { return filepath.Join(dir, HostName+".json") }

// Registration is what a registration file holds.
type Registration struct {
	Path           string
	AllowedOrigins []string
}

// Read reads the registration file of dir. A missing file returns an error that wraps
// fs.ErrNotExist. A file that is not the JSON of a registration returns another
// error: Chrome needs the name HostName, the type stdio, and an absolute path.
func Read(dir string) (Registration, error) {
	path := File(dir)
	data, err := os.ReadFile(path)
	if err != nil {
		return Registration{}, fmt.Errorf("install: read %q: %w", path, err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Registration{}, fmt.Errorf("install: %q is not a registration file: %v", path, err)
	}
	if m.Name != HostName || m.Type != "stdio" || !filepath.IsAbs(m.Path) {
		return Registration{}, fmt.Errorf("install: %q is not a registration file of %s", path, HostName)
	}
	return Registration{Path: m.Path, AllowedOrigins: m.AllowedOrigins}, nil
}

// Register writes the registration file in dir, with exe as the path that Chrome
// runs. Chrome requires an absolute path, so a relative or empty exe is an error
// and nothing is written. Register writes exe as it is. It does not resolve a
// symbolic link, because a stable link must not turn into a versioned path. It does
// not clean exe, because filepath.Clean is lexical: through a linked folder,
// link/../lba can then name another file, and Chrome would run that file.
//
// It makes a missing dir with mode 0700 and does not change an existing dir. Any
// failure removes the temporary file and leaves the old file as it is.
func Register(dir, exe string) error {
	if !filepath.IsAbs(exe) {
		return fmt.Errorf("install: path %q is not absolute", exe)
	}
	path := File(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("install: write %q: %w", path, err)
	}
	data, err := json.MarshalIndent(manifest{
		Name:           HostName,
		Description:    description,
		Path:           exe,
		Type:           "stdio",
		AllowedOrigins: []string{Origin},
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("install: encode: %w", err)
	}
	f, err := os.CreateTemp(dir, HostName+"-*.tmp")
	if err != nil {
		return fmt.Errorf("install: write %q: %w", path, err)
	}
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Chmod(0o644) // CreateTemp gives 0600. The file holds no secret.
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
		return fmt.Errorf("install: write %q: %w", path, err)
	}
	return nil
}

// Unregister removes the registration file from dir. It returns true if it removed
// the file. A missing file or folder is not an error, and it returns false.
func Unregister(dir string) (removed bool, err error) {
	path := File(dir)
	err = os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("install: remove %q: %w", path, err)
	}
	return true, nil
}
