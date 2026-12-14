// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
)

// resolveTypedVersion turns a hand-typed --version into the version its
// artifacts are published under, or exits with what is published for its
// release line.
//
// A copy already on the machine settles it without the network
// (mendixlabs/mxcli#2158). Otherwise the CDN does: a three-part 9.x/10.x
// version gains its build number, and a major.minor one (9.24) becomes the
// newest published patch of that line (ako/mxcli#2930). Either is printed, so
// the user sees which build they got. A three-part version older than its
// line's newest patch gets a note saying so — unless a local copy settled it:
// the user has that version, and the note's CDN listing would stall a machine
// whose network drops packets instead of refusing them.
func resolveTypedVersion(typed string) string {
	tv, err := docker.ResolveTypedVersion(typed, runtime.GOARCH)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		if !errors.Is(err, docker.ErrCDNUnreachable) {
			if avail := docker.CDNReleasesFor(majorMinorOf(typed), runtime.GOARCH); len(avail) > 0 {
				fmt.Fprintf(os.Stderr, "  Published for %s: %s\n",
					majorMinorOf(typed), strings.Join(avail[:minInt(len(avail), 8)], ", "))
			}
		}
		os.Exit(1)
	}
	if tv.Version != typed {
		fmt.Printf("Resolved Mendix %s to %s\n", typed, tv.Version)
	}
	if tv.Local != "" {
		return tv.Version
	}
	if note := docker.NewerPatchNote(typed, tv.Version, runtime.GOARCH); note != "" {
		fmt.Println(note)
	}
	return tv.Version
}

// sameRelease reports whether a created project's version is the requested
// one: equal, or the requested three-part release with a build number added.
// Mendix 9/10 stamp four parts, and a three-part request settled by a local
// copy (mendixlabs/mxcli#2158) names the release without its build. Another
// release, or another build of a four-part request, is not the same.
func sameRelease(requested, created string) bool {
	if created == requested {
		return true
	}
	return len(strings.Split(requested, ".")) == 3 &&
		strings.HasPrefix(created, requested+".") &&
		len(strings.Split(created, ".")) == 4
}
