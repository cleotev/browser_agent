package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The proof of "no network connection of its own" for the program, by its source (spec
// 17.6, S18 and "No connection of its own"; #493). The tests read the code of LBA under
// cmd/ and internal/. They do not read the code of a linked module: the MCP SDK links
// net/http, and LBA runs it on stdio only. The gate row A14-sandbox covers the program at
// run time.
//
// No test here calls needTool: a skip would let a network import pass unseen. go test
// puts the go command of its own toolchain first on the PATH.

// minPackages is the floor of the package count of go list. The list has 17 packages on
// 2026-12-07. An empty or a short list is a wrong pattern, and it must not pass.
const minPackages = 10

// bannedImport reports whether a package of LBA must not import the path. net/smtp and
// net/rpc dial through a Dial of their own, which the socket scan does not read.
func bannedImport(path string) bool {
	for _, banned := range []string{"crypto/tls", "net/http", "net/smtp", "net/rpc"} {
		if path == banned || strings.HasPrefix(path, banned+"/") {
			return true
		}
	}
	return false
}

// TestNoNetworkImports reads the imports of each package of LBA, with no tag and with
// the tag lbatest. .Imports holds the imports of the files that are no tests, so a test
// file can import what it needs.
func TestNoNetworkImports(t *testing.T) {
	const format = `{{.ImportPath}} {{join .Imports " "}}`
	for _, tc := range []struct {
		name string
		tags []string
	}{
		{"no tag", nil},
		{"lbatest", []string{"-tags", "lbatest"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"list"}, tc.tags...)
			args = append(args, "-f", format, "./cmd/...", "./internal/...")
			packages := 0
			for line := range strings.Lines(runInRoot(t, "go", args...)) {
				fields := strings.Fields(line)
				if len(fields) == 0 {
					continue
				}
				packages++
				for _, path := range fields[1:] {
					if bannedImport(path) {
						t.Errorf("%s imports %s", fields[0], path)
					}
				}
			}
			if packages < minPackages {
				t.Errorf("go list found %d packages, want %d or more", packages, minPackages)
			}
		})
	}
}

// socketCall finds each name net.Dial* and net.Listen* of the net package, a call or a
// value. Group 2 is the open parenthesis of a call, and group 3 the first argument when
// it is a string literal. A name with no call, as in var dial = net.Dial, is a fault:
// the network of its later call is out of reach of the scan.
var socketCall = regexp.MustCompile(`\bnet\.(Dial\w*|Listen\w*)\b(\(\s*("[^"]*")?)?`)

// socketTypes are the names of socketCall that are no dial and no listen: the type of
// a listen, and the two types that otherSocket finds.
var socketTypes = []string{"Listener", "Dialer", "ListenConfig"}

// otherSocket finds the names that can open a connection with no network name in the
// call, or that look up a host.
var otherSocket = regexp.MustCompile(`\bnet\.(Dialer|ListenConfig|Resolver|DefaultResolver|Lookup\w*|Resolve\w*Addr|FileConn|FileListener|FilePacketConn)\b` +
	`|\b(syscall|unix)\.(Socket|Socketpair|Connect|Bind)\(`)

// socketFinds is what the two patterns found in one text.
type socketFinds struct {
	faults  []string // One entry for each find that is no dial and no listen on "unix".
	dials   int      // The calls net.Dial*.
	listens int      // The calls net.Listen*.
}

// scanSockets reads one Go source text with socketCall and otherSocket. A fault names
// its line, from 1.
func scanSockets(text string) socketFinds {
	var f socketFinds
	line := func(at int) int { return 1 + strings.Count(text[:at], "\n") }
	for _, m := range socketCall.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[2]:m[3]]
		if slices.Contains(socketTypes, name) {
			continue
		}
		if m[4] < 0 {
			f.faults = append(f.faults, fmt.Sprintf("line %d: net.%s as a value with no call, want a call on \"unix\"", line(m[0]), name))
			continue
		}
		if strings.HasPrefix(name, "Dial") {
			f.dials++
		} else {
			f.listens++
		}
		network := "no string literal"
		if m[6] >= 0 {
			network = text[m[6]:m[7]]
		}
		if network != `"unix"` {
			f.faults = append(f.faults, fmt.Sprintf("line %d: net.%s with the network %s, want \"unix\"", line(m[0]), name, network))
		}
	}
	for _, m := range otherSocket.FindAllStringIndex(text, -1) {
		f.faults = append(f.faults, fmt.Sprintf("line %d: %s", line(m[0]), strings.TrimSuffix(text[m[0]:m[1]], "(")))
	}
	return f
}

// productGoFiles returns each .go file under cmd/ and internal/ that is no test file.
func productGoFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// TestSocketsAreUnixOnly: each dial and each listen of the product code is on the
// network "unix". On 2026-12-07 the walk finds one dial, in internal/host/conn.go, and
// one listen, in internal/daemon/socket.go. A walk that finds no dial or no listen read
// a wrong folder, and it must not pass.
func TestSocketsAreUnixOnly(t *testing.T) {
	dials, listens := 0, 0
	for _, path := range productGoFiles(t) {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		f := scanSockets(string(text))
		for _, fault := range f.faults {
			t.Errorf("%s: %s", rel, fault)
		}
		if f.dials > 0 {
			t.Logf("%s: %d dial", rel, f.dials)
		}
		if f.listens > 0 {
			t.Logf("%s: %d listen", rel, f.listens)
		}
		dials += f.dials
		listens += f.listens
	}
	if dials == 0 {
		t.Error("the walk found no dial: the host dials the socket of the daemon")
	}
	if listens == 0 {
		t.Error("the walk found no listen: the daemon listens on its socket")
	}
}

// TestSocketScanCatches holds the two patterns on fixed lines, as "the scanners catch
// each bad form" does for the page scan of the extension.
func TestSocketScanCatches(t *testing.T) {
	for _, line := range []string{
		`net.Dial("tcp", a)`,
		`net.Dial(kind, a)`,
		`net.Listen("tcp4", a)`,
		`net.DialTimeout("udp", a, t)`,
		`net.DialTCP("tcp", nil, a)`,
		`net.ListenUnix("unixgram", a)`,
		`var d net.Dialer`,
		`net.LookupHost(h)`,
		`net.DefaultResolver.LookupHost(ctx, h)`,
		`var dial = net.Dial`,
		`unix.Socket(2, 1, 0)`,
	} {
		if f := scanSockets(line); len(f.faults) == 0 {
			t.Errorf("%s: no fault", line)
		}
	}
	const dial = `var dialSocket = func(path string) (net.Conn, error) { return net.Dial("unix", path) } // replaced in tests`
	const listen = `	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})`
	for _, line := range []string{dial, listen, `var c net.Conn`, `var u *net.UnixConn`, `var ln net.Listener`, `errors.Is(err, net.ErrClosed)`} {
		if f := scanSockets(line); len(f.faults) != 0 {
			t.Errorf("%s: faults %q, want none", line, f.faults)
		}
	}
	if f := scanSockets(dial + "\n" + listen); f.dials != 1 || f.listens != 1 {
		t.Errorf("the two lines of today: %d dials and %d listens, want 1 and 1", f.dials, f.listens)
	}
}
