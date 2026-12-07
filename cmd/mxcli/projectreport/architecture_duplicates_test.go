// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// flowMDL writes a microflow as the source table holds it: a header, layout
// annotations around each statement, and a grant after the body.
func flowMDL(qn string, stmts ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "create or modify microflow %s (\n  @position(100, 0)\n  $Order: Sales.Order\n)\nfolder 'X'\nbegin\n  @start(100, 200)\n", qn)
	for i, s := range stmts {
		fmt.Fprintf(&b, "  @position(%d, 200)\n  @size(200, 60)\n  %s\n", 200+100*i, s)
	}
	fmt.Fprintf(&b, "  return;\nend;\n\ngrant execute on microflow %s to Sales.User;\n", qn)
	return b.String()
}

var orderStmts = []string{
	"$Lines = retrieve $Order/Sales.Line_Order;",
	"$Total = sum($Lines, Amount);",
	"change $Order (Total = $Total);",
	"commit $Order;",
	"log info node 'Sales' 'Order total set';",
	"show message information 'Saved';",
}

// renamed is orderStmts with every variable renamed: the same flow.
var renamed = []string{
	"$OrderLines = retrieve $Order/Sales.Line_Order;",
	"$Sum = sum($OrderLines, Amount);",
	"change $Order (Total = $Sum);",
	"commit $Order;",
	"log info node 'Sales' 'Order total set';",
	"show message information 'Saved';",
}

func dupFixture(t *testing.T) *fixture {
	f := archFixture(t)
	f.source("Sales.ACT_Order_Save", flowMDL("Sales.ACT_Order_Save", orderStmts...))
	// A copy with renamed variables and its own layout: the same.
	f.source("Sales.ACT_Order_Save_2", strings.Replace(flowMDL("Sales.ACT_Order_Save_2", renamed...), "@position(300, 200)", "@position(999, 40)", 1))
	f.source("Billing.ACT_Order_Copy", flowMDL("Billing.ACT_Order_Copy", orderStmts...))
	// Changed in one place out of seven: similar, not the same.
	changed := append([]string{}, orderStmts...)
	changed[5] = "show message information 'Order saved';"
	f.source("Sales.ACT_Order_Save_Edited", flowMDL("Sales.ACT_Order_Save_Edited", changed...))
	// The same statements on another entity: not a copy.
	other := make([]string, len(orderStmts))
	for i, s := range orderStmts {
		other[i] = strings.NewReplacer("Sales.Line_Order", "Billing.Line_Invoice", "'Sales'", "'Billing'", "Order total", "Invoice total", "'Saved'", "'Booked'").Replace(s)
	}
	f.source("Billing.ACT_Invoice_Save", flowMDL("Billing.ACT_Invoice_Save", other...))
	// Another body, copied once.
	lines := []string{"$L = retrieve $Order/Sales.Line_Order;", "delete $L;", "change $Order (Total = 0);", "commit $Order;", "close page;"}
	f.source("Sales.ACT_Line_Delete", flowMDL("Sales.ACT_Line_Delete", lines...))
	f.source("Billing.ACT_Line_Delete", flowMDL("Billing.ACT_Line_Delete", lines...))
	// Tiny flows coincide without being copies.
	f.source("Sales.SUB_Commit", flowMDL("Sales.SUB_Commit", "commit $Order;"))
	f.source("Billing.SUB_Commit", flowMDL("Billing.SUB_Commit", "commit $Order;"))
	// A Marketplace copy is not the app's.
	f.source("Mkt.ACT_Order_Save", flowMDL("Mkt.ACT_Order_Save", orderStmts...))
	// An excluded document is left out.
	f.source("Sales.Probe_Copy", flowMDL("Sales.Probe_Copy", orderStmts...))
	return f
}

func TestArchitectureDuplicates(t *testing.T) {
	f := dupFixture(t)
	d, err := CollectArchitecture(f.cat, ArchitectureOptions{ExcludeDocs: []string{"Sales.Probe_*"}})
	if err != nil {
		t.Fatal(err)
	}
	if !d.SourceIndexed {
		t.Fatal("the source table has rows: indexed")
	}
	var rows []string
	for _, g := range d.Duplicates {
		rows = append(rows, fmt.Sprintf("%s same=%v %.0f-%.0f n=%d identical=%v",
			strings.Join(g.Members, "+"), g.Same, 100*g.MinSimilarity, 100*g.MaxSimilarity, g.Statements, g.Identical))
	}
	// Two families. The line flows are all the same. The order flows: three
	// the same, and an edited copy sharing 6 of its 7 statements with them,
	// in one row with them — not once per member.
	want := []string{
		"Billing.ACT_Line_Delete+Sales.ACT_Line_Delete same=true 100-100 n=6 identical=[]",
		"Billing.ACT_Order_Copy+Sales.ACT_Order_Save+Sales.ACT_Order_Save_2+Sales.ACT_Order_Save_Edited same=false 86-86 n=7 identical=[[Billing.ACT_Order_Copy Sales.ACT_Order_Save Sales.ACT_Order_Save_2]]",
	}
	if got := strings.Join(rows, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("families:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func TestArchitectureDuplicatesRender(t *testing.T) {
	f := dupFixture(t)
	d, err := CollectArchitecture(f.cat, ArchitectureOptions{ExcludeDocs: []string{"Sales.Probe_*"}})
	if err != nil {
		t.Fatal(err)
	}
	env, _ := NewEnvelope("architecture", "App", "now", "test", d, ArchitectureMethod, ArchitectureLimits, nil)
	doc, err := RenderArchitecture(env, &Annotations{Items: map[string]Note{
		"duplicate:Billing.ACT_Order_Copy": {Status: "intended", Note: "kept apart on purpose"}}})
	if err != nil {
		t.Fatal(err)
	}
	md := renderDoc(t, doc)
	mustContain(t, md, "## Duplicated microflows",
		"| `Billing.ACT_Line_Delete`, `Sales.ACT_Line_Delete` | same | 6 | open | `duplicate:Billing.ACT_Line_Delete` |",
		"similar (86%); the same: `Billing.ACT_Order_Copy` = `Sales.ACT_Order_Save` = `Sales.ACT_Order_Save_2`",
		"intended: kept apart on purpose", "| duplicated flows | 6 ")

	// Without the source table, the section says so instead of "none".
	d.SourceIndexed, d.Duplicates = false, nil
	env, _ = NewEnvelope("architecture", "App", "now", "test", d, ArchitectureMethod, ArchitectureLimits, nil)
	doc, _ = RenderArchitecture(env, nil)
	mustContain(t, renderDoc(t, doc), "Not checked")
}

func renderDoc(t *testing.T, doc Doc) string {
	t.Helper()
	var b bytes.Buffer
	if err := RenderMarkdown(&b, doc); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestNormalizeFlowBody(t *testing.T) {
	a := normalizeFlowBody(flowMDL("A.X", orderStmts...))
	b := normalizeFlowBody(flowMDL("A.Y", renamed...))
	if strings.Join(a, "\n") != strings.Join(b, "\n") || len(a) != 7 {
		t.Errorf("a %q\nb %q", a, b)
	}
	// A string literal is kept as written: '$Order' in a message is text.
	c := normalizeFlowBody(flowMDL("A.Z", "log info node 'S' 'see $Total';"))
	if !strings.Contains(strings.Join(c, "\n"), "'see $Total'") {
		t.Errorf("literal rewritten: %q", c)
	}
}

// A is like B and B like C: one family, with the range of how alike.
func TestDuplicateFamilies(t *testing.T) {
	base := []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8", "s9", "s10"}
	b := append(append([]string{}, base[:9]...), "x")      // 9 of 10 with A
	c := append(append([]string{}, base[:8]...), "x", "y") // 9 of 10 with B, 8 with A
	other := []string{"o1", "o2", "o3", "o4", "o5", "o6"}
	ds := findDuplicates(map[string][]string{"M.A": base, "M.B": b, "M.C": c, "M.O": other})
	if len(ds) != 1 {
		t.Fatalf("families %+v", ds)
	}
	g := ds[0]
	if strings.Join(g.Members, "+") != "M.A+M.B+M.C" || g.Same || g.MinSimilarity != 0.8 || g.MaxSimilarity != 0.9 {
		t.Errorf("family %+v", g)
	}
}
