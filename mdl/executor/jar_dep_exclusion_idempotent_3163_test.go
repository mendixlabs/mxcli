// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// ako/mxcli#3163. `alter module … set jar dependency 'g:a' add exclusion 'g:x'`
// worked once and then failed on every re-run with "exclusion … already
// exists", rolling back the statements before it. An exclusion is a set
// member: the statement's outcome — the exclusion is there — already holds, so
// a re-run is unchanged, not an error.
func TestJarDepExclusion3163_AddingAnExistingExclusionIsANoOp(t *testing.T) {
	ms := &types.ModuleSettings{JarDependencies: []*types.JarDependency{{
		GroupID: "org.apache.commons", ArtifactID: "commons-text", Version: "1.12.0", IsIncluded: true,
	}}}
	add := &ast.AddJarDepExclusionAction{Coordinate: "org.apache.commons:commons-text", Exclusion: "org.apache.commons:commons-lang3"}
	if _, err := applyJarDepAction(ms, add, "MyModule"); err != nil {
		t.Fatalf("first add: %v", err)
	}
	skip, err := applyJarDepAction(ms, add, "MyModule")
	if err != nil {
		t.Fatalf("re-running the add failed: %v", err)
	}
	if n := len(ms.JarDependencies[0].Exclusions); n != 1 {
		t.Errorf("exclusions = %d, want 1 (no duplicate)", n)
	}
	if !strings.Contains(skip, "commons-lang3") {
		t.Errorf("skip notice = %q, want one naming the exclusion", skip)
	}
}
