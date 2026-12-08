package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/cleotev/browser_agent/internal/audit"
	"github.com/cleotev/browser_agent/internal/config"
	"github.com/cleotev/browser_agent/internal/pairing"
	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/policy"
	"github.com/cleotev/browser_agent/internal/transport"
)

const (
	logBacklog    = 64
	acceptBackoff = 50 * time.Millisecond // After an accept error that is not the end.
)

// Config is what the daemon needs from the mode that starts it.
type Config struct {
	Settings config.Settings
	Identity *Identity
	Stderr   io.Writer // Only the log writer uses it, so a full pipe holds nothing else.
}

// timings holds every wait of the daemon, so a test can shorten one.
type timings struct {
	startWait   time.Duration // After start, a call waits this long for hosts to appear.
	pendingWait time.Duration // The cap on the wait of one call for a pending link.
	ping        time.Duration
	request     time.Duration // Over the 30-second limit of the extension.
	linkGrace   time.Duration // A tab-lost answer waits this long for its link to end.
	serveWait   time.Duration // The cap on each wait during exit.

	launchWait    time.Duration    // browser_launch waits this long for a new browser.
	windowEnd     <-chan time.Time // If not nil, a receive on it ends that wait, and launchWait does not.
	startedRead   chan<- struct{}  // If not nil, the launch window sends on it when started becomes true, with no wait for a taker.
	progressEvery time.Duration    // The gap between progress notes on an open prompt.
	tokenRead     chan<- struct{}  // If not nil, waitDone sends on it after it reads the token and makes its ticker or none, with no wait for a taker.
	pickDone      chan<- struct{}  // If not nil, the handler of each bind_pick sends on it when it ends, with no wait for a taker.
}

// defaultTimings returns the timings of a normal run. Spec 17.1 sets all of them but
// serveWait and progressEvery, which are choices of this code, and windowEnd,
// startedRead, tokenRead, and pickDone, which only a test sets.
func defaultTimings() timings {
	return timings{
		startWait:   2 * time.Second,
		pendingWait: 2 * time.Second,
		ping:        20 * time.Second,
		request:     35 * time.Second,
		linkGrace:   time.Second,
		serveWait:   500 * time.Millisecond,

		launchWait:    15 * time.Second,
		progressEvery: 5 * time.Second,
	}
}

// notify sends on ch if ch is not nil and has a taker or a free slot. It is for
// the test channels of timings: the daemon does not wait for the test.
func notify(ch chan<- struct{}) {
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// Daemon is one lba mcp process: one socket, the host links on it, and the table
// of browsers. Its methods are safe for concurrent use.
//
// Lock rules. mu guards the fields below it and the table fields of each link.
// Under mu there is no I/O, no pairing read, and no send except to a channel with
// a free slot, so no reader of the table can wait on the network or a disk.
type Daemon struct {
	cfg     Config
	t       timings
	client  string          // The socket name, which is this pid.
	started time.Time       // The start window of settle counts from it. run sets it again before the accept loop.
	ctx     context.Context // Ends at exit. Every wait on a host selects on it.
	cancel  context.CancelFunc
	wg      sync.WaitGroup // The goroutines that exit waits for. Join with spawn.
	lis     transport.Listener
	store   *pairing.Store
	audit   *audit.Log // Set before serve starts. Nil writes nothing.
	events  eventQueue
	tools   map[string]*toolDef // Fixed after newDaemon.
	loop    loopCounts

	logs     chan string
	logsStop chan struct{} // Closed by stopLogs, after all exit work.
	logsDone chan struct{}

	pairingWarn sync.Once // One warning for each run, for a pairing file that fails.
	auditWarn   sync.Once // One warning for each run, for an audit log that fails.

	launchGate chan struct{} // Capacity 1: one launch at a time, see prepareLaunch.

	mu       sync.Mutex
	links    []*link              // Open links, oldest first.
	seq      uint64               // The seq of the newest link.
	binds    map[string]*BindWait // By browser_id.
	runs     map[string]*bindRun  // The open binds of browser_launch, by browser_id.
	declined map[string]string    // browser_id to directory, until the client restarts.
	choice   string               // A profile directory. "" means no choice.
	changed  chan struct{}        // Closed and replaced at each table change.
	policy   policyState          // From the policy files, read once in run.
	closing  bool                 // No new link or goroutine after this is set.

	prompts    map[runKey]*promptRun    // The prompts that calls wait on, by link and prompt id.
	promptKeys map[callKey][]*promptKey // The open prompt waits of each loop key, one on each link, oldest first. A join takes one.

	// sent is each value of type_secret that the daemon sent, in memory only, for its
	// life (ruling R7 (2)). It is in no file and no log, and it has no size limit.
	// sentMask is the mask step of sent, nil before the first value (keepSent).
	sent     map[string]struct{}
	sentMask pageStep
}

// Run starts the daemon, calls serve, and returns when serve returns or a signal
// or ctx ends the daemon. The socket file is gone when Run returns, for any error.
// A panic in serve skips this, and the host then removes the file of the dead
// process. It returns nil when ctx or a signal ended the daemon or serve returned
// context.Canceled, else the error of serve. Before serve starts, it returns the
// errors of the socket and of pairing.Open.
func Run(ctx context.Context, cfg Config, serve func(context.Context, *Daemon) error) error {
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer stop()
	return run(ctx, cfg, defaultTimings(), serve)
}

// run is Run with the timings supplied and no signal setup.
func run(ctx context.Context, cfg Config, t timings, serve func(context.Context, *Daemon) error) error {
	d := newDaemon(ctx, cfg, t)
	go d.writeLogs()
	defer d.stopLogs()
	d.ensureConfigDir()
	d.loadPolicy()
	lis, err := listenUnix(d.logf)
	if err != nil {
		return err
	}
	store, err := pairing.Open()
	if err != nil {
		lis.Close()
		return err
	}
	d.lis, d.store = lis, store
	d.capAudit()
	d.audit = d.openAudit()

	cleanup := sync.OnceFunc(d.cleanup)
	stop := context.AfterFunc(ctx, cleanup)
	defer stop()

	// The steps above can wait, capAudit up to the limit of the pairing lock. The
	// start window is for the hosts that connect, so it counts from here.
	d.started = time.Now()
	d.wg.Go(d.acceptLoop)
	result := make(chan error, 1)
	go func() { result <- serve(d.ctx, d) }()

	select {
	case err = <-result:
	case <-ctx.Done():
		// A serve that ignores ctx stays behind, and the process exit ends it.
		select {
		case err = <-result:
		case <-time.After(t.serveWait):
		}
	}
	cleanup()
	d.waitLoops()
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// newDaemon returns a Daemon with its context under ctx.
func newDaemon(ctx context.Context, cfg Config, t timings) *Daemon {
	dctx, cancel := context.WithCancel(ctx)
	return &Daemon{
		cfg:        cfg,
		t:          t,
		client:     strconv.Itoa(os.Getpid()),
		started:    time.Now(),
		tools:      buildTools(cfg.Settings),
		ctx:        dctx,
		cancel:     cancel,
		logs:       make(chan string, logBacklog),
		logsStop:   make(chan struct{}),
		logsDone:   make(chan struct{}),
		launchGate: make(chan struct{}, 1),
		binds:      make(map[string]*BindWait),
		runs:       make(map[string]*bindRun),
		declined:   make(map[string]string),
		choice:     cfg.Settings.Profile,
		changed:    make(chan struct{}),
		policy:     newPolicyState(policy.File{Status: policy.StatusNone}, policy.File{Status: policy.StatusNone}),
		prompts:    make(map[runKey]*promptRun),
		promptKeys: make(map[callKey][]*promptKey),
		sent:       make(map[string]struct{}),
	}
}

// ensureConfigDir makes the config folder. A failure is only a warning, because a
// user folder with another mode must not block the link to the browser.
func (d *Daemon) ensureConfigDir() {
	dir, err := paths.ConfigDir()
	if err == nil {
		err = paths.EnsureDir(dir)
	}
	if err != nil {
		d.logf("config folder: %v", err)
	}
}

// capAudit renames an audit log that is over the cap, before this daemon opens it
// (spec 17.6, S17). The common start takes no lock: only a file over the cap does. A
// failure is only a warning, as in openAudit, because the log must not block the link
// to the browser: after a failure the daemon writes to the large file, and the next
// start tries again.
func (d *Daemon) capAudit() {
	path, err := paths.AuditPath()
	if err != nil || !audit.Over(path, audit.MaxBytes) {
		return // openAudit warns about a path error.
	}
	old, err := paths.AuditOldPath()
	if err == nil {
		err = d.store.Locked(d.ctx, func() error {
			_, err := audit.Rotate(path, old, audit.MaxBytes)
			return err
		})
	}
	if err != nil {
		d.logf("audit log: no rename at the cap: %v", err)
	}
}

// openAudit opens the audit log. The file stays open until the process ends,
// because a late handler can still write its end line. A failure is only a warning
// and returns nil, because the log must not block the link to the browser.
func (d *Daemon) openAudit() *audit.Log {
	path, err := paths.AuditPath()
	if err != nil {
		d.warnAudit(err)
		return nil
	}
	log, err := audit.Open(path)
	if err != nil {
		d.warnAudit(err)
		return nil
	}
	return log
}

// acceptLoop adds a link for each host until the listener ends.
func (d *Daemon) acceptLoop() {
	for {
		conn, err := d.lis.Accept(d.ctx)
		switch {
		case err == nil:
			d.addLink(conn)
		case d.ctx.Err() != nil, errors.Is(err, transport.ErrClosed):
			return
		default:
			d.logf("accept: %v", err)
			select {
			case <-time.After(acceptBackoff):
			case <-d.ctx.Done():
				return
			}
		}
	}
}

// cleanup ends everything in order: no new work, the bind waiters, the open calls,
// the socket file, then the links, which ends each read loop. It does not wait for
// those loops.
func (d *Daemon) cleanup() {
	d.mu.Lock()
	d.closing = true
	gone := d.noBrowserLocked()
	for id, w := range d.binds {
		w.finish(BindResult{Err: &gone})
		delete(d.binds, id)
	}
	links := slices.Clone(d.links)
	d.mu.Unlock()
	d.cancel()
	if err := d.lis.Close(); err != nil {
		d.logf("close socket: %v", err)
	}
	for _, l := range links {
		l.conn.Close()
	}
}

// spawn runs f on a goroutine that exit waits for. Once exit has started it runs
// nothing, because a wg.Go must not race wg.Wait. So a caller must not wait for f
// with no select on d.ctx.
func (d *Daemon) spawn(f func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.closing {
		d.wg.Go(f)
	}
}

// waitLoops waits for the goroutines of wg, for at most serveWait.
func (d *Daemon) waitLoops() {
	done := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d.t.serveWait):
		d.logf("exit: goroutines still running after %v", d.t.serveWait)
	}
}

// logf adds one line for stderr. It never blocks, so no log line can hold a call
// or a read loop. A line that does not fit is dropped.
func (d *Daemon) logf(format string, args ...any) {
	select {
	case d.logs <- fmt.Sprintf("lba mcp: "+format+"\n", args...):
	default:
	}
}

// writeLogs writes log lines until stopLogs, then writes what is left. d.ctx ends
// first, in cleanup, and the exit work after it still logs. A full stderr pipe
// stops only this goroutine.
func (d *Daemon) writeLogs() {
	defer close(d.logsDone)
	for {
		select {
		case line := <-d.logs:
			io.WriteString(d.cfg.Stderr, line)
		case <-d.logsStop:
			for range len(d.logs) {
				io.WriteString(d.cfg.Stderr, <-d.logs)
			}
			return
		}
	}
}

// stopLogs ends d.ctx and the log writer, and gives the writer at most serveWait
// to finish. Call it once.
func (d *Daemon) stopLogs() {
	d.cancel()
	close(d.logsStop)
	select {
	case <-d.logsDone:
	case <-time.After(d.t.serveWait):
	}
}
