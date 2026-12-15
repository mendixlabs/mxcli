// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"archive/zip"
	"path/filepath"
	"strings"
)

// runningJava is the app's own Java as the running runtime loaded it: the
// classes of deployment/model/bundles/project.jar, generated proxies left out,
// as they were when the runtime last started.
//
// A reload re-reads the model but never loads new classes, so a build that
// changed one must be applied as a restart. mxbuild --serve says so in
// restartRequired, but not always: after a `test --attach` run had built
// through the same serve process, it answered the next Java-action body change
// with a reload, and the runtime kept running the old code until something
// restarted it (ako/mxcli#3063, upstream mendixlabs/mxcli#2135). The jar is what
// the runtime will run, so it is what decides.
type runningJava struct {
	jar     string
	classes map[string]uint32 // nil: no readable jar at the start, so no baseline
}

func newRunningJava(deployDir string) *runningJava {
	r := &runningJava{jar: filepath.Join(deployDir, "model", "bundles", "project.jar")}
	r.classes = userJavaClasses(r.jar)
	return r
}

// restartFor returns build, or a copy marked restart-required when the jar now
// holds other user classes than the runtime started with.
func (r *runningJava) restartFor(build *BuildResult) *BuildResult {
	if build == nil || build.RestartRequired || r == nil || r.classes == nil {
		return build
	}
	now := userJavaClasses(r.jar)
	if now == nil || sameClasses(r.classes, now) {
		return build
	}
	b := *build
	b.RestartRequired = true
	b.ColdRestart = false
	return &b
}

// restarted records that the runtime has just started on the jar as it is now.
func (r *runningJava) restarted() {
	if r != nil {
		r.classes = userJavaClasses(r.jar)
	}
}

// userJavaClasses maps each class of the jar the app's own Java compiles to,
// to its CRC-32; nil when the jar cannot be read. Generated proxies are left
// out: ordinary model edits rewrite them (a new microflow adds a call stub) and
// mxbuild applies those as reloads, which a restart per edit would undo
// (ako/mxcli#2724).
func userJavaClasses(jar string) map[string]uint32 {
	zr, err := zip.OpenReader(jar)
	if err != nil {
		return nil
	}
	defer zr.Close()
	out := map[string]uint32{}
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".class") || strings.Contains("/"+f.Name, "/proxies/") {
			continue
		}
		out[f.Name] = f.CRC32
	}
	return out
}

func sameClasses(a, b map[string]uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for name, sum := range a {
		if got, ok := b[name]; !ok || got != sum {
			return false
		}
	}
	return true
}
