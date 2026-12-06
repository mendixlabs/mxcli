// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ako/mxcli#2825 (mendixlabs/mxcli#2052): the devcontainer linked
// chromium_headless_shell-*/chrome-linux/headless_shell, the arm64 layout. On
// x64 the headless shell playwright-core installs is Chrome for Testing's
// chrome-headless-shell-linux64/chrome-headless-shell, so the glob matched
// nothing, `ln -sf` made a dangling link and the image build still passed —
// playwright-cli then failed at its first launch.

// headlessShellLinkStep is the shell the Dockerfile runs after installing the
// browsers: everything after the chmod of the browsers path, to the end of the
// RUN instruction.
func headlessShellLinkStep(t *testing.T) string {
	t.Helper()
	df := generateDockerfile("MyApp", "App.mpr", "docker")
	const after = `chmod -R a+rX "$PLAYWRIGHT_BROWSERS_PATH" && \`
	i := strings.Index(df, after)
	if i < 0 {
		t.Fatal("Dockerfile no longer chmods the browsers path; update this test")
	}
	var b strings.Builder
	for _, line := range strings.Split(df[i+len(after):], "\n")[1:] {
		// Docker joins a `\`-continued line onto the next, as one shell line.
		cont := strings.HasSuffix(line, `\`)
		b.WriteString(strings.TrimSuffix(line, `\`) + " ")
		if !cont {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// runLinkStep runs the step against a browsers path holding the given files,
// with the link target moved into the test's directory.
func runLinkStep(t *testing.T, files ...string) (link string, err error, out string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the step runs under the image's sh")
	}
	dir := t.TempDir()
	browsers := filepath.Join(dir, "ms-playwright")
	for _, f := range files {
		p := filepath.Join(browsers, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link = filepath.Join(dir, "mx-headless-shell")
	step := strings.ReplaceAll(headlessShellLinkStep(t), "/usr/local/bin/mx-headless-shell", link)
	cmd := exec.Command("sh", "-c", step)
	cmd.Env = append(os.Environ(), "PLAYWRIGHT_BROWSERS_PATH="+browsers)
	b, err := cmd.CombinedOutput()
	return link, err, string(b)
}

func TestDockerfileHeadlessShellLink_ResolvesOnEveryLayout(t *testing.T) {
	for _, tc := range []struct{ arch, bin string }{
		{"x64-chrome-for-testing", "chromium_headless_shell-1229/chrome-headless-shell-linux64/chrome-headless-shell"},
		{"arm64-playwright-build", "chromium_headless_shell-1229/chrome-linux/headless_shell"},
	} {
		t.Run(tc.arch, func(t *testing.T) {
			link, err, out := runLinkStep(t, tc.bin, "chromium-1229/chrome-linux64/chrome")
			if err != nil {
				t.Fatalf("link step failed: %v\n%s", err, out)
			}
			target, err := filepath.EvalSymlinks(link)
			if err != nil {
				dest, _ := os.Readlink(link)
				t.Fatalf("mx-headless-shell does not resolve (points at %q): %v", dest, err)
			}
			if !strings.HasSuffix(target, tc.bin) {
				t.Errorf("mx-headless-shell resolves to %s, want the headless shell %s", target, tc.bin)
			}
		})
	}
}

// With no headless shell at all the image build has to fail, so the next
// layout change breaks the build rather than the first browser test.
func TestDockerfileHeadlessShellLink_FailsTheBuildWhenNoneIsFound(t *testing.T) {
	link, err, out := runLinkStep(t, "chromium-1229/chrome-linux64/chrome")
	if err == nil {
		dest, _ := os.Readlink(link)
		t.Fatalf("link step succeeded with no headless shell installed (link -> %q)\n%s", dest, out)
	}
	if _, statErr := os.Lstat(link); statErr == nil {
		t.Error("a link was left behind although the step failed")
	}
}

// The config names an executablePath and no channel, and on Linux playwright
// turns the Chromium sandbox ON for that case (only its own chromium /
// chrome-for-testing channels default to off). Inside a container that needs
// unprivileged user namespaces many hosts deny, so the launch failed with
// "Chromium sandboxing failed!" once the path was right.
func TestGeneratePlaywrightConfig_DisablesTheChromiumSandbox(t *testing.T) {
	var v struct {
		Browser struct {
			LaunchOptions struct {
				ChromiumSandbox *bool `json:"chromiumSandbox"`
			} `json:"launchOptions"`
		} `json:"browser"`
	}
	if err := json.Unmarshal([]byte(generatePlaywrightConfig()), &v); err != nil {
		t.Fatal(err)
	}
	if s := v.Browser.LaunchOptions.ChromiumSandbox; s == nil || *s {
		t.Errorf("launchOptions.chromiumSandbox = %v, want false", s)
	}
}
