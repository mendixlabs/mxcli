// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"time"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/spf13/cobra"
)

var dockerCmd = &cobra.Command{
	Use:   "docker",
	Short: "Docker build and deployment commands",
	Long: `Docker integration for building and deploying Mendix applications in containers.

Subcommands:
  run      Setup, build, and start in one command (recommended)
  init     Generate Docker Compose stack (docker-compose.yml, .env)
  build    Build a Portable App Distribution (PAD) package using MxBuild
  check    Check project for errors before building
  reload   Hot reload the running app (build + reload_model)
  up       Start the Docker Compose stack
  down     Stop the Docker Compose stack
  logs     View Mendix container logs
  status   Show container status
  shell    Open a shell in the Mendix container

Requirements:
  - Mendix 11.6.1 or later for build, run and reload, which produce a Portable
    App Distribution; check has no floor (Mendix 10 works, tested on 10.24)
  - MxBuild: build, run and reload download it from the CDN when it is missing;
    check does not download it ('mxcli setup mxbuild -p app.mpr' sets it up)
  - A JDK matching the project's JavaVersion (21 up to Mendix 11.13, 25 from
    11.14; devcontainers created by 'mxcli init' ship 21)
  - Docker with Compose V2, or Podman 4.7+ with podman compose

Podman Support:
  mxcli auto-detects the container runtime (Docker or Podman).
  Override with: export MXCLI_CONTAINER_CLI=podman

Examples:
  # One command to setup, build, and start
  mxcli docker run -p app.mpr

  # Or step by step:
  mxcli docker init -p app.mpr
  mxcli docker build -p app.mpr
  mxcli docker up -p app.mpr --detach --wait
`,
}

var dockerRunCmd = &cobra.Command{
	Use:   "run",
	Short: "Setup, build, and start in one command",
	Long: `Setup all dependencies, build the PAD package, and start the application.

This is the easiest way to get a Mendix app running in Docker. It handles:
1. Downloads MxBuild (if not cached)
2. Downloads the Mendix runtime (if not cached)
3. Initializes Docker stack (if not already done)
4. Builds the PAD package using MxBuild
5. Starts the Docker Compose stack
6. Waits for the runtime to report successful startup (with --wait)

All downloads are cached and reused across builds.

Examples:
  mxcli docker run -p app.mpr
  mxcli docker run -p app.mpr --wait
  mxcli docker run -p app.mpr --fresh --wait
  mxcli docker run -p app.mpr --skip-check
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		mxbuildPath, _ := cmd.Flags().GetString("mxbuild-path")
		skipCheck, _ := cmd.Flags().GetBool("skip-check")
		fresh, _ := cmd.Flags().GetBool("fresh")
		wait, _ := cmd.Flags().GetBool("wait")
		waitTimeout, _ := cmd.Flags().GetInt("wait-timeout")
		portOffset, _ := cmd.Flags().GetInt("port-offset")
		updateWidgets, _ := cmd.Flags().GetBool("update-widgets")

		opts := docker.RunOptions{
			ProjectPath:        projectPath,
			MxBuildPath:        mxbuildPath,
			SkipCheck:          skipCheck,
			UpdateWidgetsFirst: updateWidgets,
			Fresh:              fresh,
			Wait:               wait,
			WaitTimeout:        time.Duration(waitTimeout) * time.Second,
			PortOffset:         portOffset,
			Stdout:             os.Stdout,
			Stderr:             os.Stderr,
		}

		if err := docker.Run(opts); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerBuildCmd = &cobra.Command{
	Use:   "build",
	Short: "Build a Portable App Distribution package",
	Long: `Build a Portable App Distribution (PAD) package using MxBuild.

This command:
1. Detects the Mendix project version (requires >= 11.6.1)
2. Locates MxBuild and a JDK matching the project's JavaVersion (auto-downloads
   MxBuild from CDN if not found)
3. Copies the project to a temporary directory and runs 'mx check' and
   MxBuild (--target=portable-app-package) on that copy
4. Applies version-aware patches to fix known PAD issues

The project itself is not modified; only the output directory is written.
Each of the mx tools writes into the project it is given (update-widgets
rewrites the model, mx check and MxBuild write theme-cache/, deployment/
and javasource/ proxies), so they never run on the original.

The project is checked and built as stored, as 'docker check' checks it: a
project whose stored widget definitions are stale (CE0463) fails the build,
with each CE0463 labelled as one 'mxcli fix widgets' clears or one that
persists. --update-widgets builds a widget-normalised copy instead (the
behaviour before ako/mxcli#1794), leaving the project as it is.

MxBuild is cached at ~/.mxcli/mxbuild/{version}/ and reused across builds.
You can also pre-download with: mxcli setup mxbuild -p app.mpr

Patches applied:
  - [11.6.x] Fix missing execute permission on bin/start
  - [11.6.x] Fix Dockerfile CMD referencing start.sh instead of start
  - [all]    Replace deprecated openjdk:21 with eclipse-temurin:21-jre
  - [all]    Add HEALTHCHECK instruction

Examples:
  mxcli docker build -p app.mpr
  mxcli docker build -p app.mpr --mxbuild-path /path/to/mxbuild -o ./output
  mxcli docker build -p app.mpr --dry-run
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		mxbuildPath, _ := cmd.Flags().GetString("mxbuild-path")
		outputDir, _ := cmd.Flags().GetString("output")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		skipCheck, _ := cmd.Flags().GetBool("skip-check")
		noUpdateWidgets, _ := cmd.Flags().GetBool("no-update-widgets")
		updateWidgets, _ := cmd.Flags().GetBool("update-widgets")

		opts := docker.BuildOptions{
			ProjectPath:        projectPath,
			MxBuildPath:        mxbuildPath,
			OutputDir:          outputDir,
			DryRun:             dryRun,
			SkipCheck:          skipCheck,
			SkipUpdateWidgets:  noUpdateWidgets,
			UpdateWidgetsFirst: updateWidgets,
			Stdout:             os.Stdout,
		}

		if err := docker.Build(opts); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "Check project for errors using mx",
	Long: `Run 'mx check' to validate the Mendix project before building.

This catches project errors (broken references, missing attributes, etc.)
early, before the slower MxBuild step. The 'docker build' command runs
this automatically unless --skip-check is used.

The check never modifies the project: both mx steps run on a temporary
copy (in $TMPDIR), because mx writes into the project it checks — it
compiles the theme into theme-cache/ and deployment/, and update-widgets
rewrites the model. Build output, caches and VCS folders (deployment/,
releases/, theme-cache/, .git/, node_modules/, ...) are not copied, nor
anything a .mxcliignore at the project root names (gitignore-style
patterns, one per line: scratch/, /docs/media/, *.mp4). The .mpr and
mprcontents/ are always copied.

It checks the project as stored, which is what MxBuild and 'mxcli run --local'
build, and the exit status is the stored project's. When the check finds CE0463
("The definition of this widget has changed"), it runs 'mx update-widgets' on
the same copy, checks it again, and labels each CE0463 in the stored project:

  at Data grid 2 'dgOrders': stale widget definition — ` + "`mxcli fix widgets`" + ` fixes it
  at Combo box 'cbStatus': persists after update-widgets

A stale definition is a widget instance older than its installed package;
'mxcli fix widgets -p app.mpr' updates it in the project (as Studio Pro's
"Update all widgets" does). One that persists is not cleared by a resync. The
re-check costs a second mx check, so it runs only when there is a CE0463.

  --no-update-widgets  check as stored and skip the re-check (no labels)
  --update-widgets     normalise the copy first and check only that copy, as
                       earlier releases did by default; it hides every CE0463
                       a resync clears, which the stored project still fails on

update-widgets refuses a project whose Mendix version is not exactly mx's own
("Project is in different Mendix version", exit status 4) where mx check
accepts it, so with an mx of the project's minor but another patch the check
runs and the CE0463s go unlabelled (with --update-widgets: unnormalised), and
it says so. 'mxcli setup mxbuild -p app.mpr' fetches the project's exact
version.

There is no Mendix version floor for check: Mendix 10 works (tested on 10.24).
The 11.6.1 requirement is docker build's, for the Portable App Distribution.

check does not download MxBuild, and does not use Docker: it runs mx as a local
process. It takes the mx next to --mxbuild-path, else the first it finds on
PATH, in a Studio Pro installation or in the download cache (~/.mxcli/mxbuild/),
which need not be the project's version. With none it stops; 'mxcli setup
mxbuild -p app.mpr' sets up the project's version.

Examples:
  mxcli docker check -p app.mpr
  mxcli docker check -p app.mpr --mxbuild-path /path/to/mendix
  mxcli docker check -p app.mpr --no-update-widgets
  mxcli docker check -p app.mpr --update-widgets
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		mxbuildPath, _ := cmd.Flags().GetString("mxbuild-path")
		noUpdateWidgets, _ := cmd.Flags().GetBool("no-update-widgets")
		updateWidgets, _ := cmd.Flags().GetBool("update-widgets")

		opts := docker.CheckOptions{
			ProjectPath:        projectPath,
			MxBuildPath:        mxbuildPath,
			SkipUpdateWidgets:  noUpdateWidgets,
			UpdateWidgetsFirst: updateWidgets,
			Stdout:             os.Stdout,
			Stderr:             os.Stderr,
		}

		// Neither of these is something mx check reports (#972).
		fmt.Fprint(os.Stderr, contentsHashDriftWarning(projectPath))
		printGitStateWarnings(projectPath, os.Stderr)

		if err := docker.Check(opts); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Generate Docker Compose stack for a Mendix project",
	Long: `Generate a Docker Compose stack with PostgreSQL for running a Mendix application.

Creates a .docker/ directory next to the MPR file containing:
  - docker-compose.yml  (Mendix app + PostgreSQL with healthchecks)
  - .env.example        (documented environment variables)
  - .env                (copy of .env.example for local use)

The compose file references ./build as the build context, which is where
'mxcli docker build' outputs the PAD package.

Each project gets its own Compose project name ("name:" at the top of
docker-compose.yml, "mxcli-<app folder>"), so the containers and database volume
of different apps no longer collide. The name identifies the stack's data:
changing it makes Compose start new containers with an empty database. --force
therefore keeps the name an existing docker-compose.yml already has; a file
written by an older mxcli (no name, so Compose used "docker") stays "docker"
until you edit 'name:' yourself.

Examples:
  mxcli docker init -p app.mpr
  mxcli docker init -p app.mpr --force
  mxcli docker init -p app.mpr -o /custom/docker/dir
  mxcli docker init -p app.mpr --port-offset 1   # Ports: 8081/8091/5433
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		outputDir, _ := cmd.Flags().GetString("output")
		force, _ := cmd.Flags().GetBool("force")
		portOffset, _ := cmd.Flags().GetInt("port-offset")

		opts := docker.InitOptions{
			ProjectPath: projectPath,
			OutputDir:   outputDir,
			Force:       force,
			PortOffset:  portOffset,
			Stdout:      os.Stdout,
		}

		if err := docker.Init(opts); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerUpCmd = &cobra.Command{
	Use:   "up",
	Short: "Start the Docker Compose stack",
	Long: `Start the Mendix application and PostgreSQL containers.

Runs 'docker compose up --build' in the .docker/ directory.

With --wait, tails the container logs after starting in detached mode and
waits until the Mendix runtime reports successful startup (or timeout).

Examples:
  mxcli docker up -p app.mpr
  mxcli docker up -p app.mpr --detach
  mxcli docker up -p app.mpr --fresh   # Remove volumes first
  mxcli docker up -p app.mpr --detach --wait
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		detach, _ := cmd.Flags().GetBool("detach")
		fresh, _ := cmd.Flags().GetBool("fresh")
		wait, _ := cmd.Flags().GetBool("wait")
		waitTimeout, _ := cmd.Flags().GetInt("wait-timeout")

		opts := docker.RuntimeOptions{
			ProjectPath: projectPath,
			Stdout:      os.Stdout,
			Stderr:      os.Stderr,
		}

		if err := docker.Up(opts, detach, fresh); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		if wait && detach {
			if err := docker.WaitForReady(opts, time.Duration(waitTimeout)*time.Second); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
		}
	},
}

var dockerDownCmd = &cobra.Command{
	Use:   "down",
	Short: "Stop the Docker Compose stack",
	Long: `Stop and remove the Mendix application and PostgreSQL containers.

Examples:
  mxcli docker down -p app.mpr
  mxcli docker down -p app.mpr --volumes   # Also remove data volumes
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		volumes, _ := cmd.Flags().GetBool("volumes")

		opts := docker.RuntimeOptions{
			ProjectPath: projectPath,
			Stdout:      os.Stdout,
			Stderr:      os.Stderr,
		}

		if err := docker.Down(opts, volumes); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerLogsCmd = &cobra.Command{
	Use:   "logs",
	Short: "View Mendix container logs",
	Long: `View logs from the Mendix application container.

Examples:
  mxcli docker logs -p app.mpr
  mxcli docker logs -p app.mpr --follow
  mxcli docker logs -p app.mpr --tail 50
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		follow, _ := cmd.Flags().GetBool("follow")
		tail, _ := cmd.Flags().GetInt("tail")

		opts := docker.RuntimeOptions{
			ProjectPath: projectPath,
			Stdout:      os.Stdout,
			Stderr:      os.Stderr,
		}

		if err := docker.Logs(opts, follow, tail); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show container status",
	Long: `Show the status of Docker Compose services.

Examples:
  mxcli docker status -p app.mpr
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		opts := docker.RuntimeOptions{
			ProjectPath: projectPath,
			Stdout:      os.Stdout,
			Stderr:      os.Stderr,
		}

		if err := docker.Status(opts); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerReloadCmd = &cobra.Command{
	Use:   "reload",
	Short: "Hot reload the running Mendix application",
	Long: `Build and reload the Mendix application model without restarting the container.

This uses the M2EE admin API reload_model action, which reloads the model
in ~100ms — much faster than a full container restart (~20s).

Modes:
  (default)      Build the PAD package, then call reload_model
  --model-only   Skip the build step, just call reload_model
  --css          Update styling only (instant, no build or model reload)

Examples:
  # Full reload: build + reload_model
  mxcli docker reload -p app.mpr

  # Model-only: skip build, just reload
  mxcli docker reload -p app.mpr --model-only

  # CSS hot reload: instant styling update
  mxcli docker reload -p app.mpr --css

  # Skip mx check for faster iteration
  mxcli docker reload -p app.mpr --skip-check
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		mxbuildPath, _ := cmd.Flags().GetString("mxbuild-path")
		skipCheck, _ := cmd.Flags().GetBool("skip-check")
		modelOnly, _ := cmd.Flags().GetBool("model-only")
		updateWidgets, _ := cmd.Flags().GetBool("update-widgets")
		cssOnly, _ := cmd.Flags().GetBool("css")
		host, _ := cmd.Flags().GetString("host")
		port, _ := cmd.Flags().GetInt("port")
		token, _ := cmd.Flags().GetString("token")
		direct, _ := cmd.Flags().GetBool("direct")

		opts := docker.ReloadOptions{
			ProjectPath:        projectPath,
			MxBuildPath:        mxbuildPath,
			SkipCheck:          skipCheck,
			UpdateWidgetsFirst: updateWidgets,
			SkipBuild:          modelOnly,
			CSSOnly:            cssOnly,
			Host:               host,
			Port:               port,
			Token:              token,
			Direct:             direct,
			Stdout:             os.Stdout,
			Stderr:             os.Stderr,
		}

		if err := docker.Reload(opts); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

var dockerShellCmd = &cobra.Command{
	Use:   "shell",
	Short: "Open a shell in the Mendix container",
	Long: `Open an interactive shell or execute a command in the Mendix container.

Examples:
  mxcli docker shell -p app.mpr
  mxcli docker shell -p app.mpr --exec "ls -la /mendix"
`,
	Run: func(cmd *cobra.Command, args []string) {
		projectPath, _ := cmd.Flags().GetString("project")
		if projectPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --project (-p) is required")
			os.Exit(1)
		}

		execCmd, _ := cmd.Flags().GetString("exec")

		opts := docker.RuntimeOptions{
			ProjectPath: projectPath,
			Stdout:      os.Stdout,
			Stderr:      os.Stderr,
		}

		if err := docker.Shell(opts, execCmd); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

func init() {
	// Run command flags
	dockerRunCmd.Flags().String("mxbuild-path", "", "Path to MxBuild executable")
	dockerRunCmd.Flags().Bool("skip-check", false, "Skip 'mx check' pre-build validation")
	dockerRunCmd.Flags().Bool("update-widgets", false, "Build a widget-normalised copy (see 'docker build --update-widgets')")
	dockerRunCmd.Flags().Bool("fresh", false, "Remove volumes and rebuild from scratch")
	dockerRunCmd.Flags().BoolP("wait", "w", false, "Wait for runtime to start before returning")
	dockerRunCmd.Flags().Int("wait-timeout", 300, "Timeout in seconds for --wait (default: 300)")
	dockerRunCmd.Flags().Int("port-offset", 0, "Shift all ports by N (e.g., 1 → 8081/8091/5433) for running multiple projects")

	// Build command flags
	dockerBuildCmd.Flags().String("mxbuild-path", "", "Path to MxBuild executable")
	dockerBuildCmd.Flags().StringP("output", "o", "", "Output directory for PAD package")
	dockerBuildCmd.Flags().Bool("dry-run", false, "Detect tools and show patch plan without building")
	dockerBuildCmd.Flags().Bool("skip-check", false, "Skip 'mx check' pre-build validation")
	dockerBuildCmd.Flags().Bool("no-update-widgets", false, "Check the project as stored without the update-widgets re-check that labels its CE0463 errors")
	dockerBuildCmd.Flags().Bool("update-widgets", false, "Run 'mx update-widgets' on the temporary copy first, then check and build that normalised copy (builds a project whose stored widgets are stale)")
	dockerBuildCmd.MarkFlagsMutuallyExclusive("no-update-widgets", "update-widgets")

	// Check command flags
	dockerCheckCmd.Flags().String("mxbuild-path", "", "Path to MxBuild/Mendix installation (used to find mx)")
	dockerCheckCmd.Flags().Bool("no-update-widgets", false, "Check the project as stored without the update-widgets re-check that labels its CE0463 errors")
	dockerCheckCmd.Flags().Bool("update-widgets", false, "Run 'mx update-widgets' on the temporary copy first and check only that normalised copy (hides CE0463 the stored project has)")
	dockerCheckCmd.MarkFlagsMutuallyExclusive("no-update-widgets", "update-widgets")

	// Init command flags
	dockerInitCmd.Flags().StringP("output", "o", "", "Output directory (default: .docker/ next to MPR)")
	dockerInitCmd.Flags().Bool("force", false, "Overwrite existing files")
	dockerInitCmd.Flags().Int("port-offset", 0, "Shift all ports by N (e.g., 1 → 8081/8091/5433) for running multiple projects")

	// Up command flags
	dockerUpCmd.Flags().BoolP("detach", "d", false, "Run in background")
	dockerUpCmd.Flags().Bool("fresh", false, "Remove volumes and rebuild from scratch")
	dockerUpCmd.Flags().BoolP("wait", "w", false, "Wait for runtime to start (requires --detach)")
	dockerUpCmd.Flags().Int("wait-timeout", 300, "Timeout in seconds for --wait (default: 300)")

	// Down command flags
	dockerDownCmd.Flags().BoolP("volumes", "v", false, "Also remove data volumes")

	// Logs command flags
	dockerLogsCmd.Flags().BoolP("follow", "f", false, "Follow log output")
	dockerLogsCmd.Flags().Int("tail", 0, "Number of lines to show from end of logs")

	// Shell command flags
	dockerShellCmd.Flags().StringP("exec", "e", "", "Execute command instead of interactive shell")

	// Reload command flags
	dockerReloadCmd.Flags().String("mxbuild-path", "", "Path to MxBuild executable")
	dockerReloadCmd.Flags().Bool("skip-check", false, "Skip 'mx check' pre-build validation")
	dockerReloadCmd.Flags().Bool("update-widgets", false, "Build a widget-normalised copy (see 'docker build --update-widgets')")
	dockerReloadCmd.Flags().Bool("model-only", false, "Skip build, just call reload_model")
	dockerReloadCmd.Flags().Bool("css", false, "CSS hot reload only (update_styling, no build)")
	dockerReloadCmd.Flags().String("host", "", "M2EE admin API host")
	dockerReloadCmd.Flags().Int("port", 0, "M2EE admin API port")
	dockerReloadCmd.Flags().String("token", "", "M2EE admin password")
	dockerReloadCmd.Flags().Bool("direct", false, "Connect via HTTP directly (bypass docker exec)")

	// Register all subcommands
	dockerCmd.AddCommand(dockerRunCmd)
	dockerCmd.AddCommand(dockerBuildCmd)
	dockerCmd.AddCommand(dockerCheckCmd)
	dockerCmd.AddCommand(dockerInitCmd)
	dockerCmd.AddCommand(dockerUpCmd)
	dockerCmd.AddCommand(dockerDownCmd)
	dockerCmd.AddCommand(dockerLogsCmd)
	dockerCmd.AddCommand(dockerStatusCmd)
	dockerCmd.AddCommand(dockerShellCmd)
	dockerCmd.AddCommand(dockerReloadCmd)
	rootCmd.AddCommand(dockerCmd)
}
