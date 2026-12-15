// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// writeJar writes a project.jar under deployDir holding the given entries.
func writeJar(t *testing.T, deployDir string, entries map[string]string) {
	t.Helper()
	path := filepath.Join(deployDir, "model", "bundles", "project.jar")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestJavaChangeAppliedAsReloadRestarts is ako/mxcli#3063 (upstream
// mendixlabs/mxcli#2135): after a `test --attach` run, mxbuild --serve answered
// the next Java-action body change with restartRequired=false, the watcher
// reloaded, and the runtime kept running the old class — a reload never loads
// new Java. A build whose user Java classes differ from the ones the runtime
// started with is applied as a restart, whatever mxbuild says.
func TestJavaChangeAppliedAsReloadRestarts(t *testing.T) {
	dir := t.TempDir()
	writeJar(t, dir, map[string]string{
		"m/actions/JA_Probe.class":              "v1",
		"m/proxies/microflows/Microflows.class": "stubs-1",
	})
	running := newRunningJava(dir)

	writeJar(t, dir, map[string]string{
		"m/actions/JA_Probe.class":              "v2",
		"m/proxies/microflows/Microflows.class": "stubs-1",
	})
	got := running.restartFor(&BuildResult{RestartRequired: false})
	if !got.RestartRequired {
		t.Fatal("a build that changed JA_Probe.class was applied as a reload: the runtime keeps running v1")
	}

	// Once the runtime restarted on it, the same jar is what it runs.
	running.restarted()
	if got := running.restartFor(&BuildResult{RestartRequired: false}); got.RestartRequired {
		t.Error("after the restart, an unchanged jar still asks for a restart")
	}
}

// TestProxyOnlyChangeStaysReload: generated proxies change on ordinary model
// edits (a new microflow adds a stub), which mxbuild applies as a reload; only
// the app's own Java forces a restart, so the dev loop's reloads stay reloads
// (ako/mxcli#2724 is what a restart per edit cost).
func TestProxyOnlyChangeStaysReload(t *testing.T) {
	dir := t.TempDir()
	writeJar(t, dir, map[string]string{
		"m/actions/JA_Probe.class":              "v1",
		"m/proxies/microflows/Microflows.class": "stubs-1",
	})
	running := newRunningJava(dir)
	writeJar(t, dir, map[string]string{
		"m/actions/JA_Probe.class":              "v1",
		"m/proxies/microflows/Microflows.class": "stubs-2",
		"m/proxies/Order.class":                 "new",
	})
	if got := running.restartFor(&BuildResult{RestartRequired: false}); got.RestartRequired {
		t.Error("a proxy-only change was turned into a restart")
	}
	// mxbuild's own restart stands.
	if got := running.restartFor(&BuildResult{RestartRequired: true}); !got.RestartRequired {
		t.Error("mxbuild's restartRequired was dropped")
	}
}

// TestNoJarNeverForcesRestart: with no readable jar at the start there is no
// baseline, and a guess would restart on every edit.
func TestNoJarNeverForcesRestart(t *testing.T) {
	dir := t.TempDir()
	running := newRunningJava(dir)
	writeJar(t, dir, map[string]string{"m/actions/JA_Probe.class": "v2"})
	if got := running.restartFor(&BuildResult{RestartRequired: false}); got.RestartRequired {
		t.Error("no baseline jar, yet the build was turned into a restart")
	}
}
