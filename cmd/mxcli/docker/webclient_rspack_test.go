// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// rspackDeployment lays out the deployment the issue reported: web/ holds the
// client source and rspack.config.mjs, and no bundle.
func rspackDeployment(t *testing.T) string {
	t.Helper()
	dep := t.TempDir()
	web := filepath.Join(dep, "web")
	if err := os.MkdirAll(web, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"rspack.config.mjs": "export default {};\n",
		"package.json":      "{}\n",
		"index.js":          "// client entry\n",
	} {
		if err := os.WriteFile(filepath.Join(web, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dep
}

// fakeNodeTooling is an mxbuild cache whose "node" records which runner it was
// given and writes the bundle the way a runner does: into dist/ under its
// working directory.
func fakeNodeTooling(t *testing.T) (mxbuildPath, argsFile string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake node is a shell script")
	}
	cache := t.TempDir()
	toolsNode := filepath.Join(cache, "modeler", "tools", "node")
	if err := os.MkdirAll(toolsNode, 0o755); err != nil {
		t.Fatal(err)
	}
	argsFile = filepath.Join(cache, "args")
	script := "#!/bin/sh\necho \"$@\" >> " + argsFile + "\nmkdir -p dist && echo bundle > dist/index.js\n"
	if err := os.WriteFile(filepath.Join(toolsNode, "node"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"rollup-runner.mjs", "rspack-runner.mjs"} {
		if err := os.WriteFile(filepath.Join(toolsNode, r), []byte("// runner\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(cache, "modeler", "mxbuild"), argsFile
}

// TestRspackDeploymentIsBundled is ako/mxcli#2167 (upstream mendixlabs/mxcli#1828):
// a deployment with web/rspack.config.mjs and no rollup config was taken for one
// that produced no client, and `run --local` stopped at "no rollup.config.mjs
// and no bundle". mxbuild ships an rspack runner beside the rollup one
// (tools/node/rspack-runner.mjs; measured in the 11.12.8 Linux mxbuild, which
// bundles such a web source into dist/index.js in ~1.9s); it is run the same way.
func TestRspackDeploymentIsBundled(t *testing.T) {
	dep := rspackDeployment(t)
	if got := planWebClient(dep); got != webClientRspack {
		t.Fatalf("planWebClient = %v, want rspack", got)
	}
	mxbuild, argsFile := fakeNodeTooling(t)
	if err := BuildWebClient(WebClientOptions{DeployDir: dep, MxBuildPath: mxbuild}); err != nil {
		t.Fatalf("BuildWebClient: %v", err)
	}
	args, _ := os.ReadFile(argsFile)
	if !strings.Contains(string(args), "rspack-runner.mjs") {
		t.Errorf("node ran %q, want mxbuild's rspack runner", strings.TrimSpace(string(args)))
	}
	if !WebClientBundled(dep) {
		t.Error("no web/dist/index.js after the build")
	}
}

// TestRspackWatchRebundlesEachChange: under --watch an rspack deployment is
// re-bundled by a one-shot run after each build that touched the web source.
// The runner's own watch mode suspends after every bundle until Studio Pro
// sends it a resume command, so a long-lived one would bundle once and go quiet.
func TestRspackWatchRebundlesEachChange(t *testing.T) {
	dep := rspackDeployment(t)
	mxbuild, argsFile := fakeNodeTooling(t)
	wc, err := StartWebClientWatch(WebClientOptions{DeployDir: dep, MxBuildPath: mxbuild})
	if err != nil {
		t.Fatalf("StartWebClientWatch: %v", err)
	}
	if wc == nil {
		t.Fatal("no watcher: an rspack deployment would never be re-bundled after the first build")
	}
	defer wc.Stop()
	gen := wc.Generation()
	if gen != 1 {
		t.Errorf("generation after the first bundle = %d, want 1", gen)
	}
	rebuilt, err := wc.WaitForRebuild(gen, 0, 0)
	if err != nil || !rebuilt {
		t.Fatalf("WaitForRebuild = %v, %v; want a rebuild", rebuilt, err)
	}
	if wc.Generation() != gen+1 {
		t.Errorf("generation = %d, want %d", wc.Generation(), gen+1)
	}
	args, _ := os.ReadFile(argsFile)
	if n := strings.Count(string(args), "rspack-runner.mjs"); n != 2 {
		t.Errorf("rspack runner ran %d times, want 2 (first bundle and the rebuild)", n)
	}
}

// TestNoClientErrorNamesRspack: the error for a deployment with neither config
// no longer says only rollup's.
func TestNoClientErrorNamesRspack(t *testing.T) {
	if msg := noWebClientError(t.TempDir()).Error(); !strings.Contains(msg, "rspack.config.mjs") {
		t.Errorf("error does not mention rspack.config.mjs:\n%s", msg)
	}
}
