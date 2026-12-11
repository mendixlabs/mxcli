// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
)

// resolveTypedVersion turns a hand-typed --version into the version the CDN
// publishes, or exits with what is published for its release line.
//
// A three-part 9.x/10.x version gains its build number, and a major.minor one
// (9.24) becomes the newest published patch of that line (ako/mxcli#2930).
// Either is printed, so the user sees which build they got. A three-part
// version older than its line's newest patch gets a note saying so.
func resolveTypedVersion(typed string) string {
	resolved, err := docker.ResolveCDNVersion(typed, runtime.GOARCH)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		if avail := docker.CDNReleasesFor(majorMinorOf(typed), runtime.GOARCH); len(avail) > 0 {
			fmt.Fprintf(os.Stderr, "  Published for %s: %s\n",
				majorMinorOf(typed), strings.Join(avail[:minInt(len(avail), 8)], ", "))
		}
		os.Exit(1)
	}
	if resolved != typed {
		fmt.Printf("Resolved Mendix %s to %s\n", typed, resolved)
	}
	if note := docker.NewerPatchNote(typed, resolved, runtime.GOARCH); note != "" {
		fmt.Println(note)
	}
	return resolved
}
