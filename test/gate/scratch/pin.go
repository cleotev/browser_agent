//go:build lbatest

package scratch

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/cleotev/browser_agent/internal/proto"
)

// PinExtension pins the toolbar button of the extension id in the Preferences of one
// profile of a scratch home, because a manifest with "action": {} can leave it in the
// Extensions menu. It is cc1_pin of test/acceptance/m1_chrome.sh, and the two runners
// gaterun and clientrun call it. Chrome must be stopped.
func PinExtension(home, profile, id string) error {
	return editPrefs(home, profile, func(prefs map[string]any) bool {
		extensions, ok := prefs["extensions"].(map[string]any)
		if !ok {
			extensions = map[string]any{}
			prefs["extensions"] = extensions
		}
		pinned, _ := extensions["pinned_extensions"].([]any)
		if slices.Contains(pinned, any(id)) {
			return false
		}
		extensions["pinned_extensions"] = append(pinned, id)
		return true
	})
}

// HideSavedTabGroups sets bookmark_bar.show_tab_groups to false in the Preferences of
// one profile of a scratch home. Chrome 158 keeps the tab group of a client that ended
// as a closed saved group when Chrome stops, and shows it as a button in the bookmarks
// bar of the next start (the trial of #352, ruling R8). clientrun calls it, so the
// window of a later run has no button of an earlier group. Chrome must be stopped.
func HideSavedTabGroups(home, profile string) error {
	return editPrefs(home, profile, func(prefs map[string]any) bool {
		bar, ok := prefs["bookmark_bar"].(map[string]any)
		if !ok {
			bar = map[string]any{}
			prefs["bookmark_bar"] = bar
		}
		if bar["show_tab_groups"] == false {
			return false
		}
		bar["show_tab_groups"] = false
		return true
	})
}

// editPrefs reads the Preferences of one profile of a marked scratch home, lets edit
// change them, and writes them when edit reports a change. It refuses any home but a
// marked scratch home, before it reads or writes a file there.
func editPrefs(home, profile string, edit func(map[string]any) bool) error {
	if err := CheckHome(home); err != nil {
		return err
	}
	if err := checkProfile(profile); err != nil {
		return err
	}
	l := Layout{Home: home}
	if !isMarked(l.homeMarker()) {
		return fmt.Errorf("%s has no scratch marker", home)
	}
	path := filepath.Join(l.Data(), profile, "Preferences")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("no file %s", path)
	}
	prefs, err := decodePrefs(data)
	if err != nil {
		return fmt.Errorf("%s is no JSON object", path)
	}
	if !edit(prefs) {
		return nil
	}
	data, err = proto.EncodeValue(prefs) // It keeps &, <, and > as Chrome wrote them.
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
