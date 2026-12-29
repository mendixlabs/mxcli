// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"testing"

	"github.com/mendixlabs/mxcli/sdk/security"
)

// ako/mxcli#3357 (mendixlabs/mxcli#2273): SEC012 claimed CE2729 for an
// attribute read only inside a text template parameter's expression
// (`{1} = if $currentObject/IsTruck then $currentObject/M.B_Truck/M.Truck/Model
// else …`), which mxbuild does not check. Measured on MxBuild 11.18.0, a fresh
// app per case: an unreadable attribute in such an expression — through an
// association or directly on the context object — is 0 errors; the same path
// as the whole parameter (stored as an attribute binding) is CE2729, and so is
// a direct read in a widget's visibility expression.
func TestReachablePageRead_TemplateExpressionReadIsSilent(t *testing.T) {
	f := reachFixture(t, security.SecurityLevelProduction)
	f.pageDoc("Probe.P_Menu")
	f.page("Probe.P_Menu", "Probe.User")
	f.ref("Probe.P_Menu", "datasource", "ENTITY", "Probe.Ticket")
	f.exec(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetName, RefKind, Via, ModuleName, ProjectId, SnapshotId)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, "DOC", "s-Probe.P_Menu", "Probe.P_Menu", "ATTRIBUTE", "Probe.Ticket.Title",
		"member", "template_expression", "Probe", "default", "s1")
	f.menuItem("Probe.P_Menu")
	if got := f.checkReach(); len(got) != 0 {
		t.Fatalf("a read only in a template parameter expression must not be reported, got %v", got)
	}

	// Control: the same member also bound by a widget is reported.
	f.ref("Probe.P_Menu", "member", "ATTRIBUTE", "Probe.Ticket.Title")
	oneViolation(t, f.checkReach())
}
