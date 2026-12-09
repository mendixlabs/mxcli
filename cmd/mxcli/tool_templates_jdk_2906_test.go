// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// ako/mxcli#2906 (mendixlabs/mxcli#2060): a project from `mxcli new --version
// 11.17.0` did not boot in the Dev Container `mxcli new` generated for it —
// "JDK 25 not found". Since 11.14 a blank app asks for Java 25 (JavaVersion),
// mxcli resolves the JDK from that setting, and the template installed only
// temurin-21-jdk. Both releases a Mendix 10/11 project can ask for are
// installed: the setting can change after the container is built (an `alter
// settings`, an upgrade), and the JDK is chosen per project, never from PATH.
func TestGenerateDockerfile_InstallsEveryJDKAProjectCanAskFor(t *testing.T) {
	for _, runtime := range []string{"docker", "podman"} {
		df := generateDockerfile("MyApp", "App.mpr", runtime)
		for _, pkg := range []string{"temurin-21-jdk", "temurin-25-jdk"} {
			if !strings.Contains(df, "       "+pkg+" \\\n") {
				t.Errorf("%s Dockerfile does not install %s", runtime, pkg)
			}
		}
	}
}
