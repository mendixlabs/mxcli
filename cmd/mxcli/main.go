// SPDX-License-Identifier: Apache-2.0

// mxcli is a command-line interface for working with Mendix projects using MDL syntax.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/diaglog"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	mpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
	"github.com/spf13/cobra"
)

var (
	version   = "0.1.0"
	Version   = ""
	BuildTime = ""
)

const warningBanner = "WARNING: This is a vibe-coded PoC, alpha quality, use with caution.\n"

func main() {
	// Show warning banner unless --quiet, -q, --help, -h, or --version is passed
	if !shouldSuppressWarning() {
		fmt.Fprint(os.Stderr, warningBanner)
		// The first command on a project (after an upgrade, or on a fresh
		// clone) opens every unit file to build the unit index; say so
		// rather than stall unexplained (ako/mxcli#1806).
		mpr.ColdUnitIndexNotice = os.Stderr
		mpr.PackagedModuleNotice = os.Stderr
	}

	// Open the process session before cobra sees argv. Cobra validates a
	// command's Args before any hook runs, so a session started from
	// PersistentPreRun missed every run with the wrong number of arguments
	// (ako/mxcli#633).
	startSession(os.Args[1:])

	stopProfile := startCPUProfile()
	code := runCLI()
	stopProfile()
	if code != 0 {
		os.Exit(code)
	}
}

// runCLI runs the root command and returns the process exit code, ending the
// session on both paths.
//
// Closing here rather than in PersistentPostRun covers --help and --version,
// which cobra answers before any hook and which would otherwise read as failed
// runs. Closing on the ERROR path too is what gives a failed run a recorded
// duration: this used to exit straight through os.Exit, so `diag loop-report`
// summed wall time over the runs that happened to succeed and the rest landed
// in `unclosed` with no time at all — 4 of 30 `run` invocations counted on one
// measured project (PROPOSAL_agent_loop_efficiency.md item 2d).
//
// A command that calls os.Exit itself still skips this, and so does a process
// killed with SIGKILL; both stay `unclosed`, which is now what the word means.
func runCLI() int {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code := exitCodeFor(err)
		diaglog.CloseCurrentWithExit(code)
		return code
	}
	diaglog.CloseCurrent()
	return 0
}

// shouldSuppressWarning checks if the warning should be suppressed
func shouldSuppressWarning() bool {
	// Check environment variable first (best for automated/CI usage)
	if os.Getenv("MXCLI_QUIET") != "" {
		return true
	}

	for _, arg := range os.Args[1:] {
		switch arg {
		case "-q", "--quiet", "-h", "--help", "--version", "-v":
			return true
		case "help", "version", "changelog":
			return true
		}
	}
	return false
}

// discoverProject looks for .mpr files in dir, for a command run without -p.
// With exactly one it returns its file name (the value -p is set to) and a
// notice naming its absolute path. With several it picks none and returns a
// note listing them and asking for -p. With none it returns ("", "").
//
// The notice is the only sign that the project was guessed rather than given,
// so it has to name where the file is: "Using project: App.mpr" read the same
// for the intended project and a stray copy (mendixlabs/mxcli#1444).
func discoverProject(dir string) (path, note string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	var mprFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".mpr") {
			mprFiles = append(mprFiles, e.Name())
		}
	}
	switch len(mprFiles) {
	case 0:
		return "", ""
	case 1:
		abs := filepath.Join(dir, mprFiles[0])
		if a, err := filepath.Abs(abs); err == nil {
			abs = a
		}
		return mprFiles[0], fmt.Sprintf("Using project: %s (auto-detected in the current directory; pass -p to use another)", abs)
	default:
		return "", fmt.Sprintf("No project auto-detected: the current directory has %d .mpr files (%s); pass -p to choose one",
			len(mprFiles), strings.Join(mprFiles, ", "))
	}
}

// noProjectFlag is the opt-out from project auto-detection, registered on the
// commands that are meaningful without a project (check). The root
// PersistentPreRun honours it on any command that registers it.
const noProjectFlag = "no-project"

// noProjectOptOut reports whether cmd registers --no-project and, if so, the
// line that tells a user who got an auto-detected project how to avoid it —
// the notice is where they meet the guess, so it is where the way out goes.
func noProjectOptOut(cmd *cobra.Command) (bool, string) {
	if cmd.Flags().Lookup(noProjectFlag) == nil {
		return false, ""
	}
	return true, fmt.Sprintf("(pass --%s to %s without a project)", noProjectFlag, cmd.Name())
}

// skipsProjectDiscovery reports whether cmd was given --no-project.
func skipsProjectDiscovery(cmd *cobra.Command) bool {
	if ok, _ := noProjectOptOut(cmd); !ok {
		return false
	}
	v, _ := cmd.Flags().GetBool(noProjectFlag)
	return v
}

var rootCmd = &cobra.Command{
	Use:   "mxcli",
	Short: "Mendix CLI - Work with Mendix projects using MDL syntax",
	Long: `mxcli is a command-line interface for working with Mendix projects.

It supports MDL (Mendix Definition Language), a SQL-like syntax for
reading and modifying Mendix domain models.

Examples:
  # Get started with Claude Code in a Mendix project
  mxcli init /path/to/mendix-project; claude

  # Start interactive REPL
  mxcli

  # Execute MDL file
  mxcli exec script.mdl

  # Execute MDL commands directly
  mxcli -c "connect local 'app.mpr'; list entities;"

  # Connect to project and list entities
  mxcli -p app.mpr -c "list entities"

The REPL and -c read input without a language header as mdl 1, the frozen
beta language; --mdl 0 starts them in the alpha language, and in the REPL an
"mdl 0;" or "mdl 1;" statement switches the session. A script file run with
"mxcli exec" is read by its own header, and without one as mdl 0.
`,
	Version: version,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		applyOneShotGCPercent(cmd)
		projectPath, _ := cmd.Flags().GetString("project")
		// A command with a --no-project opt-out (check) skips auto-detection
		// when it is given: run from a project directory, `check script.mdl`
		// otherwise resolves every reference against the .mpr it finds, and
		// the syntax-only check its help offered could not be had there at
		// all (mendixlabs/mxcli#1817). Without the flag nothing changes.
		_, optOut := noProjectOptOut(cmd)
		if projectPath == "" && !skipsProjectDiscovery(cmd) {
			discovered, note := discoverProject(".")
			if discovered != "" {
				_ = cmd.Flags().Set("project", discovered)
				if optOut != "" {
					note += "\n" + optOut
				}
				fmt.Fprintln(os.Stderr, note)
			} else if note != "" && !shouldSuppressWarning() {
				fmt.Fprintln(os.Stderr, note)
			}
		}
		// A binary older than the mxcli that wrote this project's tooling is
		// the cause of failures that otherwise read as project defects: a
		// CLAUDE.md asking for statements this parser lacks, lint rules
		// reading fields this binary does not expose (ako/mxcli#952). Once,
		// on stderr, so it cannot corrupt --json or piped output. `init`
		// reports the same skew itself, in the terms of what it will do.
		if cmd != initCmd {
			projectPath, _ = cmd.Flags().GetString("project")
			warnIfToolingNewer(os.Stderr, projectPath)
			// The opposite skew: the project's skills, lint rules or commands
			// are behind this binary, so a finding (or a missing one) may be
			// the stale rule's rather than the code's (ako/mxcli#3212).
			if !shouldSuppressWarning() {
				warnIfToolingStale(os.Stderr, projectPath)
			}
		}
		globalJSONFlag, _ = cmd.Flags().GetBool("json")
		globalQuietFlag, _ = cmd.Flags().GetBool("quiet")
		globalMCPURL, _ = cmd.Flags().GetString("mcp")
		globalMCPDial, _ = cmd.Flags().GetString("mcp-dial")
		globalMCPCheck, _ = cmd.Flags().GetBool("mcp-check")
		globalMCPRun, _ = cmd.Flags().GetBool("mcp-run")
		globalMCPVerbose, _ = cmd.Flags().GetBool("mcp-verbose")
		globalMCPTrace, _ = cmd.Flags().GetBool("mcp-trace")
		globalEngineFlag, _ = cmd.Flags().GetString("engine")
	},
	Run: func(cmd *cobra.Command, args []string) {
		// Get flags
		commands, _ := cmd.Flags().GetString("command")
		projectPath, _ := cmd.Flags().GetString("project")

		// -c given at all — even empty — is a one-liner run, never the REPL:
		// an empty -c from a generator used to open the interactive prompt and
		// hang its caller (mendixlabs/mxcli#1218).
		if cmd.Flags().Changed("command") {
			continueOnError, _ := cmd.Flags().GetBool("continue-on-error")
			if code := runCommandLine(cmd, commands, projectPath, continueOnError, os.Stderr); code != 0 {
				os.Exit(code)
			}
		} else {
			// Start interactive REPL
			logger := diaglog.Init(version, "repl")
			defer logger.Close()

			r := newSessionREPL(os.Stdin, os.Stdout, os.Stderr)
			r.SetLanguage(mdlFlag(cmd))
			r.SetLogger(logger)
			defer r.Close()

			// Auto-connect if project specified
			if projectPath != "" {
				if err := r.ExecuteString(fmt.Sprintf("CONNECT LOCAL '%s';", visitor.QuoteString(projectPath))); err != nil {
					fmt.Fprintf(os.Stderr, "Error connecting: %v\n", err)
				}
			}

			// Detect if stdin is a terminal or a pipe
			var err error
			if fi, statErr := os.Stdin.Stat(); statErr == nil && (fi.Mode()&os.ModeCharDevice) == 0 {
				// Piped input: use quiet mode (no banner, no prompts)
				err = r.Run()
			} else {
				// Terminal: use readline with history, autocomplete
				err = r.RunWithReadline()
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
		}
	},
}

// globalJSONFlag is set by PersistentPreRun when --json is passed.
var globalJSONFlag bool

// globalQuietFlag is --quiet / -q: no warning banner (shouldSuppressWarning
// reads argv for that, before cobra runs) and no connection or status
// messages from the executor. The banner check named -q for a long time while
// no command but `search` accepted it, so `mxcli -q -c …` failed outright
// (ako/mxcli#1860).
var globalQuietFlag bool

// globalMCPURL / globalMCPDial are set by PersistentPreRun from --mcp / --mcp-dial.
// When globalMCPURL is non-empty, newLoggedExecutor builds an MCP backend that
// routes model writes to a live Studio Pro while reads come from the local
// .mpr given by -p. See docs/11-proposals/PROPOSAL_mcp_backend.md.
var (
	globalMCPURL     string
	globalMCPDial    string
	globalMCPCheck   bool
	globalMCPRun     bool
	globalMCPVerbose bool
	globalMCPTrace   bool
)

// resolveFormat returns the effective output format for a command.
// If the global --json flag is set and the command has a --format flag, it returns "json".
// Otherwise it returns the command's --format flag value (or the provided default).
func resolveFormat(cmd *cobra.Command, defaultFormat string) string {
	if globalJSONFlag {
		return "json"
	}
	if cmd.Flags().Lookup("format") != nil {
		f, _ := cmd.Flags().GetString("format")
		return f
	}
	return defaultFormat
}

// mcpTracer builds the PED tool-call tracer from --mcp-verbose / --mcp-trace.
// Returns nil when tracing is off or --mcp is not set (tracing is meaningless
// without the MCP backend). Output goes to stderr so stdout stays pipeable.
// (The MCP backend selection itself lives in newBackendFactory, the unified
// engine+MCP factory.)
func mcpTracer() *backend.Tracer {
	if globalMCPURL == "" {
		return nil
	}
	switch {
	case globalMCPTrace:
		return &backend.Tracer{Level: 2, W: os.Stderr}
	case globalMCPVerbose:
		return &backend.Tracer{Level: 1, W: os.Stderr}
	default:
		return nil
	}
}

// newLoggedExecutor creates an executor with diagnostics logging attached.
// The caller must call logger.Close() when done (safe on nil).
func newLoggedExecutor(mode string) (*executor.Executor, *diaglog.Logger) {
	return newLoggedExecutorTo(mode, os.Stdout)
}

// newLoggedExecutorTo is newLoggedExecutor with the progress stream chosen by
// the caller. A command whose stdout carries a machine-readable payload passes
// progressSink(format) so its commentary lands on stderr instead of corrupting
// the payload.
func newLoggedExecutorTo(mode string, out io.Writer) (*executor.Executor, *diaglog.Logger) {
	logger := diaglog.Init(version, mode)
	exec := executor.New(out)
	exec.SetBackendFactory(newBackendFactory())
	exec.SetTracer(mcpTracer())
	exec.SetLogger(logger)
	if globalJSONFlag {
		exec.SetFormat(executor.FormatJSON)
	}
	if globalQuietFlag {
		exec.SetQuiet(true)
	}
	return exec, logger
}

// executeMDL is a helper to execute MDL commands with a project.
func executeMDL(projectPath, mdlCmd string, setup ...func(*executor.Executor)) {
	exec, logger := newLoggedExecutor("subcommand")
	defer logger.Close()
	defer exec.Close()
	for _, f := range setup {
		f(exec)
	}

	fullCmd := fmt.Sprintf("CONNECT LOCAL '%s'; %s", visitor.QuoteString(projectPath), mdlCmd)
	prog, errs := visitor.Build(fullCmd)
	if len(errs) > 0 {
		for _, err := range errs {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
		}
		os.Exit(1)
	}

	if err := exec.ExecuteProgram(prog); err != nil {
		if errors.Is(err, executor.ErrExit) {
			return
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// devVersionFromBuildInfo derives a version string from Go's automatic VCS
// build stamping, which `go build`/`go run` populate from the surrounding git
// checkout even when no -ldflags -X main.Version=... was passed (`make build`'s
// LDFLAGS sets Version explicitly via `git describe` for release-style builds;
// this is the fallback for a bare `go build ./cmd/mxcli` during local mxcli
// development). Without this, an unstamped build silently fell back to the
// literal "0.1.0" below, which is indistinguishable from a real release and
// carries no git identity at all — a real gap surfaced by
// native-pwa-migrator's mxcli version-check tests expecting to trace a binary
// back to a source revision. Returns "" if no VCS revision is available (e.g.
// building outside a git checkout), leaving the "0.1.0" fallback as an
// explicitly-unidentifiable last resort.
func devVersionFromBuildInfo() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	var revision string
	var modified bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return ""
	}
	short := revision
	if len(short) > 8 {
		short = short[:8]
	}
	if modified {
		return "0.0.0-dev+g" + short + ".dirty"
	}
	return "0.0.0-dev+g" + short
}

func init() {
	if Version != "" {
		version = Version
	} else if dev := devVersionFromBuildInfo(); dev != "" {
		version = dev
	}
	if BuildTime != "" {
		rootCmd.Version = version + " (" + BuildTime + ")"
	} else {
		rootCmd.Version = version
	}

	// Global flags
	rootCmd.PersistentFlags().StringP("project", "p", "", "Path to Mendix project (.mpr file)")
	rootCmd.PersistentFlags().Bool("json", false, "Output in JSON format")
	rootCmd.PersistentFlags().BoolP("quiet", "q", false, "No warning banner, and no connection or status messages (catalog build progress included)")
	rootCmd.PersistentFlags().String("mcp", "", "Route model writes to a live Studio Pro MCP server (e.g. http://localhost:7782/mcp); reads come from -p")
	rootCmd.PersistentFlags().String("mcp-dial", "", "Override the TCP address dialed for --mcp (e.g. host.docker.internal:7782 from a devcontainer)")
	rootCmd.PersistentFlags().Bool("mcp-check", false, "After the command, run Studio Pro's project-wide error check (ped_check_errors, Studio Pro 11.15+) and print the report")
	rootCmd.PersistentFlags().Bool("mcp-run", false, "After the command, start the app in Studio Pro (mendix_app handler, Studio Pro 11.16+) and print its URL")
	rootCmd.PersistentFlags().Bool("mcp-verbose", false, "Print each PED tool call the MCP backend makes (requires --mcp)")
	rootCmd.PersistentFlags().Bool("mcp-trace", false, "Print each MDL command with the PED tool calls it makes (implies --mcp-verbose; requires --mcp)")
	rootCmd.PersistentFlags().String("engine", "", "Deprecated and ignored: there is one model engine. Kept so scripts pinning the old one keep running.")
	rootCmd.Flags().StringP("command", "c", "", "Execute MDL command(s) and exit (an empty value is an error, never the REPL)")
	rootCmd.Flags().Bool("continue-on-error", false,
		"With -c: run every statement, reporting each failure instead of stopping at the first (exits non-zero if any failed)")

	// Check command flags
	checkCmd.Flags().BoolP("references", "r", false, "Validate references against the project (implied by -p; kept for compatibility)")
	checkCmd.Flags().String("format", "text", "Output format: text, json, sarif")
	checkCmd.Flags().Bool("post-migration", false, "Scan the project for legacy native widgets that survived a Mendix upgrade (requires -p)")
	checkCmd.Flags().Bool(noProjectFlag, false,
		"Check syntax and the no-model rules only: do not auto-detect the .mpr in the current directory (conflicts with -p, --references, --post-migration)")

	// Diff command flags
	diffCmd.Flags().StringP("format", "f", "unified", "Output format: unified, side, struct, json")
	diffCmd.Flags().BoolP("color", "", false, "Use colored output")
	diffCmd.Flags().IntP("width", "w", 120, "Terminal width for side-by-side format")
	diffCmd.Flags().Bool("no-check", false, "Skip exec's pre-flight checks, as exec --no-check does")
	diffCmd.Flags().Bool("verbose", false, "Print the pre-flight checks' info notes in full, as exec --verbose does")
	diffCmd.Flags().Bool("continue-on-error", false, "Run every statement, as exec --continue-on-error does, instead of stopping at the first error")
	diffCmd.Flags().Bool("exec-output", false, "Also print what exec reports while it runs the script on the scratch copy")

	// Diff-local command flags
	diffLocalCmd.Flags().StringP("ref", "r", "HEAD", "Git ref or range (e.g., HEAD, main, main..feature)")
	diffLocalCmd.Flags().StringP("format", "f", "unified", "Output format: unified, side, struct")
	diffLocalCmd.Flags().BoolP("color", "", false, "Use colored output")
	diffLocalCmd.Flags().IntP("width", "w", 120, "Terminal width for side-by-side format")

	// Describe command flags
	describeCmd.Flags().StringP("format", "f", "mdl", "Output format: mdl, json, mermaid, elk, svg")
	describeCmd.Flags().Bool("all", false, "With module: describe everything in the module (DESCRIBE MODULE ... WITH ALL), not only the module and its roles")

	// Search command flags
	searchCmd.Flags().StringP("format", "f", "table", "Output format: table, names (for JSON use --json; \"json\" is accepted as a deprecated alias)")
	searchCmd.Flags().Bool("fail-on-match", false, "Exit 1 when there is at least one hit, 0 when there is none (an error exits 2)")
	searchCmd.Flags().Bool("exclude-marketplace", false, "Leave out hits inside modules downloaded from the Marketplace")
	searchCmd.Flags().Bool("no-build", false, "Never build the source index; without one, exit 3 because flow, page and expression bodies were not searched")

	// Callers/callees command flags
	callersCmd.Flags().BoolP("transitive", "t", false, "Find transitive (indirect) callers")
	calleesCmd.Flags().BoolP("transitive", "t", false, "Find transitive (indirect) callees")

	// Structure command flags
	structureCmd.Flags().IntP("depth", "d", 2, "Detail level: 1=counts, 2=signatures, 3=types")
	structureCmd.Flags().StringP("module", "m", "", "Filter to specific module")
	structureCmd.Flags().Bool("all", false, "Include system/marketplace modules")

	// Context command flags
	contextCmd.Flags().IntP("depth", "d", 2, "Depth for call chain traversal")

	// Lint command flags
	lintCmd.Flags().StringP("format", "f", "text", "Output format: text, json, sarif")
	lintCmd.Flags().BoolP("color", "", false, "Use colored output")
	lintCmd.Flags().BoolP("list-rules", "l", false, "List available lint rules")
	lintCmd.Flags().StringSliceP("exclude", "e", nil, "Modules to exclude from linting")
	lintCmd.Flags().StringSliceP("rules", "r", nil, "Only run these rule IDs (e.g. -r MPR001 -r SEC001)")
	lintCmd.Flags().StringSliceP("modules", "m", nil, "Only lint the specified modules (comma-separated or repeated)")
	lintCmd.Flags().StringSliceP("documents", "d", nil, "Only lint these documents, by qualified name (e.g. Sales.ACT_Order); comma-separated or repeated")
	lintCmd.Flags().Bool("show-accepted", false, "List the findings that decisions in the project brain accept (they are not counted)")
	lintCmd.Flags().String("baseline", "", "Report only findings not recorded in this baseline file (exit code follows the new ones)")
	lintCmd.Flags().Bool("update-baseline", false, "Record the current findings in the --baseline file instead of comparing")
	lintCmd.Flags().Bool("accept-errors", false, "With --update-baseline, record errors the baseline does not already hold (without it, recording them is refused)")

	// Report command flags
	reportCmd.Flags().StringP("format", "f", "markdown", "Output format: markdown, json, html")
	reportCmd.Flags().StringP("output", "o", "", "Output file path (default: stdout)")
	reportCmd.Flags().StringSliceP("exclude", "e", nil, "Modules to exclude from report")
	reportCmd.Flags().StringSliceP("modules", "m", nil, "Only score the specified modules (comma-separated or repeated)")

	// Graph-report command flags
	graphReportCmd.Flags().StringP("format", "f", "markdown", "Output format: markdown, json")
	graphReportCmd.Flags().StringP("output", "o", "", "Output file path (default: stdout)")
	graphReportCmd.Flags().Int("top", 15, "Max rows per section")
	graphReportCmd.Flags().Bool("include-framework", false, "Include framework/marketplace modules")
	graphReportCmd.Flags().StringSliceP("exclude", "e", nil, "Additional modules to exclude")

	// Test command flags
	testRunCmd.Flags().BoolP("list", "l", false, "List tests without executing")
	testRunCmd.Flags().Bool("testflows", false, "Run the project's native Mendix testflows (11.18+) through the runtime's /dev/tests_run; arguments are testflow or module names, none runs them all")
	testRunCmd.Flags().StringP("junit", "j", "", "Write JUnit XML results to file")
	testRunCmd.Flags().Bool("require-assertions", false,
		"Report a test that asserts nothing as an ERROR instead of a pass")
	testRunCmd.Flags().Bool("reuse-build", false, "With --local, skip the injection and the build when the previous run's deployment is the build this run would make (same project files, tests and mxcli); any difference builds as usual")
	testRunCmd.Flags().BoolP("skip-build", "s", false, "Skip build step (reuse existing deployment)")
	testRunCmd.Flags().Bool("local", false, "Run on mxcli's local runtime instead of Docker (no daemon needed)")
	testRunCmd.Flags().Bool("legacy-runner", false, "With --local, run tests from the after-startup microflow and parse the log, instead of over the test endpoint")
	testRunCmd.Flags().BoolP("watch", "w", false, "With --local, keep the runtime warm and re-run the suite on every test or model change (Ctrl-C to stop)")
	testRunCmd.Flags().Bool("skip-app-startup", false, "With --local, do not run the project's own after-startup microflow during the test run (it runs by default, so tests see the app as it really boots)")
	testRunCmd.Flags().Bool("attach", false, "Run against an app already started with 'mxcli run --local --test-endpoint' instead of booting one (tests hit that app's database)")
	testRunCmd.Flags().String("configuration", "", "With --local, which project configuration's constant values to run the tests with (default: the only one, or \"Default\") — the same resolution 'mxcli run --local' uses, so a suite sees the same constants either way")
	testRunCmd.Flags().StringArray("constant", nil, "With --local, set a constant for THIS RUN only: Module.Name=value (repeatable). Never written to the project. A literal value is visible in shell history and in ps; Module.Name=@env:VAR reads an environment variable and Module.Name=@file:path reads a file (owner-only permissions, checked on Unix and not on Windows) instead, and @@ starts a literal value with @ — see docs/11-proposals/PROPOSAL_constant_values.md")
	testRunCmd.Flags().String("mxbuild-path", "", "With --local, the mxbuild to build with, overriding resolution (Studio Pro's bundled mxbuild on macOS/Windows, the cached CDN download on Linux); also settable as MXCLI_MXBUILD_PATH")
	testRunCmd.Flags().String("db-type", "", "With --local, the database the scratch app boots on: postgresql (default) or hsqldb (the runtime's built-in file database — no server and no provisioning, so it works without PostgreSQL). Either way each run starts the <app>_test database empty. Same values as 'run --local --db-type'")
	registerTestPortFlags(testRunCmd)
	testRunCmd.Flags().BoolP("verbose", "v", false, "Show all runtime log output")
	testRunCmd.Flags().BoolP("color", "", false, "Use colored output")
	testRunCmd.Flags().StringP("timeout", "t", "5m", "Timeout for runtime startup and test execution")

	// Eval command flags
	evalCheckCmd.Flags().StringP("test", "t", "", "Run only specific test ID")
	evalCheckCmd.Flags().BoolP("skip-mx-check", "", false, "Skip mx check validation")
	evalCheckCmd.Flags().StringP("output", "o", "", "Output directory for reports (default: no file output)")
	evalCheckCmd.Flags().StringP("mxcli-path", "", "", "Path to mxcli binary (default: self)")
	evalCheckCmd.Flags().BoolP("color", "", false, "Use colored output")
	evalCmd.AddCommand(evalCheckCmd)
	evalCmd.AddCommand(evalListCmd)

	// Add subcommands
	rootCmd.AddCommand(execCmd)
	rootCmd.AddCommand(showCmd)
	rootCmd.AddCommand(describeCmd)
	rootCmd.AddCommand(checkCmd)
	rootCmd.AddCommand(diffCmd)
	rootCmd.AddCommand(diffLocalCmd)
	rootCmd.AddCommand(callersCmd)
	rootCmd.AddCommand(calleesCmd)
	rootCmd.AddCommand(refsCmd)
	rootCmd.AddCommand(impactCmd)
	rootCmd.AddCommand(structureCmd)
	rootCmd.AddCommand(contextCmd)
	rootCmd.AddCommand(searchCmd)
	rootCmd.AddCommand(lintCmd)
	rootCmd.AddCommand(reportCmd)
	rootCmd.AddCommand(graphReportCmd)
	rootCmd.AddCommand(serveCmd)
	rootCmd.AddCommand(lspCmd)
	rootCmd.AddCommand(projectTreeCmd)
	rootCmd.AddCommand(diagCmd)
	rootCmd.AddCommand(testRunCmd)
	rootCmd.AddCommand(playwrightCmd)
	rootCmd.AddCommand(evalCmd)
	rootCmd.AddCommand(tuiCmd)
	rootCmd.AddCommand(fmtCmd)
	rootCmd.AddCommand(constantCmd)
}
