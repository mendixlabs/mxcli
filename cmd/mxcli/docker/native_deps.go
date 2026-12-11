// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"runtime"
	"strings"
)

// nativeDependencyHint names the system package mx or mxbuild failed for want
// of, from what it printed, or returns "" when the failure is something else.
//
// MxBuild for Mendix 9 renders with System.Drawing, which on Linux needs
// libgdiplus. Without it `mx check` prints a .NET stack trace ending in
// "Unable to load shared library 'libgdiplus'", and `mxbuild --serve` answers
// only "The type initializer for 'Gdip' threw an exception." Neither says what
// to install (ako/mxcli#2929). Mendix 10 and later do not need it.
func nativeDependencyHint(output string) string {
	return nativeDependencyHintFor(runtime.GOOS, output)
}

func nativeDependencyHintFor(goos, output string) string {
	if goos != "linux" {
		return ""
	}
	if strings.Contains(output, "libgdiplus") || strings.Contains(output, "type initializer for 'Gdip'") {
		return "MxBuild for Mendix 9 needs libgdiplus on Linux, and it is not installed.\n" +
			"  Install it, then run the command again: sudo apt-get install -y libgdiplus\n" +
			"  (Debian/Ubuntu; on Fedora/RHEL: sudo dnf install libgdiplus)"
	}
	return ""
}

// withNativeDependencyHint appends the hint for output to msg, if there is one.
func withNativeDependencyHint(msg, output string) string {
	if hint := nativeDependencyHint(output); hint != "" {
		return msg + "\n" + hint
	}
	return msg
}
