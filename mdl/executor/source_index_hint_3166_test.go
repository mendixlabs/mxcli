// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3166 (mendixlabs/mxcli#2201): the hint printed before the
// implicit source-index build said "pass --no-build", which is a flag of the
// separate `mxcli search` command only — through `-c "SEARCH …"` it is an
// unknown flag, and agents that followed the hint got an error. The hint
// must name the command that takes it.
func TestSourceIndexBuildNotice_NamesTheCommandThatTakesNoBuild(t *testing.T) {
	if !strings.Contains(sourceIndexBuildNotice, "mxcli search") || !strings.Contains(sourceIndexBuildNotice, "--no-build") {
		t.Errorf("notice %q must name `mxcli search … --no-build`", sourceIndexBuildNotice)
	}
}
