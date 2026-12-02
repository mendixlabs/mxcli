// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/security"
)

// ako/mxcli#2730 (upstream mendixlabs/mxcli#2004): a Marketplace module held a
// microflow and a snippet both named Lib.Overview. The walk keyed documents
// by name, so a menu item calling the microflow — which the role may not
// execute — reached the snippet instead, and SEC012 reported every attribute
// the snippet's nested snippet shows (CE2729) where mx check reports nothing.

func (f *readAccessFixture) typedRef(sourceType, source, kind, targetType, target string) {
	f.exec(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetName, RefKind, ModuleName, ProjectId, SnapshotId)
		VALUES (?,?,?,?,?,?,?,?,?)`, sourceType, "s-"+sourceType+source, source, targetType, target, kind, moduleFromQualified(source), "default", "s1")
}

func (f *readAccessFixture) menuFlow(flow string) {
	f.n++
	f.exec(`INSERT INTO navigation_menu_items (ProfileName, ItemPath, Depth, Caption, ActionType, TargetMicroflow, ProjectId, SnapshotId)
		VALUES (?,?,?,?,?,?,?,?)`, "Responsive", string(rune('a'+f.n)), 0, flow, "MicroflowAction", flow, "default", "s1")
}

func sameNameFixture(t *testing.T) *readAccessFixture {
	f := reachFixture(t, security.SecurityLevelProduction)
	// Probe.SNIP_Timeline shows Title, which ProbeUser may not read.
	f.snippetDoc("Probe.SNIP_Timeline")
	f.typedRef("SNIPPET", "Probe.SNIP_Timeline", "datasource", "ENTITY", "Probe.Ticket")
	f.typedRef("SNIPPET", "Probe.SNIP_Timeline", "member", "ATTRIBUTE", "Probe.Ticket.Title")
	// The snippet Probe.Overview holds it; the microflow Probe.Overview opens
	// a page ProbeUser may not view, and only Probe.Runner may execute it.
	f.snippetDoc("Probe.Overview")
	f.typedRef("SNIPPET", "Probe.Overview", "snippet_call", "SNIPPET", "Probe.SNIP_Timeline")
	f.pageDoc("Probe.OverviewForm")
	f.page("Probe.OverviewForm", "Probe.Runner")
	f.typedRef("PAGE", "Probe.OverviewForm", "snippet_call", "SNIPPET", "Probe.Overview")
	f.typedRef("MICROFLOW", "Probe.Overview", "show_page", "PAGE", "Probe.OverviewForm")
	f.execute("Probe.Overview", "Probe.Runner")
	f.menuFlow("Probe.Overview")
	return f
}

func TestReachablePageRead_MicroflowAndSnippetOfOneName_2730(t *testing.T) {
	f := sameNameFixture(t)
	if vs := f.checkReach(); len(vs) != 0 {
		var msgs []string
		for _, v := range vs {
			msgs = append(msgs, v.Message)
		}
		t.Errorf("the menu's microflow, which ProbeUser may not execute, reached the snippet of its name:\n%s", strings.Join(msgs, "\n"))
	}

	// Control: a page ProbeUser may view that holds the snippet reaches it,
	// and the attribute is reported.
	f = sameNameFixture(t)
	f.pageDoc("Probe.Home")
	f.page("Probe.Home", "Probe.User")
	f.typedRef("PAGE", "Probe.Home", "snippet_call", "SNIPPET", "Probe.Overview")
	f.menuItem("Probe.Home")
	got := reported(f.checkReach())
	if len(got) != 1 || got[0] != "Probe.SNIP_Timeline" {
		t.Errorf("reported %v, want the snippet Probe.SNIP_Timeline", got)
	}
}
