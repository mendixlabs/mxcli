// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// TypedVersion is a hand-typed --version resolved to the name its artifacts
// carry.
type TypedVersion struct {
	// Version is the resolved version string.
	Version string
	// Local is the installed or cached copy that settled the name, or "" when
	// the CDN did.
	Local string
}

// ErrCDNUnreachable marks a resolution that failed because the CDN could not
// be asked, as opposed to one the CDN answered with "no such release".
var ErrCDNUnreachable = errors.New("the Mendix CDN could not be reached")

// ResolveTypedVersion resolves a hand-typed --version for `new` and `setup`.
//
// What is already on the machine is asked first (mendixlabs/mxcli#2158). The
// CDN is only consulted to learn the name a release is published under, and a
// local copy carries that name already: Mendix 11 is cached and installed
// under the three-part name the CDN uses, and a Mendix 9/10 download is cached
// under the four-part name the CDN resolved it to. Asking the CDN first made
// every air-gapped machine fail, the installed version notwithstanding.
//
// Only a three-part version is looked up locally. A four-part one is exact and
// needs no resolution at all, and a release line (11.17) asks for the newest
// patch, which only the CDN knows.
func ResolveTypedVersion(typed, goarch string) (TypedVersion, error) {
	typed = strings.TrimSpace(typed)
	if version, path := localRelease(typed); version != "" {
		return TypedVersion{Version: version, Local: path}, nil
	}
	v, err := ResolveCDNVersion(typed, goarch)
	if err != nil {
		if errors.Is(err, ErrCDNUnreachable) {
			return TypedVersion{}, offlineError(typed, err)
		}
		return TypedVersion{}, err
	}
	return TypedVersion{Version: v}, nil
}

// localRelease returns the version name and path of a local copy of release
// typed (a three-part version): an exact-version mx (Studio Pro, the install
// locations, the mxbuild cache) or cached runtime, else the highest build
// typed.N of either. ("", "") when there is none.
//
// Another release is never a substitute — `mx create-project` stamps a new
// project with the binary's own version.
func localRelease(typed string) (version, path string) {
	if parts, ok := parseVersionParts(typed); !ok || len(parts) != 3 {
		return "", ""
	}
	if p := localMxForVersion(typed); p != "" {
		return typed, p
	}
	if p := CachedRuntimePath(typed); p != "" {
		return typed, p
	}

	// A build of the release: typed.N, four numeric parts.
	consider := func(v, p string) {
		if !strings.HasPrefix(v, typed+".") {
			return
		}
		vp, ok := parseVersionParts(v)
		if !ok || len(vp) != 4 {
			return
		}
		if version != "" {
			if cur, _ := parseVersionParts(version); compareVersionParts(vp, cur) <= 0 {
				return
			}
		}
		version, path = v, p
	}
	for _, p := range globVersionedMatches(mendixSearchPaths(mxBinaryName())) {
		consider(versionFromPath(p), p)
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs, _ := filepath.Glob(filepath.Join(home, ".mxcli", "mxbuild", typed+".*"))
		for _, d := range dirs {
			v := filepath.Base(d)
			if p := cachedMxPathOn(runtime.GOOS, v); p != "" {
				consider(v, p)
			}
		}
		dirs, _ = filepath.Glob(filepath.Join(home, ".mxcli", "runtime", typed+".*"))
		for _, d := range dirs {
			v := filepath.Base(d)
			if p := CachedRuntimePath(v); p != "" {
				consider(v, p)
			}
		}
	}
	return version, path
}

// offlineError says that neither the CDN nor the machine could settle the
// version, and where a local copy would have been found.
func offlineError(typed string, cause error) error {
	var where []string
	if d, err := MxBuildCacheDir(typed); err == nil {
		where = append(where, d)
	}
	if d, err := RuntimeCacheDir(typed); err == nil {
		where = append(where, d)
	}
	hint := ""
	if parts, ok := parseVersionParts(typed); ok && len(parts) == 3 {
		hint = fmt.Sprintf(" (or %s.<build> for Mendix 9/10), or an installed Studio Pro %s", typed, typed)
	}
	return fmt.Errorf("%w; no local copy of Mendix %s was found either.\n"+
		"  Offline, mxcli uses an MxBuild or runtime already on this machine: looked in %s%s",
		cause, typed, strings.Join(where, " and "), hint)
}

// cdnUnreachable wraps a transport failure so that callers can tell it from a
// release the CDN does not have, without changing the message.
type cdnUnreachable struct{ err error }

func (e cdnUnreachable) Error() string        { return e.err.Error() }
func (e cdnUnreachable) Unwrap() error        { return e.err }
func (e cdnUnreachable) Is(target error) bool { return target == ErrCDNUnreachable }
