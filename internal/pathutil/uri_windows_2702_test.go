// SPDX-License-Identifier: Apache-2.0

package pathutil

import (
	"net/url"
	"testing"
)

// ako/mxcli#2702 (upstream mendixlabs/mxcli#1987): on Windows a file URL's
// path is "/D:/Project/x.xml", and keeping that leading slash before the
// drive letter gave "\D:\Project\x.xml" — "The filename, directory name, or
// volume label syntax is incorrect". Every MetadataUrl form went through it:
// a relative path and "D:/..." are normalized to file:///D:/... and read back,
// and a file:///D:/... read as the drive-less "\D:\..." was then not absolute,
// so the project directory was joined in front of it a second time.
//
// The conversion takes the platform as a parameter so this runs on every CI.
func TestFileURLPath_Windows(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"file:///D:/Project/contracts/Service.xml", `D:\Project\contracts\Service.xml`},
		{"file:///c:/x.xml", `c:\x.xml`},
		{"file:///C:/", `C:\`},
		{"file://localhost/D:/x.xml", `D:\x.xml`},
		{"file://D:/x.xml", `D:\x.xml`}, // authority read as the drive
		{"file:///D:/My%20Docs/x.xml", `D:\My Docs\x.xml`},
		{"file://server/share/x.xml", `\\server\share\x.xml`}, // UNC
		{"file:///no/drive.xml", `\no\drive.xml`},
	}
	for _, tt := range tests {
		u, err := url.Parse(tt.in)
		if err != nil {
			t.Fatalf("parse %q: %v", tt.in, err)
		}
		if got := fileURLPath(u, true); got != tt.want {
			t.Errorf("fileURLPath(%q, windows) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// Control: on other platforms the path is the URL's path, as before.
func TestFileURLPath_Unix(t *testing.T) {
	for in, want := range map[string]string{
		"file:///home/user/x.xml":    "/home/user/x.xml",
		"file:///D:/x.xml":           "/D:/x.xml", // a legal POSIX path; left alone
		"file://localhost/tmp/x.xml": "/tmp/x.xml",
	} {
		u, _ := url.Parse(in)
		if got := fileURLPath(u, false); got != want {
			t.Errorf("fileURLPath(%q, unix) = %q, want %q", in, got, want)
		}
	}
}
