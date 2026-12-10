// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The registration Java action's body becomes the body of the generated
// executeAction() method, so the request handler is an anonymous class. Static
// members in an anonymous (or other inner) class are Java 16+ (JEP 395); a
// Mendix 9 project compiles on Java 11, where every one of them is an error and
// `mxcli test --local` never runs a test (ako/mxcli#2934).
var staticMember = regexp.MustCompile(`(?m)^\s*(?:(?:public|private|protected|final|abstract)\s+)*static\s`)

func TestEndpointJavaDeclaresNoStaticMembers(t *testing.T) {
	for _, m := range staticMember.FindAllString(endpointJava, -1) {
		t.Errorf("static member in the handler, illegal before Java 16: %q", strings.TrimSpace(m))
	}
}

// TestEndpointJavaCompilesOnJava11 compiles the handler with `javac --release
// 11`. The Mendix API is not on the class path, so the missing-package errors
// are expected; what must not appear is a Java 11 language error.
func TestEndpointJavaCompilesOnJava11(t *testing.T) {
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("no javac on PATH; TestEndpointJavaDeclaresNoStaticMembers still guards the static members")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "RegisterTestEndpoint.java")
	body := "public class RegisterTestEndpoint {\n  public java.lang.Boolean executeAction() throws Exception {\n" +
		endpointJava + "\n  }\n}\n"
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command(javac, "--release", "11", "-Xmaxerrs", "10000", "-d", filepath.Join(dir, "out"), src).CombinedOutput()
	if strings.Contains(string(out), "invalid") && strings.Contains(string(out), "release") {
		t.Skipf("this javac cannot target release 11: %s", out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		i := strings.Index(line, "error: ")
		if i < 0 {
			continue
		}
		msg := line[i+len("error: "):]
		switch {
		case strings.HasPrefix(msg, "package com.mendix"),
			strings.HasPrefix(msg, "cannot find symbol"),
			strings.HasPrefix(msg, "method does not override"): // its supertype is the missing RequestHandler
			continue
		}
		t.Errorf("javac --release 11: %s", line)
	}
}
