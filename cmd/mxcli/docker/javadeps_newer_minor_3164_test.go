// SPDX-License-Identifier: Apache-2.0

package docker

import "testing"

// ako/mxcli#3164. commons-text 1.12.0 asks for commons-lang3 3.14.0, so Gradle
// resolves a declared commons-lang3 3.12.0 to 3.14.0, and vendorlib holds only
// commons-lang3-3.14.0.jar. sync-java-deps then exited 1 with "still missing …
// 3.12.0" on every run, though mx check was clean. The requester is TRANSITIVE,
// so the declarations alone (#1450) cannot show it; what can is that Gradle
// keeps the newest requested version, so a newer release of the same major in
// vendorlib is the declared jar after conflict resolution.
func TestUnvendoredJarDependencies3164_NewerMinorOfSameMajorSatisfies(t *testing.T) {
	for _, vendored := range []string{"commons-lang3-3.14.0.jar", "commons-lang3-3.12.1.jar"} {
		dir := t.TempDir()
		writeVendoredJar(t, dir, vendored)
		deps := []JarDependencyRef{{Group: "org.apache.commons", Artifact: "commons-lang3", Version: "3.12.0"}}
		if got := UnvendoredJarDependencies(dir, deps); len(got) != 0 {
			t.Errorf("declared 3.12.0 with %s vendored: reported missing %v", vendored, got)
		}
	}
	// Controls: older, another major, or a qualifier is not the declared jar.
	for _, vendored := range []string{"commons-lang3-3.11.0.jar", "commons-lang3-4.0.0.jar", "commons-lang3-3.14.0-beta.jar"} {
		dir := t.TempDir()
		writeVendoredJar(t, dir, vendored)
		deps := []JarDependencyRef{{Group: "org.apache.commons", Artifact: "commons-lang3", Version: "3.12.0"}}
		if got := UnvendoredJarDependencies(dir, deps); len(got) != 1 {
			t.Errorf("declared 3.12.0 with %s vendored: got %v, want it missing", vendored, got)
		}
	}
}
