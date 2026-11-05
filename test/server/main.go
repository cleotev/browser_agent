// Command server is the test page server. It serves test/pages and writes one
// JSON line for each request as the request arrives, so a test can read what a
// browser sent even if the client aborts.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/test/internal/repo"
)

const (
	defaultAddr      = "127.0.0.1:8765"
	defaultSlowDelay = 2 * time.Second
)

// Options configures newHandler. Log must not be nil. A SlowDelay of 0 means 2s.
type Options struct {
	Pages     string
	Log       io.Writer
	SlowDelay time.Duration
}

// logLine is one log record. The field order is the key order of the line. A nil
// header field is an absent header, which encodes as null.
type logLine struct {
	Time         string  `json:"time"`
	Method       string  `json:"method"`
	Path         string  `json:"path"`
	SecFetchUser *string `json:"sec_fetch_user"`
	SecFetchSite *string `json:"sec_fetch_site"`
	Referer      *string `json:"referer"`
}

// firstHeader returns the first value of a header, or nil if it is absent.
func firstHeader(r *http.Request, name string) *string {
	if v := r.Header.Values(name); len(v) > 0 {
		return &v[0]
	}
	return nil
}

// noStoreWriter sets Cache-Control again when the status goes out, because the
// file server deletes the header from its error responses.
type noStoreWriter struct{ http.ResponseWriter }

func (w noStoreWriter) WriteHeader(code int) {
	w.Header().Set("Cache-Control", "no-store")
	w.ResponseWriter.WriteHeader(code)
}

// newHandler returns the server's handler: logging and no-store on every
// response, then /204, the delayed /slow.html, and the files of o.Pages.
func newHandler(o Options) http.Handler {
	delay := o.SlowDelay
	if delay == 0 {
		delay = defaultSlowDelay
	}
	files := http.FileServerFS(os.DirFS(o.Pages))

	var logMu sync.Mutex
	writeLog := func(r *http.Request) {
		var line bytes.Buffer
		enc := json.NewEncoder(&line)
		enc.SetEscapeHTML(false)
		// The encoder cannot fail on strings. The log is best effort after this:
		// a request must not fail because of a full disk.
		_ = enc.Encode(logLine{
			Time:         time.Now().UTC().Format(time.RFC3339),
			Method:       r.Method,
			Path:         r.URL.RequestURI(),
			SecFetchUser: firstHeader(r, "Sec-Fetch-User"),
			SecFetchSite: firstHeader(r, "Sec-Fetch-Site"),
			Referer:      firstHeader(r, "Referer"),
		})
		logMu.Lock()
		defer logMu.Unlock()
		_, _ = o.Log.Write(line.Bytes())
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeLog(r)
		w.Header().Set("Cache-Control", "no-store")
		w = noStoreWriter{w}

		switch r.URL.Path {
		case "/204":
			w.WriteHeader(http.StatusNoContent)
			return
		case "/slow.html":
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		files.ServeHTTP(w, r)
	})
}

// config holds the parsed flags. An empty pages or log keeps its default.
type config struct {
	addr      string
	pages     string
	log       string
	slowDelay time.Duration
}

// parseFlags parses args and writes any error to stderr.
func parseFlags(args []string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.addr, "addr", defaultAddr, "listen address")
	fs.StringVar(&c.pages, "pages", "", "pages directory (default <root>/test/pages)")
	fs.StringVar(&c.log, "log", "", "log file, opened with append and create (default stdout)")
	fs.DurationVar(&c.slowDelay, "slow-delay", defaultSlowDelay, "delay of /slow.html")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	var err error
	switch {
	case fs.NArg() != 0:
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	case c.slowDelay <= 0:
		// Options reads 0 as the default, so 0 here would silently mean 2s.
		err = fmt.Errorf("--slow-delay must be above 0, got %s", c.slowDelay)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		fs.Usage()
	}
	return c, err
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
	ln, err := net.Listen("tcp", c.addr)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stderr, "listening on http://%s\n", ln.Addr())

	srv := &http.Server{Handler: newHandler(Options{Pages: pages, Log: logTo, SlowDelay: c.slowDelay})}
	// Close, not Shutdown: a held /slow.html must not delay the exit.
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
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
