// SPDX-License-Identifier: Apache-2.0

// `mxcli new --version 11.17.0` failed on a machine without internet even with
// 11.17.0 cached or installed (mendixlabs/mxcli#2158): the typed version was
// resolved against the CDN before anything local was looked at, and a
// transport error there exited. `setup mxbuild` and `setup mxruntime` share
// the resolution and failed the same way.
package docker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// offlineCDN makes every CDN call fail as an unreachable network does and
// counts them.
func offlineCDN(t *testing.T) *int {
	t.Helper()
	calls := 0
	origList, origHead := listCDNKeysFn, cdnHasArtifactFn
	t.Cleanup(func() { listCDNKeysFn, cdnHasArtifactFn = origList, origHead })
	listCDNKeysFn = func(prefix string) ([]string, error) {
		calls++
		return nil, fmt.Errorf("Get %q: proxyconnect tcp: dial tcp 127.0.0.1:9: connect: connection refused", prefix)
	}
	cdnHasArtifactFn = func(string) bool { calls++; return false }
	return &calls
}

// onlineCDN serves a fixed listing and counts the calls.
func onlineCDN(t *testing.T, listing string) *int {
	t.Helper()
	calls := 0
	origList, origHead := listCDNKeysFn, cdnHasArtifactFn
	t.Cleanup(func() { listCDNKeysFn, cdnHasArtifactFn = origList, origHead })
	listCDNKeysFn = func(prefix string) ([]string, error) {
		calls++
		parsed, err := parseCDNListing([]byte(listing))
		if err != nil {
			return nil, err
		}
		var keys []string
		for _, k := range parsed.keys {
			if strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
		return keys, nil
	}
	cdnHasArtifactFn = func(string) bool { calls++; return false }
	return &calls
}

func cacheFakeRuntime(t *testing.T, home, version string) {
	t.Helper()
	dir := filepath.Join(home, ".mxcli", "runtime", version, "runtime", "launcher")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "runtimelauncher.jar"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
}

// The reported case: Mendix 11 is cached under the name it is typed with, so
// the CDN has nothing to add — and must not be asked.
func TestResolveTypedVersion_CachedVersionNeedsNoCDN(t *testing.T) {
	home := t.TempDir()
	isolateResolution(t, home)
	want := cacheFakeMx(t, home, "11.17.0")["11.17.0"]
	calls := offlineCDN(t)

	got, err := ResolveTypedVersion("11.17.0", "arm64")
	if err != nil {
		t.Fatalf("ResolveTypedVersion(11.17.0) offline with 11.17.0 cached: %v", err)
	}
	if got.Version != "11.17.0" || got.Local != want {
		t.Errorf("got %+v, want Version 11.17.0 settled by %s", got, want)
	}
	if *calls != 0 {
		t.Errorf("made %d CDN calls; an exact local copy settles the name without one", *calls)
	}
}

// Mendix 9 and 10 are cached under the four-part name the CDN resolved them to
// when they were downloaded, so that is what a three-part request finds: the
// same string the CDN would have returned, highest build first.
func TestResolveTypedVersion_CachedBuildOfARelease(t *testing.T) {
	home := t.TempDir()
	isolateResolution(t, home)
	cached := cacheFakeMx(t, home, "10.24.25.122000", "10.24.25.122571", "10.24.250.1")
	calls := offlineCDN(t)

	got, err := ResolveTypedVersion("10.24.25", "amd64")
	if err != nil {
		t.Fatalf("ResolveTypedVersion(10.24.25) offline with 10.24.25.122571 cached: %v", err)
	}
	if got.Version != "10.24.25.122571" || got.Local != cached["10.24.25.122571"] {
		t.Errorf("got %+v, want the highest cached build 10.24.25.122571", got)
	}
	if *calls != 0 {
		t.Errorf("made %d CDN calls", *calls)
	}
}

// `setup mxruntime` on a machine where only the runtime was copied in.
func TestResolveTypedVersion_CachedRuntimeSettlesTheName(t *testing.T) {
	home := t.TempDir()
	isolateResolution(t, home)
	cacheFakeRuntime(t, home, "11.17.0")
	calls := offlineCDN(t)

	got, err := ResolveTypedVersion("11.17.0", "amd64")
	if err != nil {
		t.Fatalf("ResolveTypedVersion(11.17.0) offline with the 11.17.0 runtime cached: %v", err)
	}
	if got.Version != "11.17.0" || got.Local == "" {
		t.Errorf("got %+v, want 11.17.0 settled by the cached runtime", got)
	}
	if *calls != 0 {
		t.Errorf("made %d CDN calls", *calls)
	}
}

// Control: another version cached is not a substitute (the #808-era rule that
// ResolveMxForNewProject keeps), so offline with no match is still an error —
// one that says the CDN was unreachable and where a local copy was looked for.
func TestResolveTypedVersion_OfflineWithoutLocalCopyFails(t *testing.T) {
	home := t.TempDir()
	isolateResolution(t, home)
	cacheFakeMx(t, home, "11.6.6")
	offlineCDN(t)

	got, err := ResolveTypedVersion("11.17.0", "amd64")
	if err == nil {
		t.Fatalf("ResolveTypedVersion(11.17.0) = %+v offline with only 11.6.6 cached; want an error", got)
	}
	if !errors.Is(err, ErrCDNUnreachable) {
		t.Errorf("error %q does not wrap ErrCDNUnreachable", err)
	}
	if want := filepath.Join(home, ".mxcli", "mxbuild", "11.17.0"); !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not name the cache folder it looked in (%s)", err, want)
	}
}

// Control: with nothing local and the CDN online, resolution is unchanged — a
// three-part 10.x still gains its highest build number from the listing.
func TestResolveTypedVersion_OnlineWithoutLocalCopyAsksTheCDN(t *testing.T) {
	home := t.TempDir()
	isolateResolution(t, home)
	calls := onlineCDN(t, listing10_24_24)

	got, err := ResolveTypedVersion("10.24.24", "amd64")
	if err != nil {
		t.Fatalf("ResolveTypedVersion(10.24.24) online: %v", err)
	}
	if got.Version != "10.24.24.119653" || got.Local != "" {
		t.Errorf("got %+v, want 10.24.24.119653 from the CDN", got)
	}
	if *calls == 0 {
		t.Error("the CDN was not asked; with nothing local it is the only source of the name")
	}
}

// A release line (11.17) asks for the newest patch, which only the CDN knows;
// a cached patch of the line must not answer it.
func TestResolveTypedVersion_ReleaseLineStillAsksTheCDN(t *testing.T) {
	home := t.TempDir()
	isolateResolution(t, home)
	cacheFakeMx(t, home, "11.17.0")
	calls := offlineCDN(t)

	if got, err := ResolveTypedVersion("11.17", "amd64"); err == nil {
		t.Errorf("ResolveTypedVersion(11.17) = %+v offline; a cached patch is not the newest of the line", got)
	}
	if *calls == 0 {
		t.Error("the CDN was not asked for the newest 11.17 patch")
	}
}
