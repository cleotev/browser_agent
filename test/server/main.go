// Command server is the test page server. It serves test/pages on 127.0.0.1 and
// [::1] with one port, so localhost reaches it whichever address the browser tries
// first. It writes one JSON line for each request as the request arrives, so a
// test can read what a browser sent even if the client aborts. The line of a POST
// with a form, and of /upload, comes after its body, because the line holds the form.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	defaultAddr      = "127.0.0.1:8765"
	defaultAddr6     = "[::1]"
	defaultSlowDelay = 2 * time.Second

	maxFormBody      = 4 << 10
	maxUploadBody    = 1 << 20
	maxDownloadSize  = 20 << 20
	maxRedirectDelay = 10 * time.Second

	authToken = "lba-test-token" // The token of /auth (AM36). The log never holds it.
)

// uploadDone is the page of a request to /upload that got a file.
const uploadDone = "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title>LBA upload done</title>\n</head>\n<body>\n<p>LBA-UPLOAD-DONE</p>\n</body>\n</html>\n"

// tripAnswer is the body of /m4/trip, the round trip of
// test/pages/m4/popup_trip.html (plan D39, AM19).
const tripAnswer = "{\"v\":\"LBA-TRIP-1\"}"

// downloadNameRE is the rule for the name of /download.
var downloadNameRE = regexp.MustCompile(`^[a-z0-9-]{1,40}\.txt$`)

// The form of an asset path, /release/<tag>/<file> (#481, plan AM5 and AM14). The file
// names are those of S12 (spec 17.6) that a gate serves.
var (
	assetTagRE  = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	assetFileRE = regexp.MustCompile(`^(lba-[0-9.]+-darwin-arm64\.tar\.gz(\.sha256)?|install\.sh)$`)
)

const (
	assetPrefix    = "/release/"
	assetBadPrefix = "/release-bad/" // The same files, with a wrong checksum.
	checksumSuffix = ".sha256"
)

// Options configures newHandler. Log must not be nil. A SlowDelay of 0 means 2s.
// Assets is the folder of the release assets of a gate, or empty for none.
type Options struct {
	Pages     string
	Log       io.Writer
	SlowDelay time.Duration
	Assets    string
}

// logLine is one log record. The field order is the key order of the line. A nil
// header field is an absent header, which encodes as null. A nil Host is an empty
// Host. Form is there only for a POST with a form body, a request to /upload with a
// file, and a request to /auth.
type logLine struct {
	Time         string            `json:"time"`
	Method       string            `json:"method"`
	Host         *string           `json:"host"`
	Path         string            `json:"path"`
	SecFetchUser *string           `json:"sec_fetch_user"`
	SecFetchSite *string           `json:"sec_fetch_site"`
	Referer      *string           `json:"referer"`
	Form         map[string]string `json:"form,omitempty"`
}

// firstHeader returns the first value of a header, or nil if it is absent.
func firstHeader(r *http.Request, name string) *string {
	if v := r.Header.Values(name); len(v) > 0 {
		return &v[0]
	}
	return nil
}

// requestHost returns the Host of r, or nil if it is empty. Go answers 400 to an
// HTTP/1.1 request with no Host, so only an HTTP/1.0 request gives nil.
func requestHost(r *http.Request) *string {
	if r.Host == "" {
		return nil
	}
	return &r.Host
}

// postForm returns the first value of each field of the form body of a POST. It
// returns nil for another method, for a body that is no URL-encoded form, for a
// body with one part that does not parse, and for a body above maxFormBody. A
// form with no field gives an empty map, which the log line leaves out. It reads
// the body, so the log line of such a POST comes after the body.
func postForm(r *http.Request) map[string]string {
	if r.Method != http.MethodPost || r.ContentLength > maxFormBody {
		return nil
	}
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/x-www-form-urlencoded" {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxFormBody+1))
	if err != nil || len(body) > maxFormBody {
		return nil
	}
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil
	}
	form := make(map[string]string, len(values))
	for k, v := range values {
		form[k] = v[0]
	}
	return form
}

// readUpload reads the body of a request to /upload. It returns the form of the log
// line, with file.name, file.size (bytes, as text), and file.sha256 (lower-case hex)
// of the first part with a file name, and the status: 405 for another method, 400 for
// another type, a body above maxUploadBody, a bad body, or no file part. It reads the
// whole body, so the log line comes after it.
func readUpload(w http.ResponseWriter, r *http.Request) (map[string]string, int) {
	if r.Method != http.MethodPost {
		return nil, http.StatusMethodNotAllowed
	}
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "multipart/form-data" {
		return nil, http.StatusBadRequest
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBody)
	parts, err := r.MultipartReader()
	if err != nil {
		return nil, http.StatusBadRequest
	}
	var form map[string]string
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, http.StatusBadRequest
		}
		if form != nil || part.FileName() == "" {
			if _, err := io.Copy(io.Discard, part); err != nil {
				return nil, http.StatusBadRequest
			}
			continue
		}
		sum := sha256.New()
		n, err := io.Copy(sum, part)
		if err != nil {
			return nil, http.StatusBadRequest
		}
		form = map[string]string{"file.name": part.FileName(), "file.size": strconv.FormatInt(n, 10), "file.sha256": hex.EncodeToString(sum.Sum(nil))}
	}
	if form == nil {
		return nil, http.StatusBadRequest
	}
	return form, http.StatusOK
}

// authState is the form value auth of a request to /auth: ok, missing, or wrong.
func authState(r *http.Request) string {
	switch {
	case len(r.Header.Values("Authorization")) == 0:
		return "missing"
	case r.Header.Get("Authorization") == "Bearer "+authToken:
		return "ok"
	}
	return "wrong"
}

// serveDownload answers /download?name=<file>&size=<bytes> with an attachment.
// The body starts with the line "LBA-DOWNLOAD <file>", and dots pad it to size.
func serveDownload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name := q.Get("name")
	if !downloadNameRE.MatchString(name) {
		http.Error(w, "name must match "+downloadNameRE.String(), http.StatusBadRequest)
		return
	}
	first := "LBA-DOWNLOAD " + name + "\n"
	size := 0
	if raw := q.Get("size"); raw != "" {
		var err error
		size, err = strconv.Atoi(raw)
		if err != nil || size < 0 || size > maxDownloadSize {
			http.Error(w, fmt.Sprintf("size must be from 0 to %d", maxDownloadSize), http.StatusBadRequest)
			return
		}
	}
	body := bytes.Repeat([]byte{'.'}, max(size, len(first)))
	copy(body, first)
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// serveAsset answers one asset path. rest is the path after the prefix. A path that is
// not <tag>/<file> in the two forms gets 404 before any file access, so a .. part never
// reaches the folder. A server with no assets folder answers 404 for each path. With
// bad, a checksum file is 64 zeros and the name of the archive, with no read of the
// folder, so a script gets the true archive and a checksum that differs.
func serveAsset(w http.ResponseWriter, r *http.Request, assets, rest string, bad bool) {
	tag, file, ok := strings.Cut(rest, "/")
	if !ok || !assetTagRE.MatchString(tag) || !assetFileRE.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	if assets == "" {
		http.NotFound(w, r)
		return
	}
	if bad && strings.HasSuffix(file, checksumSuffix) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), strings.TrimSuffix(file, checksumSuffix))
		return
	}
	path := filepath.Join(assets, tag, file)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path)
}

// redirectHosts are the hosts that /redirect may name. "localhost." is the same
// name with one dot at its end.
var redirectHosts = map[string]bool{"127.0.0.1": true, "localhost": true, "localhost.": true, "::1": true}

// loopbackTarget reports whether to is a path of this server or an http URL on a
// loopback host, so the server never sends a browser to the internet. A browser
// reads "//host" and a backslash as another host, so neither is a path.
func loopbackTarget(to string) bool {
	u, err := url.Parse(to)
	if err != nil || strings.Contains(to, `\`) {
		return false
	}
	if u.Scheme == "" && u.Host == "" {
		return strings.HasPrefix(to, "/") && !strings.HasPrefix(to, "//")
	}
	return u.Scheme == "http" && u.User == nil && redirectHosts[u.Hostname()]
}

// wait waits for d. It returns false if the client leaves first.
func wait(r *http.Request, d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-r.Context().Done():
		return false
	}
}

// serveRedirect answers /redirect?to=<target>&delay=<duration>: it waits, then
// sends 302 to the target.
func serveRedirect(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	to := q.Get("to")
	if !loopbackTarget(to) {
		http.Error(w, "to must be a path that starts with /, or an http URL on a loopback host", http.StatusBadRequest)
		return
	}
	delay, err := time.ParseDuration(cmp.Or(q.Get("delay"), "0s"))
	if err != nil || delay < 0 || delay > maxRedirectDelay {
		http.Error(w, fmt.Sprintf("delay must be a duration from 0 to %s", maxRedirectDelay), http.StatusBadRequest)
		return
	}
	if !wait(r, delay) {
		return
	}
	w.Header().Set("Location", to)
	w.WriteHeader(http.StatusFound)
}

// noStoreWriter sets Cache-Control again when the status goes out, because the
// file server deletes the header from its error responses.
type noStoreWriter struct{ http.ResponseWriter }

func (w noStoreWriter) WriteHeader(code int) {
	w.Header().Set("Cache-Control", "no-store")
	w.ResponseWriter.WriteHeader(code)
}

// newHandler returns the server's handler: logging and no-store on every
// response, then /upload (a multipart POST, logged after its body with the name,
// size, and SHA-256 of its file), /auth (logged with ok, missing, or wrong for its
// bearer token, never with the token), the asset routes /release/<tag>/<file> and
// /release-bad/<tag>/<file> (the files of o.Assets, and with the second a wrong
// checksum), /204, /download, /redirect, /m4/trip, the delayed /slow.html, and the
// files of o.Pages.
func newHandler(o Options) http.Handler {
	delay := o.SlowDelay
	if delay == 0 {
		delay = defaultSlowDelay
	}
	files := http.FileServerFS(os.DirFS(o.Pages))

	var logMu sync.Mutex
	writeLog := func(r *http.Request, form map[string]string) {
		var line bytes.Buffer
		enc := json.NewEncoder(&line)
		enc.SetEscapeHTML(false)
		// The encoder cannot fail on strings. The log is best effort after this:
		// a request must not fail because of a full disk.
		_ = enc.Encode(logLine{
			Time:         time.Now().UTC().Format(time.RFC3339),
			Method:       r.Method,
			Host:         requestHost(r),
			Path:         r.URL.RequestURI(),
			SecFetchUser: firstHeader(r, "Sec-Fetch-User"),
			SecFetchSite: firstHeader(r, "Sec-Fetch-Site"),
			Referer:      firstHeader(r, "Referer"),
			Form:         form,
		})
		logMu.Lock()
		defer logMu.Unlock()
		_, _ = o.Log.Write(line.Bytes())
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w = noStoreWriter{w}

		switch r.URL.Path {
		case "/upload":
			form, status := readUpload(w, r)
			writeLog(r, form)
			switch status {
			case http.StatusOK:
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = io.WriteString(w, uploadDone)
			case http.StatusMethodNotAllowed:
				w.Header().Set("Allow", http.MethodPost)
				http.Error(w, "use POST with multipart/form-data", status)
			default:
				http.Error(w, "want multipart/form-data of 1 MiB at most with one file part", status)
			}
			return
		case "/auth":
			state := authState(r)
			writeLog(r, map[string]string{"auth": state})
			w.Header().Set("Content-Type", "application/json")
			if state != "ok" {
				w.Header().Set("WWW-Authenticate", `Bearer realm="lba-test"`)
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, "{\"ok\": false}\n")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "lba_session", Value: authToken, Path: "/", SameSite: http.SameSiteLaxMode})
			_, _ = io.WriteString(w, "{\"ok\": true}\n")
			return
		}

		writeLog(r, postForm(r))
		if rest, ok := strings.CutPrefix(r.URL.Path, assetPrefix); ok {
			serveAsset(w, r, o.Assets, rest, false)
			return
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, assetBadPrefix); ok {
			serveAsset(w, r, o.Assets, rest, true)
			return
		}
		switch r.URL.Path {
		case "/204":
			w.WriteHeader(http.StatusNoContent)
			return
		case "/download":
			serveDownload(w, r)
			return
		case "/redirect":
			serveRedirect(w, r)
			return
		case "/m4/trip":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, tripAnswer)
			return
		case "/slow.html":
			if !wait(r, delay) {
				return
			}
		}
		files.ServeHTTP(w, r)
	})
}

// config holds the parsed flags. An empty pages or log keeps its default. addr6
// is the second listen host with no brackets, or empty for none. An empty assets
// means no asset folder.
type config struct {
	addr      string
	addr6     string
	pages     string
	log       string
	slowDelay time.Duration
	assets    string
}

// parseFlags parses args and writes any error to stderr.
func parseFlags(args []string, stderr io.Writer) (config, error) {
	var c config
	var raw6 string
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.addr, "addr", defaultAddr, "listen address")
	fs.StringVar(&raw6, "addr6", defaultAddr6, "second listen host, an IP address with no port; it gets the port of --addr; empty for none")
	fs.StringVar(&c.pages, "pages", "", "pages directory (default <root>/test/pages)")
	fs.StringVar(&c.log, "log", "", "log file, opened with append and create (default stdout)")
	fs.DurationVar(&c.slowDelay, "slow-delay", defaultSlowDelay, "delay of /slow.html")
	fs.StringVar(&c.assets, "assets", "", "folder of the release assets of a gate (default: none)")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	var err, err6 error
	c.addr6, err6 = host6(raw6)
	switch {
	case fs.NArg() != 0:
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	case c.slowDelay <= 0:
		// Options reads 0 as the default, so 0 here would silently mean 2s.
		err = fmt.Errorf("--slow-delay must be above 0, got %s", c.slowDelay)
	case err6 != nil:
		err = err6
	case sameIP(c.addr, c.addr6):
		// The second bind could never succeed, and port 0 would spin through every try.
		err = fmt.Errorf("--addr6 must differ from the host of --addr, got %q", raw6)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		fs.Usage()
	}
	return c, err
}

// host6 checks the value of --addr6 and returns it with no brackets. The value has
// a bracket at both ends or at neither. An empty value turns the second listener
// off.
func host6(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	h := v
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	if net.ParseIP(h) == nil {
		return "", fmt.Errorf("--addr6 must be an IP address with no port, such as [::1], got %q", v)
	}
	return h, nil
}

// sameIP reports whether host is the IP host of addr. An addr that does not split
// or has a name for a host never matches; the bind reports those. An empty host is
// no IP, so it never matches either.
func sameIP(addr, host string) bool {
	h, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.Equal(net.ParseIP(host))
}

// listenFunc is the form of net.Listen, so a test can bind with no network.
type listenFunc func(network, address string) (net.Listener, error)

// maxBindTries is how many free ports bind tries before it gives up.
const maxBindTries = 10

// bind listens on addr, then on the host second with the port that addr got, so
// one port serves both hosts. An empty second gives one listener. When addr asks
// for a free port and that port is in use on second, bind closes the first
// listener and tries a new port, maxBindTries times in all. On an error, no
// listener stays open.
func bind(listen listenFunc, addr, second string) ([]net.Listener, error) {
	_, want, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	free := want == "0" || want == ""
	for try := 1; ; try++ {
		ln, err := listen("tcp", addr)
		if err != nil {
			return nil, err
		}
		if second == "" {
			return []net.Listener{ln}, nil
		}
		_, got, err := net.SplitHostPort(ln.Addr().String())
		if err != nil {
			_ = ln.Close()
			return nil, err
		}
		ln6, err := listen("tcp", net.JoinHostPort(second, got))
		if err == nil {
			return []net.Listener{ln, ln6}, nil
		}
		_ = ln.Close()
		// The *net.OpError names the address on the second host.
		if !free || !errors.Is(err, syscall.EADDRINUSE) {
			return nil, err
		}
		if try == maxBindTries {
			return nil, fmt.Errorf("%w (tried %d free ports)", err, maxBindTries)
		}
	}
}

// serve serves srv on each listener until ctx ends. The first failure that is not
// ErrServerClosed closes srv, so the other listeners stop too. serve returns that
// failure, or nil, once every Serve has returned.
func serve(ctx context.Context, srv *http.Server, lns []net.Listener) error {
	// Close, not Shutdown: a held /slow.html must not delay the exit.
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	errs := make(chan error, len(lns))
	for _, ln := range lns {
		go func() { errs <- srv.Serve(ln) }()
	}
	var first error
	for range lns {
		if err := <-errs; first == nil && !errors.Is(err, http.ErrServerClosed) {
			first = err
			// A Serve that starts after Close returns at once and closes its listener.
			_ = srv.Close()
		}
	}
	return first
}

// resolvePages returns the pages directory to serve, and an error if it is not a
// directory.
func resolvePages(pages string) (string, error) {
	if pages == "" {
		root, err := repo.Root()
		if err != nil {
			return "", err
		}
		pages = filepath.Join(root, "test", "pages")
	}
	info, err := os.Stat(pages)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", pages)
	}
	return pages, nil
}

// run serves until ctx ends. It returns 0 after ctx ends, 1 on a startup or serve
// failure, and 2 on bad flags.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	c, err := parseFlags(args, stderr)
	if err != nil {
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "server: %v\n", err)
		return 1
	}

	pages, err := resolvePages(c.pages)
	if err != nil {
		return fail(err)
	}
	logTo := stdout
	if c.log != "" {
		f, err := os.OpenFile(c.log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return fail(err)
		}
		defer f.Close()
		logTo = f
	}
	lns, err := bind(net.Listen, c.addr, c.addr6)
	if err != nil {
		return fail(err)
	}
	// The lines come after both binds, so no line names a port that a retry gave up.
	for _, ln := range lns {
		fmt.Fprintf(stderr, "listening on http://%s\n", ln.Addr())
	}

	srv := &http.Server{Handler: newHandler(Options{Pages: pages, Log: logTo, SlowDelay: c.slowDelay, Assets: c.assets})}
	if err := serve(ctx, srv, lns); err != nil {
		return fail(err)
	}
	return 0
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
