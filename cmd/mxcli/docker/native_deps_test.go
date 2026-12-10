// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// MxBuild for Mendix 9 draws with System.Drawing, which needs libgdiplus on
// Linux. Without it mx check prints a .NET stack trace and mxbuild --serve
// answers "The type initializer for 'Gdip' threw an exception." — neither
// names the package to install (ako/mxcli#2929). Both outputs below were
// captured from MxBuild 9.24.46 on Ubuntu 24.04 with libgdiplus removed.
const mxCheckNoGdiplus = `Checking app for errors...
ERROR: System.TypeInitializationException: The type initializer for 'Gdip' threw an exception.
 ---> System.DllNotFoundException: Unable to load shared library 'libgdiplus' or one of its dependencies.
/root/.mxcli/mxbuild/9.24.46.136519/modeler/libgdiplus.so: cannot open shared object file: No such file or directory
   at System.Drawing.SafeNativeMethods.Gdip.GdiplusStartup(IntPtr& token, StartupInput& input, StartupOutput& output)`

const mxServeNoGdiplus = `The type initializer for 'Gdip' threw an exception.`

func TestNativeDependencyHint(t *testing.T) {
	for name, out := range map[string]string{"mx check": mxCheckNoGdiplus, "mxbuild --serve": mxServeNoGdiplus} {
		hint := nativeDependencyHintFor("linux", out)
		if !strings.Contains(hint, "apt-get install -y libgdiplus") {
			t.Errorf("%s: want the libgdiplus install command, got %q", name, hint)
		}
	}
	// Controls: other failures, and other platforms, get no hint.
	if hint := nativeDependencyHintFor("linux", "[error] [CE0560] \"The URL of the page must start with a slash.\""); hint != "" {
		t.Errorf("a model error got a hint: %q", hint)
	}
	if hint := nativeDependencyHintFor("windows", mxCheckNoGdiplus); hint != "" {
		t.Errorf("windows got a Linux hint: %q", hint)
	}
}

func TestBuildFailedErrorNamesLibgdiplus(t *testing.T) {
	err := &BuildFailedError{Result: &BuildResult{Message: mxServeNoGdiplus}}
	if runtime.GOOS != "linux" {
		t.Skip("the hint is Linux-only")
	}
	if !strings.Contains(err.Error(), "libgdiplus") {
		t.Errorf("build failure without libgdiplus does not name it:\n%s", err.Error())
	}
}

func TestSettleFailureNamesLibgdiplus(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the hint is Linux-only")
	}
	err := classifySettleFailure(errors.New("exit status 1"), mxCheckNoGdiplus)
	if !strings.Contains(err.Error(), "apt-get install -y libgdiplus") {
		t.Errorf("settle failure without libgdiplus does not name it:\n%s", err.Error())
	}
}

func TestCheckNamesLibgdiplus(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the hint is Linux-only")
	}
	mprPath := v1Fixture(t)
	stubTools(t)
	mxCheckCmd = func(_, _ string, _ []string, w, _ io.Writer) error {
		io.WriteString(w, mxCheckNoGdiplus)
		return errors.New("exit status 1")
	}
	t.Setenv("TMPDIR", t.TempDir())
	var out bytes.Buffer
	err := Check(CheckOptions{ProjectPath: mprPath, MxBuildPath: "mx", Stdout: &out, Stderr: &out, SkipUpdateWidgets: true})
	if err == nil || !strings.Contains(err.Error(), "apt-get install -y libgdiplus") {
		t.Errorf("docker check without libgdiplus: want the install command in the error, got %v", err)
	}
}

// A missing JDK on Linux names the distribution package, not only Temurin:
// MxBuild 9 needs JDK 17, which Ubuntu ships as openjdk-17-jdk-headless
// (ako/mxcli#2929).
func TestResolveJDK_LinuxNamesThePackage(t *testing.T) {
	e := jdkEnv{
		goos:         "linux",
		getenv:       func(string) string { return "" },
		lookPath:     func(string) (string, error) { return "", os.ErrNotExist },
		evalSymlinks: func(p string) (string, error) { return p, nil },
		isJDK:        func(string, int) bool { return false },
		glob:         filepath.Glob,
		searchPaths:  func(int) []string { return nil },
		versionOf:    func(string) string { return "" },
	}
	_, err := resolveJDKWith(e, 17)
	if err == nil || !strings.Contains(err.Error(), "apt-get install -y openjdk-17-jdk-headless") {
		t.Errorf("want the apt package for JDK 17 in the error, got %v", err)
	}
	e.goos = "windows"
	if _, err := resolveJDKWith(e, 17); err == nil || strings.Contains(err.Error(), "apt-get") {
		t.Errorf("windows should not be told to apt-get: %v", err)
	}
}
