// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/model"
)

// runlocal.go is the `mxcli run --local` orchestrator: a warm, Docker-free dev
// loop. It keeps a mxbuild --serve process and a standalone runtime hot, so a
// model change rebuilds incrementally (~1s) and is applied by a hot reload_model
// (page/microflow/text) or a runtime restart (entity/view/association) — the
// serve build's restartRequired flag decides which. See
// docs/11-proposals/PROPOSAL_mxcli_dev_warm_loop.md.

// LocalAppInfo is what a running local app exposes to another process: the
// loopback ports it serves on, and the admin password needed to drive its M2EE
// API. The admin password is separate from any application-level credential —
// conflating the two is an authentication failure at the first admin call.
type LocalAppInfo struct {
	AppPort   int
	AdminPort int
	ServePort int
	AdminPass string
	// BootConfig is the update_configuration payload the runtime was started
	// with. A caller wanting to change ONE setting on the running app re-sends
	// this with that key replaced — the admin API has no read-back, so anything
	// not re-sent is simply gone from the configuration.
	BootConfig map[string]any
}

// LocalRunOptions configures RunLocal.
type LocalRunOptions struct {
	// ProjectPath is the .mpr file.
	ProjectPath string
	// ConstantOverrides are the constant values of the configuration this run
	// represents (qualified name -> value), merged over the defaults mxbuild
	// wrote into the deployment. Empty means "every constant keeps its default",
	// which is what a local run always did before — see runconstants.go.
	ConstantOverrides map[string]string
	// JVMArgs are that configuration's JVM options (Java heap maximum, Extra JVM
	// parameters) for the runtime JVM — see LocalRuntimeOptions.JVMArgs.
	JVMArgs []string
	// DeployDir is where the serve Deploy target writes (default <projectDir>/deployment).
	DeployDir string
	// MxBuildPath overrides mxbuild resolution (optional).
	MxBuildPath string
	// AppPort / AdminPort / ServePort default to 8080 / 8090 / 6543.
	AppPort   int
	AdminPort int
	ServePort int
	// ListenAddr is the address the app binds to. Empty means 127.0.0.1, which
	// is loopback-only on purpose. Set it to 0.0.0.0 to let the app be reached
	// from other machines on the network; pair that with a reachable
	// ApplicationRootUrl (--runtime-setting) if the app builds absolute URLs,
	// because the runtime does not derive one (see warnWildcardWithoutRootURL).
	// The M2EE admin API is unaffected and stays on loopback.
	ListenAddr string
	// AdminPass is the M2EE admin password (default is a fixed local-dev value).
	AdminPass string
	// DB is the Postgres the runtime connects to (devcontainer defaults applied).
	DB DBConfig
	// Hub, when set, is the URL of an mxcli tunnel-hub (e.g. https://hub.example.com).
	// The app stays running here; a chisel client reverse-tunnels it out to the hub
	// so it is reachable in a browser at the hub URL. Implies a local run. The
	// runtime boots with ApplicationRootUrl = Hub so the SPA works under that origin.
	Hub string
	// HubSecret is the shared auth secret for the hub ("user:pass"), matching the
	// hub's --secret. Optional but recommended.
	HubSecret string
	// HubKey is a per-user tunnel-hub API key (from `mxcli auth hub login` or
	// MXCLI_HUB_KEY) presented to an authenticated hub as X-Hub-Key; it stamps the
	// preview's owner. Empty for open self-hosted hubs.
	HubKey string
	// Hub identity (multi-tenant hub): these drive the assigned subdomain and the
	// hub overview grouping. Blank Project/Branch are auto-detected from the .mpr
	// name and git.
	HubPrefix   string // optional hostname namespace (org/solution/team/env)
	HubProject  string // override the auto-detected project name
	HubSolution string // grouping for multi-app solutions
	HubBranch   string // override the auto-detected git branch
	HubWorktree string // distinguish worktrees of one branch
	HubSession  string // override the auto-detected Claude Code session id
	// Watch keeps running, rebuilding+applying on every project change.
	Watch bool
	// EnsureDB provisions the local Postgres + app database if missing (otherwise
	// the DB must already exist). Intended for a fresh session / SessionStart boot.
	EnsureDB bool
	// SetupOnly does the idempotent prerequisites (cache mxbuild+runtime, ensure
	// the database) and returns without booting serve/runtime — the non-blocking
	// bring-up a SessionStart hook runs each session. The agent then runs the full
	// (blocking) loop on demand.
	SetupOnly bool
	// PollInterval is how often Watch checks for changes (default 1s).
	PollInterval time.Duration
	// WebClientTimeout bounds one web client bundle build. Zero falls back to
	// $MXCLI_WEB_CLIENT_TIMEOUT, then 5m (see webClientTimeout).
	WebClientTimeout time.Duration
	// BuildTimeout bounds one mxbuild --serve build. Zero falls back to
	// $MXCLI_BUILD_TIMEOUT, then 30m (see serveBuildTimeout).
	BuildTimeout time.Duration
	// StartTimeout bounds the runtime start, after-startup microflow included.
	// Zero falls back to $MXCLI_START_TIMEOUT, then 15m.
	StartTimeout time.Duration
	// Screenshot, when set, captures a PNG of the app after boot and after each
	// applied change (requires the Playwright CLI + a browser).
	Screenshot bool

	// PageCheck prints a text verdict for each target page instead of (or as
	// well as) capturing a PNG. It answers the question a screenshot is usually
	// taken to answer at a fraction of the tokens, and reports console errors,
	// which a picture cannot show. See pagecheck.go and ako/mxcli#614.
	PageCheck bool
	// ScreenshotPath is where the PNG is written (default <projectDir>/.mxcli/run-local.png).
	// With multiple ScreenshotURLs, it is the base name and each page gets a
	// per-page suffix (run-local-<page>.png).
	ScreenshotPath string
	// ScreenshotURLs are the pages to shoot each change: full http(s) URLs, or
	// paths relative to the app root (e.g. "/p/customers"). Empty -> the app root.
	// More than one produces a screenshot set (one PNG per page).
	ScreenshotURLs []string
	// ScreenshotUser/Password log in once (Mendix form auth) and reuse the session
	// for every screenshot, so pages behind login render authenticated.
	ScreenshotUser     string
	ScreenshotPassword string
	// screenshotStorage is the resolved Playwright storage-state file (from login);
	// internal, set during boot.
	screenshotStorage string
	// RuntimeLogPath tees the Mendix runtime's stdout+stderr to a file so the
	// warm loop is debuggable (server stack traces, microflow LOG output).
	// Default <projectDir>/.mxcli/runtime.log; set to "-" to disable. Findings #25.
	RuntimeLogPath string
	// Debug enables the runtime microflow debugger at boot and starts a session,
	// caching its token under <projectDir>/.mxcli so `mxcli debug break/paused/…`
	// (in another terminal, same -p) works immediately. Enabling with no
	// breakpoints does not change runtime behaviour — only a set breakpoint pauses.
	Debug bool
	// DebugPass is the debugger password used when Debug is set (default "mxdebug").
	DebugPass string
	// Metrics registers a Prometheus meter registry at boot; the runtime then
	// serves /prometheus on the admin port. Sugar for a Metrics.Registries setting.
	Metrics bool
	// Trace attaches the bundled OpenTelemetry Java agent (traces → the runtime
	// log via the console exporter) and applies default span filters.
	Trace bool
	// TraceService is OTEL_SERVICE_NAME under --trace (default: the .mpr name).
	TraceService string
	// TraceOTLP, when set, exports traces to this OTLP collector endpoint
	// (e.g. http://127.0.0.1:4318) instead of the console — needed for flame
	// charts, since the console exporter omits timestamps/parent span IDs.
	// Implies Trace.
	TraceOTLP string
	// Env are extra "KEY=value" entries for the runtime JVM (see
	// LocalRuntimeOptions.Env) — how a secret reaches the runtime without being
	// written to disk. `--test-endpoint` passes the test-endpoint token this way.
	Env []string
	// OnReady, when set, is called once the app is serving, with everything a
	// second process needs to drive it. Used by `--test-endpoint` to publish its
	// handshake only after there is something for `mxcli test --attach` to
	// connect to.
	OnReady func(LocalAppInfo)
	// RuntimeSettings are raw "Key=Value" runtime settings merged into the boot
	// update_configuration payload (Value is parsed as JSON, else a string), e.g.
	// 'Metrics.Registries=[{"type":"otlp"}]' or
	// 'OpenTelemetry._RuntimeSpanFilters=["Loop","Gateway"]'.
	RuntimeSettings []string
	// State, when set, is told about every phase of the run — boot, each build
	// generation and its outcome, the exit — and publishes it to
	// .mxcli/run-state.json for `mxcli run status/wait/stop`. Nil-safe.
	State  *RunStateRecorder
	Stdout io.Writer
	Stderr io.Writer
}

// defaultLocalAdminPass is the admin password for a local dev runtime. The admin
// API binds to 127.0.0.1 only, so a fixed value is acceptable for local use.
const defaultLocalAdminPass = "mxcli-local-dev"

func (o *LocalRunOptions) applyDefaults() {
	if o.DeployDir == "" {
		o.DeployDir = filepath.Join(filepath.Dir(o.ProjectPath), "deployment")
	}
	if o.AppPort == 0 {
		o.AppPort = 8080
	}
	if o.AdminPort == 0 {
		o.AdminPort = 8090
	}
	if o.ServePort == 0 {
		o.ServePort = defaultServePort()
	}
	if o.AdminPass == "" {
		o.AdminPass = defaultLocalAdminPass
	}
	if o.PollInterval == 0 {
		o.PollInterval = time.Second
	}
	if o.ScreenshotPath == "" {
		o.ScreenshotPath = filepath.Join(filepath.Dir(o.ProjectPath), ".mxcli", "run-local.png")
	}
	if o.RuntimeLogPath == "" {
		o.RuntimeLogPath = filepath.Join(filepath.Dir(o.ProjectPath), ".mxcli", "runtime.log")
	}
	if o.Debug && o.DebugPass == "" {
		o.DebugPass = "mxdebug"
	}
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
}

// RunDatabase is the database a `run --local` of projectPath connects to, given
// the --db-* flags it was started with: the same defaults the run applies.
func RunDatabase(projectPath string, db DBConfig) (DBConfig, error) {
	o := LocalRunOptions{ProjectPath: projectPath, DB: db}
	if err := o.applyDatabaseDefaults(); err != nil {
		return DBConfig{}, err
	}
	return o.DB, nil
}

// applyDatabaseDefaults validates --db-type and fills the connection settings the
// chosen database needs. It is separate from applyDefaults because it can fail:
// a flag combination that cannot work (--db-type hsqldb with --db-host) is a user
// error, not something to silently normalise away.
func (o *LocalRunOptions) applyDatabaseDefaults() error {
	kind, err := NormalizeDBType(o.DB.Type)
	if err != nil {
		return err
	}
	if o.DB.Name == "" {
		o.DB.Name = deriveDBName(o.ProjectPath)
	}
	// The admin login only provisions; nothing else would use it, so accepting
	// it alone would suggest it had been applied.
	if (o.DB.AdminUser != "" || o.DB.AdminPassword != "") && !o.EnsureDB {
		return fmt.Errorf("--db-admin-user/--db-admin-password are used only by --ensure-db, " +
			"to create the role and database — add --ensure-db")
	}
	if IsFileBasedDBType(kind) {
		// The built-in database is a file: it has no host or credentials, and
		// accepting them would imply a connection that never happens.
		if o.DB.Host != "" || o.DB.User != "" || o.DB.Password != "" {
			return fmt.Errorf("--db-type hsqldb uses the built-in file database and takes no " +
				"--db-host, --db-user or --db-password")
		}
		if o.EnsureDB {
			return fmt.Errorf("--ensure-db provisions PostgreSQL; the built-in HSQLDB database " +
				"needs no provisioning — drop --ensure-db")
		}
		o.DB.Type = RuntimeDatabaseType(kind)
		o.DB.Host, o.DB.User, o.DB.Password = "", "", ""
		return nil
	}
	// PostgreSQL (unchanged behaviour).
	if o.DB.Host == "" {
		o.DB.Host = "127.0.0.1:5432"
	}
	if o.DB.User == "" {
		o.DB.User = "mendix"
	}
	if o.DB.Password == "" {
		o.DB.Password = "mendix"
	}
	o.DB.Type = RuntimeDatabaseType(kind)
	return nil
}

// defaultOtelSpanFilters are the internal runtime spans suppressed under --trace.
// Unfiltered per-activity tracing is ~10x slower; these bring it near baseline
// while keeping the microflow-level spans (findings — OpenTelemetry).
var defaultOtelSpanFilters = []any{"CreateOrChangeVariable", "Loop", "Gateway", "RetrieveFromCache"}

// buildRuntimeSettings turns --metrics/--trace + repeatable --runtime-setting
// Key=Value into the map merged into the boot update_configuration payload. A
// Value that parses as JSON is used as-is; otherwise it is a plain string.
// --metrics adds a Prometheus registry and --trace adds default span filters,
// each unless the corresponding key was already set explicitly.
func buildRuntimeSettings(metrics, trace bool, raw []string) (map[string]any, error) {
	out := map[string]any{}
	for _, s := range raw {
		k, v, err := parseRuntimeSetting(s)
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	if metrics {
		if _, ok := out["Metrics.Registries"]; !ok {
			out["Metrics.Registries"] = []any{map[string]any{"type": "prometheus"}}
		}
	}
	if trace {
		if _, ok := out["OpenTelemetry._RuntimeSpanFilters"]; !ok {
			out["OpenTelemetry._RuntimeSpanFilters"] = defaultOtelSpanFilters
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// scheduledEventExecutionKey is the runtime setting that decides which
// scheduled events run. The runtime's own default is NONE.
const scheduledEventExecutionKey = "ScheduledEventExecution"

// withScheduledEventsDefault makes run --local boot with scheduled events
// running (mendixlabs/mxcli#1528). Without it the runtime default NONE applies
// and an app's scheduled events silently never fire; the only trace is a
// "Synchronizing scheduled events: None" runtime log line. An explicit
// --runtime-setting ScheduledEventExecution=... wins. It returns the settings,
// the effective value, and whether the default was applied.
//
// Only RunLocal calls this: the test runner (StartLocalApp) keeps the runtime
// default so a scheduled event cannot fire in the middle of a test run.
func withScheduledEventsDefault(settings map[string]any) (map[string]any, string, bool) {
	if v, ok := settings[scheduledEventExecutionKey]; ok {
		return settings, fmt.Sprint(v), false
	}
	if settings == nil {
		settings = map[string]any{}
	}
	settings[scheduledEventExecutionKey] = "ALL"
	return settings, "ALL", true
}

// scheduledEventsLine is the start-summary line naming the scheduled-event
// setting. count < 0 means the count is unknown and is left out.
func scheduledEventsLine(value string, defaulted bool, count int) string {
	line := "Scheduled events: " + value
	if count >= 0 {
		line += fmt.Sprintf(" (%d defined)", count)
	}
	if defaulted {
		line += " — override with --runtime-setting ScheduledEventExecution=NONE"
	} else {
		line += " (from --runtime-setting)"
	}
	return line
}

// countScheduledEvents counts the model's scheduled events; -1 when unreadable.
func countScheduledEvents(reader backend.FullBackend) int {
	events, err := reader.ListScheduledEvents()
	if err != nil {
		return -1
	}
	return len(events)
}

// parseRuntimeSetting splits "Key=Value"; Value is parsed as JSON when possible
// (so arrays/objects/numbers/bools pass through typed), else kept as a string.
func parseRuntimeSetting(s string) (string, any, error) {
	i := strings.IndexByte(s, '=')
	if i <= 0 {
		return "", nil, fmt.Errorf("invalid --runtime-setting %q (want Key=Value)", s)
	}
	key := strings.TrimSpace(s[:i])
	rawVal := s[i+1:]
	var v any
	if json.Unmarshal([]byte(rawVal), &v) == nil {
		return key, v, nil
	}
	return key, rawVal, nil
}

// deriveDBName turns a project file name into a safe Postgres database name:
// lowercased, non-alphanumerics collapsed to underscores, leading digit prefixed.
// configuredApplicationRootURL returns the ApplicationRootUrl set on the
// project's server configuration, plus the name of the configuration it came
// from. Empty when no configuration sets one, which is the default.
//
// The model has no "active configuration" marker — Studio Pro remembers the
// selection per developer — so the one named "Default" wins, falling back to
// the first configuration that actually sets a URL. A settings read failure is
// not fatal: the run simply proceeds without a root URL, exactly as before.
func configuredApplicationRootURL(reader backend.FullBackend) (rootURL, configName string) {
	settings, err := reader.GetProjectSettings()
	if err != nil {
		return "", ""
	}
	return applicationRootURLFrom(settings)
}

// applicationRootURLFrom implements the selection rule over already-read
// settings, so it is testable without a project on disk.
func applicationRootURLFrom(settings *model.ProjectSettings) (rootURL, configName string) {
	if settings == nil || settings.Configuration == nil {
		return "", ""
	}
	first, firstName := "", ""
	for _, cfg := range settings.Configuration.Configurations {
		if cfg == nil || cfg.ApplicationRootUrl == "" {
			continue
		}
		if strings.EqualFold(cfg.Name, "Default") {
			return cfg.ApplicationRootUrl, cfg.Name
		}
		if first == "" {
			first, firstName = cfg.ApplicationRootUrl, cfg.Name
		}
	}
	return first, firstName
}

// warnWildcardWithoutRootURL warns when the app binds every interface but
// nothing gives the runtime the URL it is reached at. The runtime does NOT
// derive one from the bind address: measured on 11.12.1,
// Core.getConfiguration().getApplicationRootUrl() is null after a boot with no
// ApplicationRootUrl, under 127.0.0.1 and 0.0.0.0 alike, and is the passed value
// under --runtime-setting. So anything that builds an absolute URL from it
// (OIDC/SAML redirect URIs, links in emails) has no host another machine can
// use, while the app itself answers fine — the client uses relative URLs. A
// warning rather than a refusal: plenty of apps build no absolute URL at all.
func warnWildcardWithoutRootURL(stderr io.Writer, listen string, port int, appRootURL string, settings map[string]any) {
	if !isWildcardListenAddr(listen) || appRootURL != "" {
		return
	}
	if _, ok := settings["ApplicationRootUrl"]; ok {
		return
	}
	fmt.Fprintf(stderr, "Warning: --listen-addr %s with no application root URL — the runtime does not derive one, "+
		"so absolute URLs the app builds from it (SSO redirects, links in emails) have no host another machine can open. "+
		"Pass --runtime-setting ApplicationRootUrl=http://<this-host>:%d/ or set one naming a real host in the configuration.\n",
		listen, port)
}

// customHostRootURL reports whether an ApplicationRootUrl names a host worth
// telling the runtime about.
//
// A blank Mendix app already ships `http://localhost:8080/`, so "set" does not
// mean "chosen". Passing that back would be a behaviour change for every
// existing project — and an actively wrong one under --app-port, where the
// stock value names a port the app is not serving on. A loopback host also adds
// nothing another machine could use. So only a real host name — the case this
// exists for, giving each app in a solution its own name — is honoured.
func customHostRootURL(rootURL string) bool {
	if rootURL == "" {
		return false
	}
	u, err := url.Parse(rootURL)
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "::1" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return false
	}
	return true
}

// urlPort returns the explicit port of a URL, or "" when it has none.
func urlPort(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Port()
}

// DeriveDBName is the local-run database name for a project: the .mpr file name
// lowercased and sanitised to a legal identifier. Exported so callers that boot
// their own local app (e.g. the test runner, which appends a suffix to keep test
// data out of the dev database) derive the same base name.
func DeriveDBName(projectPath string) string { return deriveDBName(projectPath) }

func deriveDBName(projectPath string) string {
	base := strings.TrimSuffix(filepath.Base(projectPath), filepath.Ext(projectPath))
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		return "mxlocal"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "db_" + name
	}
	return name
}

// ensureMxBuildRuntimeSibling makes the downloaded runtime available as a
// runtime/ sibling of the mxbuild cache's modeler/ dir. mxbuild's Deploy/serve
// javac step resolves the Mendix API from there; without it compilation fails
// with "package com.mendix.* does not exist". It is a no-op if the sibling
// already exists (link or real dir). Mirrors ensurePADFiles' link pattern. The
// link is a symlink, or a directory junction when Windows refuses a symlink
// (see linkDir, mendixlabs/mxcli#1286).
func ensureMxBuildRuntimeSibling(version string, w io.Writer) error {
	mxbuildDir, err := MxBuildCacheDir(version)
	if err != nil {
		return err
	}
	dst := filepath.Join(mxbuildDir, "runtime")
	if _, err := os.Stat(dst); err == nil {
		return nil // already present (bundled or linked previously)
	}
	runtimeDir, err := RuntimeCacheDir(version)
	if err != nil {
		return err
	}
	src := filepath.Join(runtimeDir, "runtime")
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("runtime not found at %s (run 'mxcli setup mxbuild' / DownloadRuntime first): %w", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := linkDir(src, dst); err != nil {
		return fmt.Errorf("linking runtime into mxbuild cache: %w", err)
	}
	fmt.Fprintf(w, "  Linked runtime into mxbuild cache: %s -> %s\n", dst, src)
	return nil
}

// pingTCP dials host (host:port) to check reachability within timeout.
func pingTCP(hostPort string, timeout time.Duration) error {
	conn, err := net.DialTimeout("tcp", hostPort, timeout)
	if err != nil {
		return err
	}
	_ = conn.Close()
	return nil
}

// defaultServePort is the `mxbuild --serve` port for a run that did not name
// one, and the fix for a second app refusing to boot beside a first
// (ako/mxcli#2384 M2).
//
// It is 6543 whenever 6543 is free, so the documented default, `run status` and
// every example stay true. When something already answers there — in practice
// another `mxcli run --local` — it is a free ephemeral port instead, because
// nothing outside mxcli connects to this port: the handshake at
// <project>/.mxcli/handshake.json publishes whichever port was chosen, and that
// is how `mxcli test --attach` finds it (testrunner.Handshake.ServePort). An
// attached serve already picks its port this way (freeLoopbackPort).
//
// So a second app boots without being told three port flags. The app and admin
// ports keep refusing a collision, and should: those are the ones a person
// opens in a browser, and adopting another app's runtime is what makes edits
// appear to do nothing (checkTargetPortsFree). A build server cannot do that —
// mxbuild --serve takes the project per request
// (BuildRequest.ProjectFilePath), so it would build the right model — and the
// one real hazard in sharing it, a second app on a DIFFERENT Mendix version
// (serve is started pinned to one mxbuild and JDK, serveOptionsFor), is avoided
// by taking a port of our own rather than by refusing.
//
// An explicit --serve-port is never moved: the caller asked for that port, and
// checkTargetPortsFree still refuses when it is busy.
func defaultServePort() int { return servePortOrFree(documentedServePort) }

// documentedServePort is the serve port in the docs, the skills and every
// example. A run keeps it whenever it can.
const documentedServePort = 6543

// servePortOrFree is defaultServePort over any documented port, so a test can
// exercise it on a port it bound itself rather than on 6543, which a real run
// on this machine may hold.
func servePortOrFree(documented int) int {
	if err := pingTCP(fmt.Sprintf("127.0.0.1:%d", documented), 500*time.Millisecond); err != nil {
		return documented
	}
	if p, err := freeLoopbackPort(); err == nil {
		return p
	}
	// Nothing free to offer: keep the documented port and let
	// checkTargetPortsFree report it, which is a clear message rather than a
	// silent adoption.
	return documented
}

// checkTargetPortsFree refuses to boot when any of the loop's ports is already
// answering, which almost always means a previous `mxcli run --local` (or a
// stray mxbuild --serve / runtime) is still alive. Without this guard the boot
// "succeeds" against the stale process: the readiness probes only check that the
// port answers (StartServe.waitReady / runtime waitAdminReady), so mxcli adopts
// the old serve/runtime, the fresh JVM that failed to bind is torn down by
// defer, and the old process keeps serving stale output — reading exactly like a
// stale cache. Refusing with an actionable message turns that silent failure
// into a clear one. We only *detect* here (never kill): reaping someone else's
// process is the user's call.
func checkTargetPortsFree(o LocalRunOptions) error {
	host := "127.0.0.1"
	type p struct {
		port int
		role string
		flag string
	}
	for _, c := range []p{
		{o.AppPort, "app", "--app-port"},
		{o.AdminPort, "admin API", "--admin-port"},
		{o.ServePort, "mxbuild serve", "--serve-port"},
	} {
		hostPort := fmt.Sprintf("%s:%d", host, c.port)
		if err := pingTCP(hostPort, 500*time.Millisecond); err == nil {
			return fmt.Errorf("port %d (%s) is already in use.\n"+
				"  A stale process is silently adopted otherwise, so edits appear to do nothing (looks like a stale cache — it isn't).\n"+
				"%s"+
				"  Or run on different ports with %s (and --admin-port/--serve-port).",
				c.port, c.role, portCulpritAdvice(c.port, host, o.AppPort), c.flag)
		}
	}
	return nil
}

// webClientSourceMTime returns the newest mtime of the browser-client *source*
// under <deployDir>/web, excluding the rollup output (dist/) and the build log.
// A page/widget/theme edit bumps it (and needs a client re-bundle); a
// microflow/entity-only edit does not. Zero time if web/ is absent.
func webClientSourceMTime(deployDir string) time.Time {
	webDir := filepath.Join(deployDir, "web")
	var newest time.Time
	_ = filepath.WalkDir(webDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "dist" {
				return fs.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest
}

// projectSourceMTime returns the newest mtime of the Mendix model *source*: the
// .mpr file (v1 stores everything here) plus the mprcontents/ document tree (v2).
// It is the change signal for Watch. Watching only the model source — not the
// whole project dir — makes it immune to build-output churn: the serve/mxbuild
// build rewrites theme-cache/, .mendix-cache/, and deployment/ on every run, and
// screenshots land in .mxcli/, none of which must re-trigger the watcher.
func projectSourceMTime(projectPath string) time.Time {
	var newest time.Time
	if fi, err := os.Stat(projectPath); err == nil {
		newest = fi.ModTime()
	}
	mprcontents := filepath.Join(filepath.Dir(projectPath), "mprcontents")
	_ = filepath.WalkDir(mprcontents, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil && info.ModTime().After(newest) {
				newest = info.ModTime()
			}
		}
		return nil
	})
	return newest
}

// themeSourceMTime returns the newest mtime of the app's *theme source* — the
// SCSS/CSS/JS the designer edits under theme/ (app-level: main.scss,
// custom-variables.scss, …) and themesource/<module>/web/ (per-module). These
// live outside the .mpr/mprcontents tree, so projectSourceMTime never sees them;
// without this a theme edit triggers no rebuild even under --watch, and the app
// keeps serving the old styles (the "SCSS cache" symptom — really a missing
// watch). mxbuild --serve recompiles the theme on the next /build, so surfacing
// the edit as a change signal is all that's needed. Walk is mtime-polling (same
// as projectSourceMTime), so it is reliable on container filesystems where
// inotify is not — no watcher fd involved.
func themeSourceMTime(projectPath string) time.Time {
	return themeSourceMTimeExcept(projectPath, nil)
}

func themeSourceMTimeExcept(projectPath string, scaffold buildScaffold) time.Time {
	dir := filepath.Dir(projectPath)
	themesource := filepath.Join(dir, "themesource")
	var newest time.Time
	for _, sub := range []string{"theme", "themesource"} {
		root := filepath.Join(dir, sub)
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".scss", ".css", ".js", ".json":
				info, err := d.Info()
				if err != nil || !info.ModTime().After(newest) {
					return nil
				}
				if len(scaffold) > 0 {
					if rel, rerr := filepath.Rel(themesource, path); rerr == nil {
						folder, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
						if builtAt, ok := scaffold[folder]; ok && !info.ModTime().After(builtAt) {
							return nil
						}
					}
				}
				newest = info.ModTime()
			}
			return nil
		})
	}
	return newest
}

// javaSourceStamps returns the mtime of every file of the app's *Java source*,
// keyed by its project-relative slash path: the .java files under javasource/
// and the .jar files under userlib/ and vendorlib/. These are what mxbuild
// compiles and packages, and none of them is in the model: a Java action's body
// lives only in javasource/<module>/actions/<Name>.java, and `create or modify
// java action` that changes only the body leaves .mpr and mprcontents/ as they
// were (write elision). Without this a body that failed to compile could be
// fixed and never rebuilt — the watch loop kept the failed build until `run
// restart` (RoosterV2 FINDINGS S11) — and a hand edit to a .java file was
// never built at all.
//
// Left out: proxies/ folders and javasource/system/, which every build
// regenerates from the model (a model change already triggers it, and an edit
// there is overwritten).
func javaSourceStamps(projectPath string) map[string]time.Time {
	dir := filepath.Dir(projectPath)
	out := map[string]time.Time{}
	walk := func(sub, ext string) {
		root := filepath.Join(dir, sub)
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if sub == "javasource" && (d.Name() == "proxies" || path == filepath.Join(root, "system")) {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ext) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			if rel, rerr := filepath.Rel(dir, path); rerr == nil {
				out[filepath.ToSlash(rel)] = info.ModTime()
			}
			return nil
		})
	}
	walk("javasource", ".java")
	walk("userlib", ".jar")
	walk("vendorlib", ".jar")
	return out
}

// javaSourceMTimeExcept is the newest mtime of the Java source (see
// javaSourceStamps), leaving out a file the build itself rewrote for as long as
// it is no newer than that build (see buildScaffold.recordJava).
func javaSourceMTimeExcept(projectPath string, scaffold buildScaffold) time.Time {
	var newest time.Time
	for rel, mt := range javaSourceStamps(projectPath) {
		if builtAt, ok := scaffold[rel]; ok && !mt.After(builtAt) {
			continue
		}
		if mt.After(newest) {
			newest = mt
		}
	}
	return newest
}

// sourceMTime is the combined --watch change signal: the newest of the model
// source (projectSourceMTime), the theme source (themeSourceMTime) and the Java
// source (javaSourceStamps). Any of them re-triggers the build.
func sourceMTime(projectPath string) time.Time {
	return sourceMTimeExcept(projectPath, nil)
}

// sourceMTimeExcept is sourceMTime without what a build wrote itself (see
// buildScaffold): the watch loop's change signal.
func sourceMTimeExcept(projectPath string, scaffold buildScaffold) time.Time {
	m := projectSourceMTime(projectPath)
	if t := themeSourceMTimeExcept(projectPath, scaffold); t.After(m) {
		m = t
	}
	if t := javaSourceMTimeExcept(projectPath, scaffold); t.After(m) {
		m = t
	}
	return m
}

// buildScaffold is the theme source a build wrote itself, by themesource/
// module folder: files in that folder no newer than the time are build output.
//
// mxbuild creates themesource/<module>/ (settings.json, design-properties.json,
// main.js, …) for a module that has none. Those are .json/.js files under the
// watched theme source, newer than the boot's baseline, so the watcher took
// them for an edit: `run --test-endpoint` adds the MxTest module, the boot
// build scaffolds themesource/mxtest/, and build #2 followed with nothing
// edited — ~30 s of 404s on dist/pages and a forced client reload
// (ako/mxcli#2033). Only a folder the build CREATED is counted, and only up to
// the build's end, so an edit to an existing theme file during the build, or a
// later edit to the new folder, still rebuilds.
//
// It also holds the Java source a build rewrote (see recordJava), keyed by
// project-relative path ("javasource/…/X.java"); a theme entry is a bare
// folder name, so the two never collide.
type buildScaffold map[string]time.Time

// themeModuleFolders lists the module folders under themesource/.
func themeModuleFolders(projectPath string) map[string]bool {
	out := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(filepath.Dir(projectPath), "themesource"))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() {
			out[e.Name()] = true
		}
	}
	return out
}

// record adds the themesource/ module folders that exist now but were not in
// before — the ones the build that just finished created — with builtAt as the
// time up to which their files are its output.
func (s buildScaffold) record(projectPath string, before map[string]bool, builtAt time.Time) {
	for name := range themeModuleFolders(projectPath) {
		if !before[name] {
			s[name] = builtAt
		}
	}
}

// javaSourceSnapshot is the Java source as a build found it: every file's
// mtime (javaSourceStamps) and, for each .java file, a digest of the code its
// author owns (userJavaCode).
type javaSourceSnapshot struct {
	stamps map[string]time.Time
	code   map[string][sha256.Size]byte
}

// snapshotJavaSource reads the Java source at the start of a build.
func snapshotJavaSource(projectPath string) javaSourceSnapshot {
	snap := javaSourceSnapshot{stamps: javaSourceStamps(projectPath), code: map[string][sha256.Size]byte{}}
	dir := filepath.Dir(projectPath)
	for rel := range snap.stamps {
		if d, ok := userJavaCodeDigest(filepath.Join(dir, filepath.FromSlash(rel))); ok {
			snap.code[rel] = d
		}
	}
	return snap
}

// javaUserSections are the regions of a Mendix-generated Java file that belong
// to its author; mxbuild regenerates everything outside them.
var javaUserSections = [][2]string{
	{"// BEGIN USER CODE", "// END USER CODE"},
	{"// BEGIN EXTRA CODE", "// END EXTRA CODE"},
}

// userJavaCode is the code of a .java file that its author owns: the text of
// its USER CODE and EXTRA CODE sections, or the whole file when it has none (a
// class mxbuild does not generate, which it never rewrites).
func userJavaCode(src string) string {
	var b strings.Builder
	found := false
	for _, sec := range javaUserSections {
		rest := src
		for {
			i := strings.Index(rest, sec[0])
			if i < 0 {
				break
			}
			rest = rest[i+len(sec[0]):]
			j := strings.Index(rest, sec[1])
			if j < 0 {
				break
			}
			found = true
			b.WriteString(rest[:j])
			b.WriteString("\x00")
			rest = rest[j+len(sec[1]):]
		}
	}
	if !found {
		return src
	}
	return b.String()
}

func userJavaCodeDigest(path string) ([sha256.Size]byte, bool) {
	if !strings.EqualFold(filepath.Ext(path), ".java") {
		return [sha256.Size]byte{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256([]byte(userJavaCode(string(data)))), true
}

// recordJava adds the Java source files the build that just finished rewrote
// (before is the snapshot from its start), with builtAt as the time up to which
// they are its output. mxbuild rewrites a Java action's file when the generated
// part around the user code differs from its own template (measured on 11.17.0:
// the boot build rewrote two Marketplace actions, dropping an unused import);
// counted as an edit, that rewrite would follow every such build with another,
// a runtime restart each.
//
// A file whose mtime moved is the build's only when the code its author owns is
// as it was: mxbuild never changes that. An edit to it that lands while the
// build runs used to be recorded here too, so no build followed it and `run
// wait` timed out (ako/mxcli#3108); it is now left for the next tick to build.
func (s buildScaffold) recordJava(projectPath string, before javaSourceSnapshot, builtAt time.Time) {
	dir := filepath.Dir(projectPath)
	for rel, mt := range javaSourceStamps(projectPath) {
		prev, ok := before.stamps[rel]
		if ok && prev.Equal(mt) {
			continue
		}
		if was, known := before.code[rel]; ok && known {
			if now, read := userJavaCodeDigest(filepath.Join(dir, filepath.FromSlash(rel))); read && now != was {
				continue // the author's edit, not the build's rewrite
			}
		}
		s[rel] = builtAt
	}
}

// RunLocal boots the warm local dev loop: resolve tooling, start mxbuild --serve
// and a standalone runtime, do the first build+apply, then (with Watch) rebuild
// and hot-apply on every project change until interrupted.
func RunLocal(opts LocalRunOptions) error {
	opts.applyDefaults()
	if err := opts.applyDatabaseDefaults(); err != nil {
		return err
	}
	w, stderr := opts.Stdout, opts.Stderr
	runStart := time.Now()
	{
		rl := opts.RuntimeLogPath
		if rl == "-" {
			rl = ""
		}
		opts.State.Ports(opts.AppPort, opts.AdminPort, opts.ServePort, rl)
	}

	// 0. Refuse fast if the loop's ports are already taken (a stale run/serve/
	// runtime). Skipped for SetupOnly, which never boots a server. This is the
	// single-instance guard: without it a stale process is silently adopted and
	// keeps serving old output.
	if !opts.SetupOnly {
		if err := checkTargetPortsFree(opts); err != nil {
			return err
		}
	}

	// 1. Detect the project's Mendix version.
	fmt.Fprintln(w, "Detecting project version...")
	reader, err := openReadOnly(opts.ProjectPath)
	if err != nil {
		return fmt.Errorf("opening project: %w", err)
	}
	pv := reader.ProjectVersion()
	// Read the configured application root URL while the project is open — the
	// app's own configuration is where a custom host name belongs (App Settings ->
	// Configurations in Studio Pro, `alter settings` in MDL), versioned with the
	// app rather than repeated on every command line.
	modelRootURL, modelRootConfig := configuredApplicationRootURL(reader)
	// Managed Java dependencies are declared in the model but resolved by a
	// separate step; collect them here so the boot can vendor any that are
	// missing (mxcli-formula1 findings #12).
	declaredJars := declaredJarDependencies(reader)
	scheduledEventCount := countScheduledEvents(reader)
	reader.Disconnect()
	version := pv.ProductVersion
	fmt.Fprintf(w, "  Mendix version: %s\n", version)

	// 2. Ensure mxbuild + runtime are cached, and linked for the serve javac step.
	fmt.Fprintln(w, "Ensuring MxBuild and runtime are available...")
	// Resolve what this host can actually execute: Studio Pro before the cache
	// on macOS/Windows, and honour --mxbuild-path, which the local path used to
	// ignore (#916).
	mxbuildPath, err := ResolveMxBuildForLocal(opts.MxBuildPath, version, w)
	if err != nil {
		return fmt.Errorf("setting up mxbuild: %w", err)
	}
	installPath, err := resolveRuntimeInstall(version, mxbuildPath, w)
	if err != nil {
		return fmt.Errorf("setting up runtime: %w", err)
	}

	// 3. Vendor any declared Java dependency that is not in vendorlib/. MxBuild
	// does not resolve these (a full build emits no dependencies block), so
	// without this the app builds green and throws "no driver found" at runtime.
	// Best-effort: it needs network, and a project whose jars are already
	// vendored — the common case — does no work at all.
	if missing := UnvendoredJarDependencies(filepath.Dir(opts.ProjectPath), declaredJars); len(missing) > 0 {
		fmt.Fprintf(w, "Resolving %d managed Java dependency/dependencies (%s)...\n",
			len(missing), strings.Join(missing, ", "))
		// The mx beside the mxbuild this run builds with: resolving it from the
		// cache instead ran a Linux mx on Windows (ako/mxcli#2800).
		if err := SyncJavaDependencies(opts.ProjectPath, mxBeside(mxbuildPath), version, w); err != nil {
			fmt.Fprintf(stderr, "  Warning: could not resolve Java dependencies: %v\n", err)
			fmt.Fprintln(stderr, "  The app will build, but code needing those jars fails at runtime.")
			fmt.Fprintf(stderr, "  Retry with: mxcli sync-java-deps -p %s\n", opts.ProjectPath)
		}
	}

	// 4. Ensure the database is available. With --ensure-db, provision it (start
	// local Postgres + create the role/db if missing); otherwise just check
	// reachability and point the user at --ensure-db.
	if opts.EnsureDB {
		fmt.Fprintln(w, "Ensuring database...")
		if err := EnsureDatabase(&opts.DB, w); err != nil {
			return fmt.Errorf("ensuring database: %w", err)
		}
	} else if !opts.DB.IsFileBased() {
		if err := pingTCP(opts.DB.Host, 3*time.Second); err != nil {
			return fmt.Errorf("database not reachable at %s: %w\n"+
				"  Pass --ensure-db to provision it, or start Postgres and create the '%s' database (user %q).",
				opts.DB.Host, err, opts.DB.Name, opts.DB.User)
		}
	}

	// Setup-only: prerequisites are ready (mxbuild+runtime cached, database up).
	// Stop here without booting — this is the non-blocking SessionStart bring-up.
	if opts.SetupOnly {
		fmt.Fprintf(w, "Setup complete: MxBuild %s + runtime cached, database %q ready.\n", version, opts.DB.Name)
		fmt.Fprintln(w, "Run 'mxcli run --local -p <app.mpr>' to boot the warm dev loop.")
		return nil
	}

	// 5. Start the warm build server.
	fmt.Fprintln(w, "Starting mxbuild --serve...")
	javaMajor, _ := ProjectJavaMajor(opts.ProjectPath)
	serveOpts := serveOptionsFor(mxbuildPath, version, javaMajor, opts.ServePort)
	serveOpts.BuildTimeout = opts.BuildTimeout
	serve, err := StartServe(serveOpts)
	if err != nil {
		return fmt.Errorf("starting mxbuild serve: %w", err)
	}
	defer serve.Stop()

	// 5. First build (cold — loads the model). The source mtime is taken BEFORE
	// the build: it is what this generation covers, and the watch loop starts
	// from it, so an edit made while the app boots is built on the first tick
	// instead of being folded silently into a baseline taken after the boot.
	bootSource := sourceMTime(opts.ProjectPath)
	opts.State.BuildStarted(1, bootSource)
	fmt.Fprintf(w, "Building (first build is cold: ~10-15s for a small app, minutes for a large one; limit %s)...\n", serveBuildTimeout(opts.BuildTimeout))
	scaffold := buildScaffold{}
	themeBefore := themeModuleFolders(opts.ProjectPath)
	javaBefore := snapshotJavaSource(opts.ProjectPath)
	// Under --watch the client source this build writes and then deletes is
	// kept, so the first change can already build incrementally (ako/mxcli#2150).
	var keep *clientSourceKeep
	if opts.Watch {
		keep = newClientSourceKeep(opts.DeployDir)
		defer keep.Close()
		// From Mendix 11.17.0 mxbuild needs no help; the keep waits unused
		// unless a build proves otherwise (ako/mxcli#2610).
		if keep != nil && !keepNeededFor(version) {
			keep.dormant = true
		}
	}
	stopKeeping := keep.watch()
	build, err := serve.Build(BuildRequest{Target: TargetDeploy, ProjectFilePath: opts.ProjectPath})
	stopKeeping(err == nil && build != nil && build.OK())
	if err != nil {
		return fmt.Errorf("initial build: %w", err)
	}
	scaffold.record(opts.ProjectPath, themeBefore, time.Now())
	scaffold.recordJava(opts.ProjectPath, javaBefore, time.Now())
	opts.State.Scaffold(scaffold)
	if !build.OK() {
		return fmt.Errorf("initial build failed: %s\n%s", build.Message, buildFailureDetail(build))
	}

	// 5b. Bundle the browser client (web/dist). The serve Deploy target writes the
	// client source but not the rollup bundle, so without this the app 404s on
	// /dist/index.js and renders blank. In --watch we keep an incremental bundler
	// hot (warm rollup graph + polling file detection -> ~3-4s re-bundles);
	// otherwise a single one-shot build (~7s cold) suffices.
	var bundler *bundlerSupervisor
	if opts.Watch {
		fmt.Fprintln(w, "Starting incremental web client bundler...")
		// A nil watcher is not a failure: on Mendix 11.14+ mxbuild's serve build
		// writes web/dist itself, so there is no bundler to keep hot. The
		// supervisor is a no-op then, so the watch loop needs no branch.
		watcher, err := StartWebClientWatch(WebClientOptions{DeployDir: opts.DeployDir, MxBuildPath: mxbuildPath, Timeout: opts.WebClientTimeout, Stdout: w})
		if err != nil {
			return fmt.Errorf("starting web client bundler: %w", err)
		}
		// From here on the supervisor owns the bundler: it restarts one that
		// exits and replaces it for a recovery re-bundle (#971), so stop
		// whichever one is current at exit.
		bundler = newBundlerSupervisor(watcher, func() (*WebClientWatcher, error) {
			return StartWebClientWatch(WebClientOptions{DeployDir: opts.DeployDir, MxBuildPath: mxbuildPath, Timeout: opts.WebClientTimeout, Stdout: io.Discard})
		}, w)
		defer bundler.Stop()
	} else {
		fmt.Fprintln(w, "Bundling web client...")
		if err := BuildWebClient(WebClientOptions{DeployDir: opts.DeployDir, MxBuildPath: mxbuildPath, Timeout: opts.WebClientTimeout, Stdout: w}); err != nil {
			return fmt.Errorf("bundling web client: %w", err)
		}
	}

	// 5c. With --hub, register with the hub first (before boot) so we know the
	// assigned public URL — the runtime must boot with ApplicationRootUrl set to it
	// (else the SPA/originURI misbehave across origins). A multi-tenant hub hands
	// back a per-preview subdomain + reverse port; a single-app hub falls back to
	// the hub URL itself.
	var hubReg *HubRegistration
	appRootURL := ""
	if opts.Hub != "" {
		meta := DetectHubMeta(opts.ProjectPath, HubMeta{
			Prefix: opts.HubPrefix, Project: opts.HubProject, Solution: opts.HubSolution,
			Branch: opts.HubBranch, Worktree: opts.HubWorktree, Session: opts.HubSession,
		})
		fmt.Fprintf(w, "Registering with hub %s...\n", opts.Hub)
		hubReg, err = RegisterWithHub(opts.Hub, opts.HubSecret, opts.HubKey, meta, opts.AppPort)
		if err != nil {
			// A failed registration (unreachable hub, stale/rejected key) must cost
			// only the public preview URL — not the whole run. Degrade to a normal
			// local run so the app still boots and is reachable on localhost.
			// (findings #27, #31C)
			fmt.Fprintf(stderr, "Warning: hub registration failed (%v); continuing local-only — the app runs on localhost but has no public preview URL.\n", err)
			if opts.HubKey == "" {
				fmt.Fprintf(stderr, "  hint: this hub requires auth; set MXCLI_HUB_KEY or run 'mxcli auth hub login'.\n")
			}
			hubReg = nil
			err = nil
		} else {
			appRootURL = hubReg.URL
		}
	}

	// No hub URL: fall back to the one configured in the project. This is what
	// makes "give each app its own host name" work for a local run — Mendix needs
	// to know the URL it is reached at to generate absolute URLs (OIDC/SAML
	// redirect URIs, deep links) that point at the host name rather than the
	// listen address. A hub assignment wins, since that URL is the one actually
	// serving the app.
	if appRootURL == "" && customHostRootURL(modelRootURL) {
		appRootURL = modelRootURL
		fmt.Fprintf(w, "Application root URL from configuration %q: %s\n", modelRootConfig, appRootURL)
		if port := urlPort(appRootURL); port != "" && port != fmt.Sprint(opts.AppPort) {
			fmt.Fprintf(stderr, "Warning: configuration %q says port %s but the app is serving on %d — "+
				"absolute URLs will point at %s. Update the configuration or pass --app-port %s.\n",
				modelRootConfig, port, opts.AppPort, appRootURL, port)
		}
	}

	// 6. Boot the runtime against the fresh deployment. Tee the runtime's own
	// stdout/stderr to a log file so server-side errors are debuggable ("-"
	// disables). (findings #25)
	runtimeLog := opts.RuntimeLogPath
	if runtimeLog == "-" {
		runtimeLog = ""
	}
	runtimeSettings, err := buildRuntimeSettings(opts.Metrics, opts.Trace, opts.RuntimeSettings)
	if err != nil {
		return err
	}
	runtimeSettings, schedValue, schedDefaulted := withScheduledEventsDefault(runtimeSettings)
	fmt.Fprintln(w, scheduledEventsLine(schedValue, schedDefaulted, scheduledEventCount))
	warnWildcardWithoutRootURL(stderr, opts.ListenAddr, opts.AppPort, appRootURL, runtimeSettings)
	traceService := opts.TraceService
	if opts.Trace && traceService == "" {
		traceService = strings.TrimSuffix(filepath.Base(opts.ProjectPath), filepath.Ext(opts.ProjectPath))
	}
	rt, err := StartLocalRuntime(LocalRuntimeOptions{
		DeployDir:   opts.DeployDir,
		InstallPath: installPath,
		// JavaHome left empty: StartLocalRuntime resolves a JDK for JavaMajor,
		// which must match what mxbuild compiled the project for.
		JavaMajor:          javaMajor,
		AppPort:            opts.AppPort,
		AdminPort:          opts.AdminPort,
		ListenAddr:         opts.ListenAddr,
		AdminPass:          opts.AdminPass,
		ApplicationRootUrl: appRootURL,
		DB:                 opts.DB,
		RuntimeLogPath:     runtimeLog,
		RuntimeSettings:    runtimeSettings,
		Trace:              opts.Trace,
		TraceServiceName:   traceService,
		TraceOTLPEndpoint:  opts.TraceOTLP,
		ConstantOverrides:  opts.ConstantOverrides,
		JVMArgs:            opts.JVMArgs,
		Env:                opts.Env,
		StartTimeout:       opts.StartTimeout,
		Stdout:             w,
		Stderr:             stderr,
	})
	if err != nil {
		return err
	}
	defer rt.Stop()

	// 6b. The boot's Gradle `package` pass repopulates deployment/web, and when
	// Gradle had work to do it takes dist/ with it — deleting the bundle step 5b
	// wrote seconds ago. Verify after the boot, because before it proves nothing
	// (mxcli-formula1 §35). Costs a stat when the bundle survived.
	if _, err := EnsureWebClientBundle(WebClientOptions{
		DeployDir: opts.DeployDir, MxBuildPath: mxbuildPath, Timeout: opts.WebClientTimeout, Stdout: w,
	}); err != nil {
		// The app is up and its services answer; only the browser is broken. Say so
		// and keep running rather than tearing down a working runtime.
		fmt.Fprintf(stderr, "Warning: %v\n", err)
	}

	if opts.OnReady != nil {
		opts.OnReady(LocalAppInfo{
			AppPort:    opts.AppPort,
			AdminPort:  opts.AdminPort,
			ServePort:  opts.ServePort,
			AdminPass:  opts.AdminPass,
			BootConfig: rt.BootConfig(),
		})
	}
	opts.State.Ready(rt.AppURL(), BuildOutcome{
		Gen: 1, OK: true, Action: "boot", Source: bootSource,
		DurationMs: time.Since(runStart).Milliseconds(),
	})

	fmt.Fprintf(w, "\nApp is running at %s\n", rt.AppURL())
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, u := range networkAppURLs(opts.ListenAddr, opts.AppPort, addrs) {
			fmt.Fprintf(w, "  from the network: %s\n", u)
		}
	}
	// The local runtime boots with the live-preview dev flags (see
	// LocalRuntimeOptions.jvmArgs), so `mxcli oql` can query it directly — and it
	// now defaults to the local admin password, so no M2EE_ADMIN_PASS is needed
	// (findings #36). Neither hint names the admin port: both commands read it,
	// and the password, from the .mxcli/run-local.json that OnReady just
	// published, so a non-default --admin-port needs no flag (ako/mxcli#982).
	fmt.Fprintf(w, "Query data:  mxcli oql -p %s \"SELECT ...\"\n", opts.ProjectPath)
	fmt.Fprintf(w, "Log levels:  mxcli log list -p %s\n", opts.ProjectPath)
	if runtimeLog != "" {
		fmt.Fprintf(w, "Runtime log: %s\n", runtimeLog)
	}
	if opts.Metrics {
		// The Prometheus registry is served from the admin port (loopback).
		fmt.Fprintf(w, "Metrics (Prometheus): http://127.0.0.1:%d/prometheus\n", opts.AdminPort)
	}
	if opts.Trace {
		switch {
		case opts.TraceOTLP != "":
			fmt.Fprintf(w, "Tracing enabled (OpenTelemetry, service %q); spans -> OTLP %s\n", traceService, opts.TraceOTLP)
		case runtimeLog != "":
			fmt.Fprintf(w, "Tracing enabled (OpenTelemetry, service %q); spans -> %s\n", traceService, runtimeLog)
		default:
			fmt.Fprintf(w, "Tracing enabled (OpenTelemetry, service %q); spans go to the console only (pass --runtime-log to capture them, or --trace-otlp <url> for a collector)\n", traceService)
		}
	}

	// 6·debug: --debug enables the microflow debugger and starts a session now, so
	// breakpoints can be set from another terminal without a separate
	// `mxcli debug enable`. No breakpoints exist yet, so nothing pauses; the token
	// is cached under <projectDir>/.mxcli for the `mxcli debug …` commands.
	if opts.Debug {
		dbg := NewDebuggerClient(DebuggerOptions{
			Admin:     rt.m2ee,
			AppURL:    rt.AppURL(),
			DebugPass: opts.DebugPass,
			TokenPath: filepath.Join(filepath.Dir(opts.ProjectPath), ".mxcli", "debug-session.token"),
		})
		if err := dbg.Enable(); err != nil {
			fmt.Fprintf(stderr, "  (debugger not enabled: %v)\n", err)
		} else if _, err := dbg.StartSession(); err != nil {
			fmt.Fprintf(stderr, "  (debugger enabled but starting a session failed: %v)\n", err)
		} else {
			fmt.Fprintf(w, "Debugger enabled. Set a breakpoint from another terminal:\n")
			fmt.Fprintf(w, "  mxcli debug break <Module.Flow> --activity <#n|caption> -p %s\n", opts.ProjectPath)
			// Best-effort: turn the debugger back off on shutdown so a breakpoint
			// can't be left pausing requests. (The runtime dies with the process
			// anyway; this also clears the cached session token.)
			defer func() { _ = dbg.Disable() }()
		}
	}

	// 6a. With --hub, open a reverse tunnel so the app is reachable in a browser at
	// its public URL, and heartbeat so it shows as available in the hub overview.
	// The app stays here; only live HTTP flows through the tunnel (nothing pushed).
	if hubReg != nil {
		tunnel, err := StartTunnel(TunnelOptions{
			HubURL:     hubReg.ControlURL,
			LocalPort:  opts.AppPort,
			RemotePort: hubReg.ReversePort,
			Secret:     hubReg.TunnelAuth,
			PublicURL:  hubReg.URL,
			Stdout:     w,
		})
		if err != nil {
			return fmt.Errorf("starting hub tunnel: %w", err)
		}
		// The heartbeat re-registers if the hub restarts; when that lands on a new
		// reverse port, restart the tunnel to the new port. Guard the handle since
		// the callback runs on the heartbeat goroutine.
		var tunMu sync.Mutex
		defer func() { tunMu.Lock(); tunnel.Stop(); tunMu.Unlock() }()

		hb := StartHeartbeat(hubReg, func(reg *HubRegistration) {
			tunMu.Lock()
			defer tunMu.Unlock()
			tunnel.Stop()
			nt, err := StartTunnel(TunnelOptions{
				HubURL:     reg.ControlURL,
				LocalPort:  opts.AppPort,
				RemotePort: reg.ReversePort,
				Secret:     reg.TunnelAuth,
				PublicURL:  reg.URL,
				Stdout:     w,
			})
			if err != nil {
				fmt.Fprintf(stderr, "hub re-registered but restarting the tunnel failed: %v\n", err)
				return
			}
			tunnel = nt
			fmt.Fprintf(w, "Re-registered with hub after restart; preview available at %s\n", reg.URL)
		})
		defer hb.Stop()

		fmt.Fprintf(w, "Preview available at %s\n", hubReg.URL)
	}

	// 6b. If screenshot auth was requested, log in once and reuse the session for
	// every screenshot (pages behind login render authenticated).
	// --page-check needs the session as much as --screenshot does: without it
	// a secured app answers every page with the sign-in form.
	if (opts.Screenshot || opts.PageCheck) && opts.ScreenshotUser != "" {
		storage := filepath.Join(filepath.Dir(opts.ScreenshotPath), "run-local-storage.json")
		fmt.Fprintf(w, "Logging in as %q for authenticated screenshots...\n", opts.ScreenshotUser)
		if err := LoginAndSaveStorage(LoginOptions{
			AppURL: rt.AppURL(), Username: opts.ScreenshotUser, Password: opts.ScreenshotPassword,
			StoragePath: storage, MxBuildPath: mxbuildPath, RuntimeLogPath: runtimeLog,
		}); err != nil {
			fmt.Fprintf(stderr, "  screenshot login failed (continuing unauthenticated): %v\n", err)
		} else {
			opts.screenshotStorage = storage
		}
	}
	maybeScreenshot(opts, rt)

	// 7. Stay up until interrupted. With --watch, rebuild + hot-apply on every
	// project change; otherwise just keep the runtime serving.
	if opts.Watch {
		return watchAndApply(opts, serve, rt, bundler, mxbuildPath, bootSource, scaffold, keep)
	}
	fmt.Fprintln(w, "(run with --watch to rebuild and hot-apply on changes; Ctrl-C to stop)")
	if waitForInterruptOrExit(rt.Exited()) {
		return runtimeStoppedError(rt)
	}
	fmt.Fprintln(w, "\nShutting down...")
	return nil
}

// runtimeStoppedError reports a runtime that stopped without being asked to.
//
// It is an ERROR, not a message: `run` returning 0 after the app has gone is
// what let a supervisor conclude everything was fine, and what made "the hub URL
// still answers" the only evidence available. A non-zero exit is what any
// supervisor — a shell loop, systemd, a container restart policy — already knows
// how to act on.
//
// The reason is read from the runtime log FILE as well as from the JVM's own
// output: the application log — where the licence's "Maximum run time
// exceeded" is written — reaches only the file subscriber, never stdout
// (ako/mxcli#1542). It travels as RuntimeStoppedError.Reason so the run state
// can record it for `run status`.
func runtimeStoppedError(rt *LocalRuntime) error {
	fileLog := currentRuntimeLog(rt.opts.RuntimeLogPath)
	reason := stopReason(fileLog, filepath.Base(rt.opts.RuntimeLogPath))
	if reason == "" {
		reason = stopReason(rt.Log(), "runtime output")
	}
	detail := ""
	if long := runtimeExitReason(rt.Log() + "\n" + fileLog); long != "" {
		detail = "\n  " + long
	} else if reason != "" {
		detail = "\n  " + reason
	}
	if err := rt.ExitErr(); err != nil {
		detail += "\n  the runtime process exited with: " + err.Error()
	}
	return &RuntimeStoppedError{Reason: reason, msg: fmt.Sprintf("the app stopped: the Mendix runtime is no longer running%s\n"+
		"  mxcli is exiting rather than staying up over a dead app — a tunnel or reverse proxy\n"+
		"  keeps answering after the runtime is gone, so \"the URL responds\" is not evidence\n"+
		"  the app is alive. Restart it: mxcli run restart -p <app.mpr>, or re-run.", detail)}
}

// maybeScreenshot captures the app (best-effort) when --screenshot is set. A
// failure is reported but never aborts the loop — the app is still running.
func maybeScreenshot(opts LocalRunOptions, rt *LocalRuntime) {
	// The text verdict is printed whenever either flag asks for it: with
	// --page-check alone it is the whole output, and alongside --screenshot it
	// means the PNG does not have to be opened to learn whether the page
	// rendered (ako/mxcli#614).
	if opts.PageCheck {
		reportPageChecks(opts, rt)
	}
	if !opts.Screenshot {
		return
	}
	if err := os.MkdirAll(filepath.Dir(opts.ScreenshotPath), 0o755); err != nil {
		fmt.Fprintf(opts.Stderr, "  screenshot skipped: %v\n", err)
		return
	}
	// Empty list -> the app root; multiple pages -> a screenshot set (one PNG each).
	targets := opts.ScreenshotURLs
	if len(targets) == 0 {
		targets = []string{""}
	}
	multi := len(targets) > 1
	for _, t := range targets {
		out := opts.ScreenshotPath
		if multi {
			out = screenshotOutName(opts.ScreenshotPath, t)
		}
		if err := CaptureScreenshot(ScreenshotOptions{
			URL:      resolveScreenshotURL(rt.AppURL(), t),
			OutPath:  out,
			WaitMs:   4000,
			FullPage: true,
			Viewport: "1280,800",
			Storage:  opts.screenshotStorage,
		}); err != nil {
			fmt.Fprintf(opts.Stderr, "  screenshot skipped (%s): %v\n", pageLabel(t), err)
			continue
		}
		fmt.Fprintf(opts.Stdout, "  screenshot -> %s\n", out)
	}
}

// resolveScreenshotURL resolves a --screenshot-url value against the app root:
// empty -> the root; a full http(s) URL -> as-is; anything else -> treated as a
// path relative to the app root (so "/p/customers" deep-links a specific page).
func resolveScreenshotURL(appURL, urlOrPath string) string {
	if urlOrPath == "" {
		return appURL
	}
	if strings.HasPrefix(urlOrPath, "http://") || strings.HasPrefix(urlOrPath, "https://") {
		return urlOrPath
	}
	return strings.TrimRight(appURL, "/") + "/" + strings.TrimLeft(urlOrPath, "/")
}

// pageLabel is a short human label for a screenshot target ("home" for the root).
func pageLabel(urlOrPath string) string {
	if urlOrPath == "" {
		return "home"
	}
	return urlOrPath
}

// screenshotOutName derives a per-page output path from the base path and a
// target, so a screenshot set writes distinct files: run-local.png +
// "/p/customers" -> run-local-p-customers.png; the app root -> run-local-home.png.
func screenshotOutName(basePath, urlOrPath string) string {
	ext := filepath.Ext(basePath)             // ".png"
	stem := strings.TrimSuffix(basePath, ext) // ".../run-local"
	slug := slugifyPage(urlOrPath)
	return stem + "-" + slug + ext
}

// slugifyPage turns a page URL/path into a filesystem-safe slug.
func slugifyPage(urlOrPath string) string {
	s := urlOrPath
	// Drop scheme://host for full URLs, keep the path.
	if i := strings.Index(s, "://"); i >= 0 {
		if j := strings.IndexByte(s[i+3:], '/'); j >= 0 {
			s = s[i+3+j:]
		} else {
			s = ""
		}
	}
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	// collapse runs of '-'
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	if slug == "" {
		return "home"
	}
	return slug
}

// resolveRuntimeInstall returns the directory to use as MX_INSTALL_PATH (its
// runtime/ child holds the launcher and Mendix libraries), downloading the
// runtime only when nothing usable is cached. It also makes the runtime visible
// to mxbuild's serve javac step as a runtime/ sibling of modeler/.
//
// Preference order:
//  0. the install the chosen mxbuild belongs to, when that is not mxcli's cache
//     and carries a runtime/ (Studio Pro, or a --mxbuild-path install);
//  1. the dedicated runtime cache (~/.mxcli/runtime/{v}), if it has the launcher;
//  2. a runtime/ already inside the mxbuild cache (bundled or previously linked);
//  3. download the runtime, then link it into the mxbuild cache.
//
// Step 0 is ako/mxcli#2800: on Windows with Studio Pro's mxbuild the runtime
// still came from the cache, an incomplete CDN copy there failed to start
// (NoClassDefFoundError), and with any cached runtime UnitTesting's remote API
// stayed off, because it looks for a modeler/ beside the runtime and the cache
// has none. Studio Pro's own runtime is the one it runs its apps on.
func resolveRuntimeInstall(version, mxbuildPath string, w io.Writer) (string, error) {
	if install := runtimeInstallOf(mxbuildPath); install != "" {
		fmt.Fprintf(w, "  Using the Mendix runtime of %s\n", install)
		return install, nil
	}
	if p := CachedRuntimePath(version); p != "" {
		if err := ensureMxBuildRuntimeSibling(version, w); err != nil {
			return "", err
		}
		return p, nil
	}
	mxbuildDir, err := MxBuildCacheDir(version)
	if err != nil {
		return "", err
	}
	launcher := filepath.Join(mxbuildDir, "runtime", "launcher", "runtimelauncher.jar")
	if fi, err := os.Stat(launcher); err == nil && !fi.IsDir() {
		// The mxbuild cache already carries a usable runtime/; use it directly.
		return mxbuildDir, nil
	}
	if _, err := DownloadRuntime(version, w); err != nil {
		return "", err
	}
	if err := ensureMxBuildRuntimeSibling(version, w); err != nil {
		return "", err
	}
	return CachedRuntimePath(version), nil
}

// runtimeInstallOf returns the install directory of an mxbuild at
// <install>/modeler/mxbuild when that install carries a runtime and is not in
// mxcli's own cache, or "". The cache keeps its own order in
// resolveRuntimeInstall.
func runtimeInstallOf(mxbuildPath string) string {
	if mxbuildPath == "" {
		return ""
	}
	modeler := filepath.Dir(mxbuildPath)
	if !strings.EqualFold(filepath.Base(modeler), "modeler") {
		return ""
	}
	install := filepath.Dir(modeler)
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(filepath.Join(home, ".mxcli"), install); err == nil && filepath.IsLocal(rel) {
			return ""
		}
	}
	launcher := filepath.Join(install, "runtime", "launcher", "runtimelauncher.jar")
	if fi, err := os.Stat(launcher); err != nil || fi.IsDir() {
		return ""
	}
	return install
}

// waitForInterruptOrExit blocks until the process receives SIGINT or SIGTERM, or
// the runtime stops on its own. It returns true when the runtime was the cause.
//
// Waiting on the signal ALONE is what turned a runtime that terminated itself
// into an eight-hour outage nobody was told about: the hub tunnel outlives the
// app, so the preview URL kept answering while `mxcli run` sat here (see
// mxcli-formula1 FINDINGS §60). The local runtime has a bounded lifetime by
// design — its development licence has a maximum run time — so this is the
// expected ending of a long run, not an edge case.
//
// A nil exited channel (no runtime to watch) blocks forever, which is what a
// nil channel does and the right answer here.
func waitForInterruptOrExit(exited <-chan struct{}) (runtimeStopped bool) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	select {
	case <-sigCh:
		return false
	case <-exited:
		return true
	}
}

// clientProbeWindow bounds how long ensureClientServed waits for the app to serve
// the freshly-restarted bundle before treating it as missing. A var so tests can
// shrink it.
var clientProbeWindow = 5 * time.Second

// clientBundlePresent reports whether the rollup output exists on disk.
func clientBundlePresent(deployDir string) bool {
	_, err := os.Stat(filepath.Join(deployDir, "web", "dist", "index.js"))
	return err == nil
}

// clientBundleServed reports whether the app actually serves /dist/index.js with
// a 200 (the runtime 404s it when the bundle is missing, rendering only the
// <noscript> shell). appURL is expected to end with "/".
func clientBundleServed(appURL string) bool {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(appURL + "dist/index.js")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

// clientBundleServedWithin polls clientBundleServed until it succeeds or the
// window elapses (the just-restarted runtime may need a beat before static
// serving is live).
func clientBundleServedWithin(appURL string, window time.Duration) bool {
	deadline := time.Now().Add(window)
	for {
		if clientBundleServed(appURL) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// ensureClientServed guarantees the browser bundle is actually being served after
// an apply, recovering if it is not. Under --watch, a structural model change has
// the serve Deploy build rewrite web/ source and clear web/dist, while the
// incremental bundler may report "success" for an intermediate bundle that does
// not match the final source — so the restarted runtime can end up 404ing
// /dist/index.js and booting only the <noscript> shell. When the bundle is not
// present+served, fall back to the reliable synchronous one-shot bundle (the same
// path the non-watch boot uses) and re-probe. A no-op when the bundle is already
// served (a pure model reload never touches web/dist).
//
// rebundle performs the recovery bundle. Under --watch it must be the bundler
// supervisor's (see clientRebundler): a one-shot here ran a second rollup on
// web/dist alongside the incremental watcher (#971).
func ensureClientServed(deployDir, appURL string, rebundle func() error, out io.Writer) error {
	// Nothing below applies to the classic (Dojo) client: it has no bundle, no
	// chunks, and never serves /dist/index.js. Fixing only the boot path would
	// have moved this failure to every applied change under --watch rather than
	// removing it (#1123).
	if planWebClient(deployDir) == webClientClassic {
		return nil
	}
	// A dangling chunk is checked FIRST, because the index.js probe cannot see it:
	// the entry point is served with a 200 while a chunk it imports is missing, so
	// the apply is reported as successful and the page dies in the browser with
	// the runtime's generic error dialog. See danglingClientChunks.
	if dangling := danglingClientChunks(deployDir); len(dangling) > 0 {
		fmt.Fprintf(out, "  client bundle inconsistent — index.js imports %d chunk(s) that are not on disk (%s); re-bundling web client...\n",
			len(dangling), strings.Join(dangling, ", "))
		if err := rebundle(); err != nil {
			return fmt.Errorf("web client re-bundle: %w", err)
		}
		if still := danglingClientChunks(deployDir); len(still) > 0 {
			return fmt.Errorf("client bundle still references missing chunks after re-bundle: %s",
				strings.Join(still, ", "))
		}
	}
	// A page module with no bundled chunk is likewise invisible to the index.js
	// probe: pages are loaded by dynamic import. A one-shot bundle re-globs
	// web/pages and emits it. See missingPageChunks.
	if _, err := recoverMissingPages(deployDir, rebundle, out); err != nil {
		return fmt.Errorf("web client re-bundle: %w", err)
	}
	if clientBundlePresent(deployDir) && clientBundleServedWithin(appURL, clientProbeWindow) {
		return nil
	}
	fmt.Fprintln(out, "  /dist/index.js not served after apply; re-bundling web client...")
	if err := rebundle(); err != nil {
		return fmt.Errorf("web client re-bundle: %w", err)
	}
	if !clientBundleServedWithin(appURL, clientProbeWindow) {
		return fmt.Errorf("web/dist/index.js still not served after re-bundle")
	}
	return nil
}

// sourceSettleWindow is how long the model source must stop changing before a
// rebuild starts. Two poll intervals: long enough that the gaps between an
// exec's individual unit writes do not read as "finished", short enough that a
// single editor save still rebuilds promptly.
const sourceSettleWindow = 2

// settleSource waits until the model source stops changing, and returns the
// mtime it settled at (or the zero time if interrupted).
//
// The wait is unbounded on purpose: a long exec is exactly the case this exists
// for, and rebuilding a project mid-write is worse than rebuilding it late. It
// returns as soon as the source has been quiet for sourceSettleWindow polls, so
// an ordinary single-file save costs one extra poll.
func settleSource(source func() time.Time, seen time.Time, poll time.Duration, sigCh <-chan os.Signal) time.Time {
	return settleSourceWith(source, seen, sigCh, func() <-chan time.Time { return time.After(poll) })
}

// settleSourceWith is settleSource with the poll timer injected, so a test can
// assert how many polls a quiet source costs rather than how long it took.
//
// The distinction is not cosmetic. `tick` is a LOWER bound — time.After
// guarantees at least the duration and says nothing about the upper one — so a
// test that bounds elapsed wall-clock as a multiple of it fails on a loaded CI
// runner with no defect present, which is what this seam exists to stop.
// Each call must return a freshly-armed channel: the window is "quiet for N
// consecutive polls", so reusing one channel would collapse the wait.
func settleSourceWith(source func() time.Time, seen time.Time, sigCh <-chan os.Signal, tick func() <-chan time.Time) time.Time {
	quiet := 0
	for {
		select {
		case <-sigCh:
			return time.Time{}
		case <-tick():
		}
		now := source()
		if now.After(seen) {
			seen = now
			quiet = 0
			continue
		}
		if quiet++; quiet >= sourceSettleWindow {
			return seen
		}
	}
}

// watchAndApply polls the project for changes and applies each rebuild until the
// user interrupts (Ctrl-C). StartLocalRuntime already resolved the JVM; here we
// only rebuild via serve and let the RuntimeController decide reload vs restart.
//
// bootSource is the source mtime the boot build was made from; the loop starts
// from it so a change made during the boot is not lost (see RunLocal).
//
// scaffold is the theme source builds wrote themselves, which is not a change
// (see buildScaffold); each rebuild adds to it.
func watchAndApply(opts LocalRunOptions, serve *ServeServer, rt *LocalRuntime, bundler *bundlerSupervisor, mxbuildPath string, bootSource time.Time, scaffold buildScaffold, keep *clientSourceKeep) error {
	w := opts.Stdout
	// Every recovery re-bundle goes through the supervisor under --watch, so a
	// one-shot never runs alongside the incremental bundler (#971).
	rebundle := clientRebundler(bundler, WebClientOptions{
		DeployDir: opts.DeployDir, MxBuildPath: mxbuildPath, Timeout: opts.WebClientTimeout, Stdout: opts.Stdout,
	})

	builds := &serveRecovery{serve: serve, deployDir: opts.DeployDir, out: w, keep: keep}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	fmt.Fprintln(w, "Watching model, theme and Java source for changes (serving build #1; Ctrl-C to stop)...")
	last := bootSource
	// gen is the served build generation — a monotonic counter surfaced on every
	// apply so "did my change take?" is answerable from the log without guessing.
	// The initial boot build is generation 1.
	gen := 1
	holds := &watchHoldGate{projectPath: opts.ProjectPath}
	holdAnnounced := false
	resync := false
	resyncDigest := "" // the model a resync puts back (holdResync)
	// The app's Java as the runtime started with it: a build that changed it is
	// applied as a restart even when mxbuild says reload (running_java.go).
	javaRunning := newRunningJava(opts.DeployDir)
	// The loop wakes at the writer-signal interval and looks at the source only
	// every PollInterval, unless a writer has just said it is done
	// (watchwriter.go).
	writers := newWatchWriterGate(opts.ProjectPath)
	writerDone := false
	wake := min(opts.PollInterval, watchWriterPoll)
	nextScan := time.Now().Add(opts.PollInterval)
	ticker := time.NewTicker(wake)
	defer ticker.Stop()

	for {
		select {
		case <-sigCh:
			fmt.Fprintln(w, "\nShutting down...")
			return nil
		case <-rt.Exited():
			// Same reason as the non-watch path: a runtime that stops on its own
			// must end the run rather than leave it watching for edits to apply
			// to nothing (FINDINGS §60). A restart the controller performs
			// re-arms this channel, so only an unasked-for exit lands here.
			return runtimeStoppedError(rt)
		case <-ticker.C:
			// An mxcli command that is writing the model says so: nothing is
			// built while it is at work, and its change is built as soon as it
			// is done instead of after the settle.
			writing, finished := writers.poll()
			if writing {
				continue
			}
			writerDone = writerDone || finished
			if !writerDone && time.Now().Before(nextScan) {
				continue
			}
			nextScan = time.Now().Add(opts.PollInterval)
			source := func() time.Time { return sourceMTimeExcept(opts.ProjectPath, scaffold) }
			now := source()
			// Another mxcli process (a `test --attach`) may be changing the
			// project and putting it back: wait for it, then build only if the
			// model did not come back as it was (watchhold.go).
			switch verdict, hold := holds.tick(last); verdict {
			case holdWait:
				if !holdAnnounced {
					fmt.Fprintf(w, "  a test run (pid %d) is changing the project; not rebuilding until it is done\n", hold.PID)
					opts.State.Held(hold.PID)
					holdAnnounced = true
				}
				continue
			case holdAbsorbed:
				fmt.Fprintf(w, "  the test run (pid %d) is done and the model is as it was before it; nothing to rebuild\n", hold.PID)
				opts.State.Held(0)
				opts.State.Covered(now)
				holdAnnounced = false
				last = now
				continue
			case holdReleased:
				fmt.Fprintf(w, "  the test run (pid %d) is done; the model changed meanwhile, so rebuilding\n", hold.PID)
				opts.State.Held(0)
				holdAnnounced = false
			case holdResync:
				// The model is the one this app serves, but the test run's build
				// replaced the deployment both share; build it back now, as a
				// reload, rather than leave the next apply to find it.
				fmt.Fprintf(w, "  the test run (pid %d) is done; it rebuilt the shared deployment, so building this app's back\n", hold.PID)
				opts.State.Held(0)
				holdAnnounced = false
				resync = true
				resyncDigest = hold.Digest
			}
			settled := writerDone
			writerDone = false
			if !now.After(last) && !resync {
				continue
			}
			resyncing := resync
			resync = false
			// Wait for the writer to finish before reading the model.
			//
			// An `mxcli exec` of a real script rewrites the .mpr and many
			// mprcontents/*.mxunit files over several seconds. Building on the
			// first mtime bump deploys whatever happens to be on disk at that
			// instant — a half-applied model — and the escape hatch used to be
			// "run the script again". Byte-idempotent exec closed that: the
			// second run writes nothing, so nothing re-triggers the watcher and
			// the stale build is what you are left with, with no way out the tool
			// offers. Settling first means the watcher can only ever observe a
			// model that has stopped changing.
			//
			// A writer that announced itself and has finished is the exception:
			// the model has stopped changing because the writer says so.
			if !settled {
				now = settleSource(source, now, opts.PollInterval, sigCh)
			}
			if now.IsZero() {
				// Interrupted while settling.
				fmt.Fprintln(w, "\nShutting down...")
				return nil
			}
			// Only a build that puts the app's own deployment back is applied
			// as a reload whatever mxbuild says; one that also carries a change,
			// made while settling, is not (applyAfterResync). The model is
			// compared by content: the test run rewrote its files on the way in
			// and out, so their times have moved although nothing changed.
			resyncOnly := false
			if resyncing {
				d, err := ModelDigest(opts.ProjectPath)
				resyncOnly = err == nil && d == resyncDigest
			}
			last = now
			gen++
			fmt.Fprintf(w, "Change detected, rebuilding (build #%d)...\n", gen)
			start := time.Now()
			opts.State.BuildStarted(gen, now)
			// fail records this generation's failure for `mxcli run wait`. Every
			// path below that gives up on the change must call it: a waiter is
			// released only by an outcome, so a silent `continue` is a hang.
			fail := func(stage, msg string, errs []string) {
				opts.State.BuildFinished(BuildOutcome{
					Gen: gen, OK: false, Action: stage, Message: msg, Errors: errs,
					Source: now, DurationMs: time.Since(start).Milliseconds(),
				})
			}

			// A bundler that exited since the last change is restarted here
			// rather than waited on: waiting on a dead one failed every later
			// change with "watcher exited" until `run --local` was restarted
			// (#971). Its first build bundles the current source, so whatever it
			// missed while down is in it.
			bundled, err := bundler.EnsureAlive()
			if err != nil {
				fmt.Fprintf(opts.Stderr, "  %v\n", err)
			}

			// Capture the client-bundle generation and the web-source mtime before
			// the serve build, so we can tell whether the change plausibly touched
			// client source and, if so, wait for the incremental re-bundle.
			genBefore := bundler.Generation()
			webBefore := webClientSourceMTime(opts.DeployDir)

			// On Windows the bundler's working directory pins deployment/web, so a
			// change that makes mxbuild recreate web/ (a domain model change) fails
			// until the bundler lets go; the supervisor stops it, rebuilds, and
			// starts a fresh one on the new web/ (#1342).
			// The build goes through serveRecovery, which restarts mxbuild --serve
			// when a build leaves state only a fresh process clears — e.g. an
			// "applied" reload whose dist/ lost every page (mendixlabs/mxcli#1580).
			themeBefore := themeModuleFolders(opts.ProjectPath)
			javaBefore := snapshotJavaSource(opts.ProjectPath)
			build, freshBundle, err := bundler.BuildReleasingWebDir(func() (*BuildResult, error) {
				return builds.Build(BuildRequest{Target: TargetDeploy, ProjectFilePath: opts.ProjectPath})
			})
			// A module created since the last build gets its theme scaffold now.
			// and a build that rewrote a Java action's generated part wrote it.
			scaffold.record(opts.ProjectPath, themeBefore, time.Now())
			scaffold.recordJava(opts.ProjectPath, javaBefore, time.Now())
			opts.State.Scaffold(scaffold)
			// A change that landed while mxbuild built is one its serve process
			// now takes as built: the follow-up build this change triggers goes
			// to a fresh process (ako/mxcli#3139, #3110). Only after the
			// scaffold is recorded, so the build's own rewrites do not count.
			if source().After(now) {
				builds.EditedDuringBuild()
			}
			if err != nil {
				fmt.Fprintf(opts.Stderr, "  build error: %v\n", err)
				fail("build", err.Error(), nil)
				continue
			}
			bundled = bundled || freshBundle
			if !build.OK() {
				// Surface the full serve response, not just the generic message —
				// it carries the real detail (e.g. the SCSS compiler's
				// "Expected expression. _x.scss 180:35" or which model errors),
				// matching the cold-build path. (findings #15, #23)
				fmt.Fprintf(opts.Stderr, "  build failed: %s\n", build.Message)
				if raw := strings.TrimSpace(string(build.Raw)); raw != "" && raw != build.Message {
					fmt.Fprintf(opts.Stderr, "    %s\n", raw)
				}
				// One failure shape is not the user's model: on Mendix 11.14+ the
				// first build in a serve process does not leave the deployment in a
				// state its own incremental build can continue from, so every rebuild
				// fails on paths inside deployment/ and reads as a corrupt deployment.
				hint := legacyClientBuildHint(opts.DeployDir, build.Message, string(build.Raw))
				fmt.Fprint(opts.Stderr, hint)
				fail("build", build.Message, buildErrorLines(build, hint))
				continue
			}
			// If the serve build touched web/ source, wait (briefly) for the
			// incremental bundler to re-bundle. WaitForRebuild settles out cleanly if
			// no rebuild materializes (the touched file isn't a rollup input — e.g. a
			// microflow edit that rewrites a web metadata file but no page/widget), so
			// this never hangs. A pure model change skips the wait entirely, and so
			// does a build after which a fresh bundler already bundled everything.
			if !freshBundle && webClientSourceMTime(opts.DeployDir).After(webBefore) {
				// Detection is a reliable ~1s with polling, so a 2.5s settle is ample
				// margin to catch a rebuild that's going to start, while keeping the
				// no-rebuild case (a model edit that only grazed web/) snappy.
				rebuilt, err := bundler.AwaitRebuild(genBefore, 2500*time.Millisecond, 90*time.Second, opts.Stderr)
				if err != nil {
					fmt.Fprintf(opts.Stderr, "  web client rebuild failed: %v\n", err)
					fail("client", "web client rebuild failed: "+err.Error(), nil)
					continue
				}
				bundled = bundled || rebuilt
			}
			// The incremental bundler never picks up a page added after it
			// started (mxbuild's pages plugin globs once), so a new page would
			// 404 in the browser while everything above reports success. A fresh
			// bundler re-globs. Only meaningful with a live watcher; without one,
			// ensureClientServed's one-shot covers the same check.
			if bundler.Wanted() {
				restarted, err := recoverMissingPages(opts.DeployDir, bundler.Restart, w)
				if err != nil {
					fmt.Fprintf(opts.Stderr, "  %v\n", err)
					fail("client", err.Error(), nil)
					continue
				}
				bundled = bundled || restarted
			}

			if resyncOnly {
				build = applyAfterResync(build)
			}
			if b := javaRunning.restartFor(build); b != build {
				fmt.Fprintln(w, "  this build changed the app's Java classes, which a reload cannot load; restarting the runtime")
				build = b
			}
			action, err := rt.Controller().ApplyBuild(build, rt.Restart)
			if err == nil && action == ActionRestart {
				javaRunning.restarted()
			}
			if err != nil {
				fmt.Fprintf(opts.Stderr, "  apply (%s) failed: %v\n", action, err)
				fail(action.String(), err.Error(), nil)
				continue
			}
			if note := sessionNotice(action); note != "" {
				fmt.Fprintln(w, note)
			}
			// Gate the "applied" report on the browser bundle actually being served:
			// a structural change can leave the restarted runtime 404ing
			// /dist/index.js (see ensureClientServed). This recovers before we tell
			// the user the build is live.
			if err := ensureClientServed(opts.DeployDir, rt.AppURL(), rebundle, opts.Stdout); err != nil {
				fmt.Fprintf(opts.Stderr, "  client bundle not served after apply: %v\n", err)
				fail("client", "client bundle not served after apply: "+err.Error(), nil)
				continue
			}
			client := ""
			if bundled {
				client = fmt.Sprintf(", client re-bundled (gen %d)", bundler.Generation())
			}
			fmt.Fprintf(w, "  build #%d applied via %s in %s%s -> %s\n", gen, action, time.Since(start).Round(time.Millisecond), client, rt.AppURL())
			opts.State.BuildFinished(BuildOutcome{
				Gen: gen, OK: true, Action: action.String(), Source: now,
				DurationMs: time.Since(start).Milliseconds(),
			})
			maybeScreenshot(opts, rt)
			// The baseline stays at the mtime this build settled on. Moving it to
			// "now" here — as this loop used to, under a comment claiming the
			// opposite — swallowed any edit made while the build was applying: the
			// next tick saw nothing newer than the refreshed baseline, so the edit
			// was never built (measured: an exec during a restart-apply on 11.13,
			// no rebuild in 45s). The build writes nothing under the watched model
			// and theme source, so keeping the settled baseline cannot loop.
		}
	}
}

// sessionNotice is the line printed after an apply that restarted the runtime:
// a restart drops every browser session, which a reload does not, and a browser
// test that is not told so fails on a login page it did not expect (#971).
func sessionNotice(action ApplyAction) string {
	if action != ActionRestart {
		return ""
	}
	return "  runtime restarted for this change — browser sessions were dropped; log in again"
}

// declaredJarDependencies collects the managed Java dependency coordinates the
// model declares, across every module.
func declaredJarDependencies(reader backend.FullBackend) []JarDependencyRef {
	all, err := reader.ListModuleSettings()
	if err != nil {
		return nil
	}
	var out []JarDependencyRef
	for _, ms := range all {
		if ms == nil {
			continue
		}
		for _, d := range ms.JarDependencies {
			out = append(out, JarDependencyRef{
				Group: d.GroupID, Artifact: d.ArtifactID, Version: d.Version,
			})
		}
	}
	return out
}

// reportPageChecks prints one verdict line per target page.
func reportPageChecks(opts LocalRunOptions, rt *LocalRuntime) {
	targets := opts.ScreenshotURLs
	if len(targets) == 0 {
		targets = []string{""}
	}
	// One browser for the whole set; the same probe `mxcli playwright check` uses.
	pages := make([]PageTarget, len(targets))
	for i, t := range targets {
		pages[i] = PageTarget{URL: resolveScreenshotURL(rt.AppURL(), t)}
	}
	// WaitMs is left to the probe's default: a cap that a page settling sooner
	// does not pay, and long enough for the first data source of a cold runtime.
	sigs, err := ProbePages(ProbeOptions{Pages: pages, Storage: opts.screenshotStorage})
	if err != nil {
		fmt.Fprintf(opts.Stderr, "  page check skipped: %v\n", err)
		return
	}
	for i, sig := range sigs {
		fmt.Fprint(opts.Stdout, "  "+formatPageVerdict(pageLabel(targets[i]), sig))
	}
}
