// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// ako/mxcli#2800 (upstream mendixlabs/mxcli#2049): on Windows, with
// --mxbuild-path naming Studio Pro's mxbuild.exe, `run --local` built with it
// but took everything else from ~/.mxcli: `mx sync-java-dependencies` ran a
// cached Linux `mx` ("executable file not found"), the runtime was a cached
// CDN copy (NoClassDefFoundError, and UnitTesting's remote API off because no
// modeler/ sits beside it), and a cache folder renamed to
// "11.12.4.linux-cdn" was still picked as "any version will do".

const v2800 = "11.12.4"

func place2800(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o755); err != nil {
		t.Fatal(err)
	}
}

// studioProInstall lays out <dir>/modeler/{mxbuild,mx} and the runtime beside it.
func studioProInstall(t *testing.T) (install, mxbuild string) {
	install = filepath.Join(t.TempDir(), "Mendix", v2800)
	mxbuild = filepath.Join(install, "modeler", mxbuildBinaryName())
	place2800(t, mxbuild, nil)
	place2800(t, filepath.Join(install, "modeler", mxBinaryName()), nil)
	place2800(t, filepath.Join(install, "runtime", "launcher", "runtimelauncher.jar"), nil)
	return install, mxbuild
}

func TestResolveRuntimeInstall_TakesTheMxBuildInstallsRuntime(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// A cached runtime of the same version: the one the reporter's run used.
	place2800(t, filepath.Join(home, ".mxcli", "runtime", v2800, "runtime", "launcher", "runtimelauncher.jar"), nil)
	install, mxbuild := studioProInstall(t)

	got, err := resolveRuntimeInstall(v2800, mxbuild, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got != install {
		t.Errorf("runtime install = %s, want the one mxbuild came from, %s", got, install)
	}
}

// Control: an mxbuild in mxcli's own cache keeps the cache's runtime, as before.
func TestResolveRuntimeInstall_CachedMxBuildKeepsTheRuntimeCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	runtimeCache := filepath.Join(home, ".mxcli", "runtime", v2800)
	place2800(t, filepath.Join(runtimeCache, "runtime", "launcher", "runtimelauncher.jar"), nil)
	mxbuildCache := filepath.Join(home, ".mxcli", "mxbuild", v2800)
	mxbuild := filepath.Join(mxbuildCache, "modeler", mxbuildBinaryName())
	place2800(t, mxbuild, nil)
	place2800(t, filepath.Join(mxbuildCache, "runtime", "launcher", "runtimelauncher.jar"), nil)

	got, err := resolveRuntimeInstall(v2800, mxbuild, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got != runtimeCache {
		t.Errorf("runtime install = %s, want the runtime cache %s", got, runtimeCache)
	}
}

func TestJavaDepsMx_IsTheMxBesideTheMxBuild(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	place2800(t, filepath.Join(home, ".mxcli", "mxbuild", v2800, "modeler", mxBinaryName()), nil)
	install, mxbuild := studioProInstall(t)

	want := filepath.Join(install, "modeler", mxBinaryName())
	if got := mxBeside(mxbuild); got != want {
		t.Errorf("mx for sync-java-dependencies = %q, want %q", got, want)
	}
}

func TestCachedMx_SkipsForeignBinariesAndUnversionedFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cache := filepath.Join(home, ".mxcli", "mxbuild")

	// The reporter's cache: a Linux `mx` in the version folder, and the same
	// download renamed away.
	place2800(t, filepath.Join(cache, v2800, "modeler", "mx"), elfMagic)
	place2800(t, filepath.Join(cache, v2800+".linux-cdn", "modeler", "mx"), elfMagic)

	if got := cachedMxPathOn("windows", v2800); got != "" {
		t.Errorf("windows: cached mx = %q, want none (it is a Linux binary)", got)
	}
	if got := anyCachedMxPathOn("windows"); got != "" {
		t.Errorf("windows: any cached mx = %q, want none", got)
	}
	// Control: on Linux the same cache is usable, but only the folder named as a version.
	if got, want := cachedMxPathOn("linux", v2800), filepath.Join(cache, v2800, "modeler", "mx"); got != want {
		t.Errorf("linux: cached mx = %q, want %q", got, want)
	}
	os.RemoveAll(filepath.Join(cache, v2800))
	if got := anyCachedMxPathOn("linux"); got != "" {
		t.Errorf("linux: any cached mx = %q, want none (the folder is not named as a version)", got)
	}
	// A Windows mx in a version folder is found on Windows.
	place2800(t, filepath.Join(cache, "11.12.2", "modeler", "mx.exe"), peMagic)
	if got, want := anyCachedMxPathOn("windows"), filepath.Join(cache, "11.12.2", "modeler", "mx.exe"); got != want {
		t.Errorf("windows: any cached mx = %q, want %q", got, want)
	}
}
