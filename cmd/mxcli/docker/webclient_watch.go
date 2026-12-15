// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// webclient_watch.go runs mxbuild's rollup client bundler as a long-lived
// incremental watcher — the client-side mirror of `mxbuild --serve`. The runner
// (rollup-runner.mjs, non-production branch) keeps rollup's module graph loaded
// and rebuilds only what changed, so after the serve Deploy target rewrites the
// web client source, re-bundling web/dist is ~3-4s instead of a ~7s cold build.
//
// The runner emits status lines on stdout using the modern-web-bundler protocol:
//
//	{"protocol":"mx-modern-web-bundler","type":"status","payload":{"kind":"start"}}
//	{"protocol":"mx-modern-web-bundler","type":"status","payload":{"kind":"success"}}
//	{"protocol":"mx-modern-web-bundler","type":"status","payload":{"kind":"error","error":{"message":"..."}}}
//
// WebClientWatcher parses those, counting successful bundles as a generation so
// callers can wait for the rebuild triggered by a given source change.
//
// Container filesystems: rollup's chokidar file watcher relies on inotify, which
// does not fire on overlay/bind-mount filesystems (devcontainers). Without a fix
// change detection takes tens of seconds; CHOKIDAR_USEPOLLING makes it ~1s.

const bundlerProtocolName = "mx-modern-web-bundler"

// bundlerStatus is a parsed protocol status line.
type bundlerStatus struct {
	kind    string // "start" | "success" | "error"
	message string // populated for kind == "error"
}

// legacyBundlerKinds maps the status codes of the runner that predates the
// modern-web-bundler protocol (Mendix 10.24, 11.6) onto the protocol's kinds.
// That runner writes {"code":"START"|"SUCCESS"|"ERROR","payload":…}, where an
// ERROR payload is {"message":…} or, when its config fails to load, a string.
var legacyBundlerKinds = map[string]string{"START": "start", "SUCCESS": "success", "ERROR": "error"}

// parseBundlerStatus extracts a status from one runner stdout line, in either
// the modern-web-bundler protocol or the legacy one. ok is false for
// non-protocol lines (plain logging), which are ignored.
func parseBundlerStatus(line string) (bundlerStatus, bool) {
	var m struct {
		Protocol string          `json:"protocol"`
		Type     string          `json:"type"`
		Code     string          `json:"code"`
		Payload  json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		return bundlerStatus{}, false
	}
	if m.Protocol == "" {
		return parseLegacyBundlerStatus(m.Code, m.Payload)
	}
	var p struct {
		Kind  string `json:"kind"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if len(m.Payload) > 0 {
		if err := json.Unmarshal(m.Payload, &p); err != nil {
			return bundlerStatus{}, false
		}
	}
	if m.Protocol != bundlerProtocolName || m.Type != "status" || p.Kind == "" {
		return bundlerStatus{}, false
	}
	s := bundlerStatus{kind: p.Kind}
	if p.Error != nil {
		s.message = p.Error.Message
	}
	return s, true
}

// parseLegacyBundlerStatus reads a status line of the pre-protocol runner.
func parseLegacyBundlerStatus(code string, payload json.RawMessage) (bundlerStatus, bool) {
	kind, ok := legacyBundlerKinds[code]
	if !ok {
		return bundlerStatus{}, false
	}
	s := bundlerStatus{kind: kind}
	if kind == "error" && len(payload) > 0 {
		var obj struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(payload, &obj) == nil {
			s.message = obj.Message
		} else {
			_ = json.Unmarshal(payload, &s.message)
		}
	}
	return s, true
}

// WebClientWatcher is a running incremental rollup bundler for a deployment's
// web/ directory.
type WebClientWatcher struct {
	cmd *exec.Cmd
	log *syncBuffer

	mu       sync.Mutex
	gen      int           // number of successful bundles
	building bool          // a bundle is currently in progress
	lastErr  string        // message of the most recent failed bundle
	exited   bool          // the runner process has exited
	updated  chan struct{} // closed+replaced on every state change (broadcast)

	// done is closed once the process has been reaped. Stop waits on it rather
	// than calling cmd.Wait a second time beside the reaper goroutine; a restart
	// relies on Stop returning only after the old bundler is gone, so two never
	// write web/dist at once (#971).
	done chan struct{}

	// bundle, when set, makes this a one-shot watcher: there is no process, and
	// each rebuild runs bundle to completion (startOneShotWatcher).
	bundle func() error
}

// applyStatus folds a status line into the watcher state and broadcasts.
func (wc *WebClientWatcher) applyStatus(s bundlerStatus) {
	wc.mu.Lock()
	switch s.kind {
	case "start":
		wc.building = true
		wc.lastErr = ""
	case "success":
		wc.building = false
		wc.gen++
	case "error":
		wc.building = false
		wc.lastErr = s.message
		if wc.lastErr == "" {
			wc.lastErr = "unknown bundler error"
		}
	}
	wc.broadcastLocked()
	wc.mu.Unlock()
}

// broadcastLocked wakes all waiters. Caller holds wc.mu.
func (wc *WebClientWatcher) broadcastLocked() {
	close(wc.updated)
	wc.updated = make(chan struct{})
}

func (wc *WebClientWatcher) snapshot() (gen int, building, exited bool, lastErr string, ch chan struct{}) {
	wc.mu.Lock()
	defer wc.mu.Unlock()
	return wc.gen, wc.building, wc.exited, wc.lastErr, wc.updated
}

// Generation returns the number of successful bundles so far. Capture it before
// triggering a source change, then pass it to WaitForBundle.
func (wc *WebClientWatcher) Generation() int {
	if wc == nil {
		return 0
	}
	wc.mu.Lock()
	defer wc.mu.Unlock()
	return wc.gen
}

// StartWebClientWatch launches the incremental bundler and blocks until the first
// bundle completes (so web/dist exists before the app boots).
//
// It returns (nil, nil) on Mendix 11.14+, where mxbuild's own serve build writes
// web/dist and emits no rollup config — there is no bundler to run. Every method
// on the returned watcher is nil-safe, so callers need no branch for it.
func StartWebClientWatch(opts WebClientOptions) (*WebClientWatcher, error) {
	w := opts.Stdout
	if w == nil {
		w = io.Discard
	}
	webDir := filepath.Join(opts.DeployDir, "web")
	// This used to carry its own copy of BuildWebClient's gate, which is how the
	// 11.14 fix reached one and not the other — `run --local` worked and `run
	// --local --watch` did not. Both now switch on the same planWebClient.
	//
	// A nil watcher means "there is no incremental bundler to keep hot", which is
	// true both when mxbuild writes web/dist itself and when the deployment is the
	// classic client. Every watcher method is nil-safe, so the loop needs no
	// branch, and ensureClientServed still guards the result.
	switch plan := planWebClient(opts.DeployDir); plan {
	case webClientPrebuilt:
		fmt.Fprintln(w, "  Web client bundled by mxbuild; no incremental bundler needed")
		return nil, nil
	case webClientClassic:
		fmt.Fprintln(w, "  Classic (Dojo) web client — no incremental bundler needed")
		return nil, nil
	case webClientMissing:
		return nil, noWebClientError(opts.DeployDir)
	case webClientRspack:
		// mxbuild's rspack runner suspends after each bundle until Studio Pro
		// sends it a resume command, so a long-lived one bundles once and goes
		// quiet. A one-shot bundle per change takes ~1.9s (measured on 11.12.8's
		// runner), about what rollup's incremental rebuild does (ako/mxcli#2167).
		return startOneShotWatcher(func() error { return BuildWebClient(opts) })
	}
	nodeBin, runner, err := resolveNodeTooling(opts.MxBuildPath)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(nodeBin, runner)
	cmd.Dir = webDir
	// NODE_ENV must be a defined string (the config's esbuild plugin injects it as
	// a `define`), but NOT "production" — that would take the runner's one-shot
	// branch instead of watch(). "development" gives incremental watch mode.
	// CHOKIDAR_USEPOLLING makes file-change detection work on container overlay
	// filesystems where inotify is silent (otherwise detection takes ~tens of s).
	cmd.Env = append(os.Environ(),
		"NODE_ENV=development",
		"CHOKIDAR_USEPOLLING=true",
		"CHOKIDAR_INTERVAL=300",
		"MX_WEB_CLIENT_BUILD_LOG="+filepath.Join(opts.DeployDir, "log", "web-client-build.log"),
	)
	setProcessGroup(cmd) // reap any node child on Stop so a rebuild can't be orphaned
	log := &syncBuffer{}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("web client watcher stdout pipe: %w", err)
	}
	cmd.Stderr = log

	wc, err := launchWatcher(cmd, log, stdout)
	if err != nil {
		return nil, err
	}

	timeout := webClientTimeout(opts.Timeout)
	if err := wc.waitForFirstBuild(timeout); err != nil {
		_ = wc.Stop()
		return nil, fmt.Errorf("%w%s", err, webClientBuildLogTail(opts.DeployDir))
	}
	dist := filepath.Join(webDir, "dist", "index.js")
	if _, err := os.Stat(dist); err != nil {
		_ = wc.Stop()
		return nil, fmt.Errorf("web client watcher reported success but %s is missing:\n%s", dist, wc.log.String())
	}
	return wc, nil
}

// launchWatcher starts cmd and wires the status reader and the reaper. Split from
// StartWebClientWatch so the process lifecycle (Stop, Exited) is testable with
// an ordinary shell process instead of mxbuild's node tooling.
func launchWatcher(cmd *exec.Cmd, log *syncBuffer, stdout io.Reader) (*WebClientWatcher, error) {
	wc := &WebClientWatcher{cmd: cmd, log: log, updated: make(chan struct{}), done: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("launching web client watcher: %w", err)
	}
	go wc.readLoop(stdout)
	go func() {
		_ = cmd.Wait()
		wc.mu.Lock()
		wc.exited = true
		wc.broadcastLocked()
		wc.mu.Unlock()
		close(wc.done)
	}()
	return wc, nil
}

// Exited reports whether the bundler process has exited. A nil watcher (no
// incremental bundler for this deployment) has nothing to exit.
func (wc *WebClientWatcher) Exited() bool {
	if wc == nil {
		return false
	}
	wc.mu.Lock()
	defer wc.mu.Unlock()
	return wc.exited
}

// readLoop parses the runner's stdout and folds each status into state. It also
// tees the raw lines into the log buffer for diagnostics.
func (wc *WebClientWatcher) readLoop(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		_, _ = wc.log.Write([]byte(line + "\n"))
		if s, ok := parseBundlerStatus(line); ok {
			wc.applyStatus(s)
		}
	}
}

// waitForFirstBuild blocks until the first successful bundle, or an error/exit.
func (wc *WebClientWatcher) waitForFirstBuild(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		gen, _, exited, lastErr, ch := wc.snapshot()
		if gen >= 1 {
			return nil
		}
		if lastErr != "" {
			return fmt.Errorf("initial web client build failed: %s", lastErr)
		}
		if exited {
			return fmt.Errorf("web client watcher exited before the first build:\n%s", wc.log.String())
		}
		wait := time.Until(deadline)
		if wait <= 0 {
			return fmt.Errorf("web client watcher timed out after %s", timeout)
		}
		select {
		case <-ch:
		case <-time.After(wait):
		}
	}
}

// WaitForRebuild waits for the incremental bundle triggered by a source change.
// It returns rebuilt=true once a successful bundle beyond sinceGen lands. If no
// bundle starts within settle, it returns rebuilt=false — the change didn't
// affect rollup's module graph (e.g. it touched a web/ file that isn't a bundle
// input), so there is nothing to wait for. This never hangs: settle bounds the
// "did a rebuild even start" wait, and buildTimeout bounds one that has.
//
// Reliable because file-change detection is fast (CHOKIDAR_USEPOLLING ~1s), so a
// rebuild that is going to happen starts well within a few-second settle window.
func (wc *WebClientWatcher) WaitForRebuild(sinceGen int, settle, buildTimeout time.Duration) (bool, error) {
	if wc == nil {
		return false, nil // mxbuild bundles the client itself; nothing to wait for
	}
	if wc.bundle != nil {
		return wc.rebundleOnce()
	}
	settleDeadline := time.Now().Add(settle)
	sawBuild := false
	for {
		gen, building, exited, lastErr, ch := wc.snapshot()
		if gen > sinceGen {
			return true, nil
		}
		if building {
			sawBuild = true
		}
		if sawBuild && !building && lastErr != "" {
			return false, fmt.Errorf("web client build failed: %s", lastErr)
		}
		if exited {
			return false, fmt.Errorf("web client watcher exited:\n%s", wc.log.String())
		}
		var wait time.Duration
		if sawBuild || building {
			wait = time.Until(settleDeadline.Add(buildTimeout))
		} else {
			wait = time.Until(settleDeadline)
		}
		if wait <= 0 {
			return false, nil // no rebuild materialized
		}
		select {
		case <-ch:
		case <-time.After(wait):
			if !sawBuild && !building {
				return false, nil
			}
		}
	}
}

// Log returns the captured watcher output.
func (wc *WebClientWatcher) Log() string {
	if wc == nil {
		return ""
	}
	return wc.log.String()
}

// Stop terminates the watcher process and returns only once it has been reaped,
// so a caller that starts another bundler next never runs two at once.
func (wc *WebClientWatcher) Stop() error {
	if wc == nil || wc.cmd == nil || wc.cmd.Process == nil || wc.done == nil {
		return nil
	}
	select {
	case <-wc.done:
		return nil // already gone
	default:
	}
	_ = signalProcessGroup(wc.cmd.Process, syscall.SIGTERM)
	select {
	case <-wc.done:
	case <-time.After(watcherStopGrace):
		_ = killProcessGroup(wc.cmd.Process)
		<-wc.done
	}
	return nil
}

// watcherStopGrace is how long Stop lets the bundler exit on SIGTERM before it
// kills the process group. A var so a test can shorten it.
var watcherStopGrace = 5 * time.Second

// startOneShotWatcher is a watcher with no bundler process: each rebuild runs
// bundle to completion. The first runs now, so web/dist exists before the app
// boots, as with a long-lived bundler.
func startOneShotWatcher(bundle func() error) (*WebClientWatcher, error) {
	wc := &WebClientWatcher{log: &syncBuffer{}, updated: make(chan struct{}), bundle: bundle}
	if _, err := wc.rebundleOnce(); err != nil {
		return nil, err
	}
	return wc, nil
}

// rebundleOnce runs a one-shot watcher's bundle and counts it as a generation.
func (wc *WebClientWatcher) rebundleOnce() (bool, error) {
	if err := wc.bundle(); err != nil {
		wc.mu.Lock()
		wc.lastErr = err.Error()
		wc.broadcastLocked()
		wc.mu.Unlock()
		return false, err
	}
	wc.mu.Lock()
	wc.gen++
	wc.lastErr = ""
	wc.broadcastLocked()
	wc.mu.Unlock()
	return true, nil
}
