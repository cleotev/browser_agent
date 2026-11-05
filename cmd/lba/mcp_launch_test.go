package main

import (
	"fmt"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/cleotev/browser_agent/internal/proto"
	"github.com/cleotev/browser_agent/test/fakechrome"
)

// These tests run a real exec of the fake Chrome from the real lba mcp, at real
// timings. No hello comes, so a call stays open for the 15 seconds of the window.
// The no_wait step and the wait_file step let the stop follow the exec, so the tests
// do not wait out the window. Each root holds the fake, so browser_launch can only
// reach the fake. Keep every call here on startProbe or startProbeCmd.

// oneProfile is Chrome's profile data with one profile.
const oneProfile = `{"profile":{"last_used":"Default","info_cache":{"Default":{"name":"Home"}}}}`

// launchRoot makes a test root with Local State and a fake Chrome that stays
// running. The cleanup of the fake comes first, so it stops the fake before the root
// goes.
func launchRoot(t *testing.T) string {
	t.Helper()
	root := newRoot(t)
	writeLocalState(t, root)
	fakechrome.Write(t, chromePath(root), fakechrome.Hold)
	return root
}

// chromePath returns the path of the fake under root.
func chromePath(root string) string { return filepath.Join(root, "bin", "chrome") }

// writeLocalState writes Chrome's profile data under root.
func writeLocalState(t *testing.T, root string) {
	t.Helper()
	writeFile(t, filepath.Join(root, "chrome", "Local State"), oneProfile, 0o600)
}

// launchList leaves one browser_launch open, and pauses until file exists.
func launchList(file string) string {
	return listOf(`{"call":"browser_launch","no_wait":true}`, fmt.Sprintf(`{"wait_file":%q}`, file))
}

// waitChrome returns the one run of the fake under root.
func waitChrome(t *testing.T, root string) fakechrome.Run {
	t.Helper()
	dir := filepath.Dir(chromePath(root))
	waitFor(t, probeWait, "a run of the fake", func() bool { return len(fakechrome.Runs(t, dir)) > 0 })
	runs := fakechrome.Runs(t, dir)
	if len(runs) != 1 {
		t.Fatalf("%d runs, want 1: %+v", len(runs), runs)
	}
	if want := []string{"--profile-directory=Default"}; !slices.Equal(runs[0].Args, want) {
		t.Errorf("args %q, want %q", runs[0].Args, want)
	}
	return runs[0]
}

// wantDetached fails unless the fake runs, and leads its own process group, so a
// signal to the group of lba cannot reach it.
func wantDetached(t *testing.T, run fakechrome.Run) {
	t.Helper()
	if err := syscall.Kill(run.PID, 0); err != nil {
		t.Errorf("pid %d: %v", run.PID, err)
	}
	pgid, err := syscall.Getpgid(run.PID)
	if err != nil {
		t.Fatalf("pid %d: %v", run.PID, err)
	}
	if pgid != run.PID {
		t.Errorf("process group %d, want %d", pgid, run.PID)
	}
}

// TestLaunchSurvivesStdinClose ends lba the normal way with the call in its window.
func TestLaunchSurvivesStdinClose(t *testing.T) {
	root := launchRoot(t)
	file := filepath.Join(root, "resume")
	p := startProbe(t, root, launchList(file), "--close-stdin-after", "2")
	run := waitChrome(t, root)
	resume(t, file)
	_, end := p.finish()
	if end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end = %+v, stderr %q", end, p.stderr.String())
	}
	if p.stderr.Len() != 0 { // The wait for Chrome is not a worker of the daemon.
		t.Errorf("stderr = %q, want empty", p.stderr.String())
	}
	wantDetached(t, run)
}

// TestLaunchSurvivesKill ends lba with SIGKILL, so no exit work runs.
func TestLaunchSurvivesKill(t *testing.T) {
	root := launchRoot(t)
	file := filepath.Join(root, "resume")
	p := startProbe(t, root, launchList(file), "--kill-after", "2")
	run := waitChrome(t, root)
	resume(t, file)
	if _, end := p.finish(); end.Signal != "killed" {
		t.Errorf("end = %+v, want killed", end)
	}
	wantDetached(t, run)
}

// TestLaunchChildUmaskAndHome starts lba under a umask and a false HOME. The child
// gets the umask from before the daemon, and the home of the user. The umask is 027
// because the daemon sets 0177 for a moment, and the default 022 proves nothing.
func TestLaunchChildUmaskAndHome(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	root := launchRoot(t)
	file := filepath.Join(root, "resume")
	env := []string{"HOME=" + filepath.Join(root, "fake")}
	flags := []string{"--close-stdin-after", "2"}
	p := startProbeCmd(t, root, launchList(file), env, flags,
		"/bin/sh", "-c", `umask 027; exec "$@"`, "sh", lbaBin(t), "mcp")
	run := waitChrome(t, root)
	resume(t, file)
	if _, end := p.finish(); end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end = %+v, stderr %q", end, p.stderr.String())
	}
	if run.Umask != 0o027 {
		t.Errorf("umask %#o, want 027", run.Umask)
	}
	if run.Home != u.HomeDir {
		t.Errorf("HOME %q, want %q", run.Home, u.HomeDir)
	}
}

// TestLaunchNoFakeIsLaunchFailed has a root with no fake, so exec fails. The log
// names the path, and it shows that the lbatest binary stays in the root.
func TestLaunchNoFakeIsLaunchFailed(t *testing.T) {
	root := newRoot(t)
	writeLocalState(t, root)
	p := startProbe(t, root, listOf(`{"call":"browser_launch","args":{"profile":"Default"}}`))
	lines, end := p.finish()
	if end.ExitCode != 0 || end.Signal != "" {
		t.Errorf("end = %+v, stderr %q", end, p.stderr.String())
	}
	block := lines.wantCode(t, 1, proto.CodeLaunchFailed)
	if want := "Ask the user to check that Google Chrome is installed."; block["fix"] != want {
		t.Errorf("fix = %v, want %q", block["fix"], want)
	}
	if !strings.Contains(p.stderr.String(), chromePath(root)) {
		t.Errorf("stderr = %q, want the path under the root", p.stderr.String())
	}
}
