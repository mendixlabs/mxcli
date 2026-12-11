// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3009: Studio Pro draws an enumeration split's outgoing flow with
// several values selected as ONE flow, its CaseValues list holding a case per
// value; mxcli draws a flow per value, into a merge in front of the branch.
// Describe printed only the first value of such a flow, and a `create or
// modify` that restated the values drew a second flow for every value after
// the first — two outgoing flows for one value, which `mx check` does not
// report.
const multiValueCaseSetup = `create module Bug3009;
create enumeration Bug3009.Kind (A 'A', B 'B', C 'C');
`

const multiValueCaseFlow = `create or modify microflow Bug3009.Pick ($k: enum Bug3009.Kind)
begin
  case $k
    when A, B then
      log info 'ab';
    when C, (empty) then
      log info 'c';
  end case;
end;
`

// pickUnit is Bug3009.Pick's unit ID and stored bytes.
func pickUnit(t *testing.T, exec *Executor) (model.ID, []byte) {
	t.Helper()
	ctx := exec.newExecContext(context.Background())
	all, err := ctx.Backend.ListMicroflows()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if m.Name == "Pick" {
			raw, err := ctx.Backend.GetRawUnitBytes(m.ID)
			if err != nil {
				t.Fatal(err)
			}
			return m.ID, append([]byte(nil), raw...)
		}
	}
	t.Fatal("Bug3009.Pick not found")
	return "", nil
}

func caseValuesOf(f bson.D) []string {
	var out []string
	for _, el := range afList(afGet(f, "CaseValues")) {
		if d, ok := el.(bson.D); ok && afGet(d, "$Type") == "Microflows$EnumerationCase" {
			v, _ := afGet(d, "Value").(string)
			if v == "" {
				v = "(empty)"
			}
			out = append(out, v)
		}
	}
	return out
}

// redrawAsStudioPro turns each `when X, Y` branch mxcli drew (a flow per
// value into a merge, the merge into the branch's activity) into Studio Pro's
// shape: one flow from the split into the activity carrying every value.
func redrawAsStudioPro(t *testing.T, exec *Executor) {
	t.Helper()
	id, raw := pickUnit(t, exec)
	v := parseFlowView(t, raw)
	var split string
	for oid, o := range v.objs {
		if afGet(o, "$Type") == "Microflows$ExclusiveSplit" {
			split = oid
		}
	}
	// In storage order, so the kept flow is the first value's and the cases
	// stay in their declared order (a map's order made it B, A at random).
	byMerge := map[string][]bson.D{}
	for _, el := range afList(afGet(v.doc, "Flows")) {
		f := el.(bson.D)
		if afIDOf(afGet(f, "OriginPointer")) == split {
			to := afIDOf(afGet(f, "DestinationPointer"))
			if afGet(v.objs[to], "$Type") == "Microflows$ExclusiveMerge" {
				byMerge[to] = append(byMerge[to], f)
			}
		}
	}
	gone := map[string]bool{}
	for merge, in := range byMerge {
		if len(in) < 2 {
			continue
		}
		var out bson.D
		for _, f := range v.flows {
			if afIDOf(afGet(f, "OriginPointer")) == merge {
				out = f
			}
		}
		keep := in[0]
		cases := afGet(keep, "CaseValues").(bson.A)
		for _, f := range in[1:] {
			cases = append(cases, afList(afGet(f, "CaseValues"))...)
			gone[afIDOf(afGet(f, "$ID"))] = true
		}
		for i := range keep {
			switch keep[i].Key {
			case "CaseValues":
				keep[i].Value = cases
			case "DestinationPointer":
				keep[i].Value = afGet(out, "DestinationPointer")
			}
		}
		gone[afIDOf(afGet(out, "$ID"))] = true
		gone[merge] = true
	}
	if len(gone) == 0 {
		t.Fatal("no `when X, Y` merge to redraw")
	}
	prune := func(list any) bson.A {
		a := list.(bson.A)
		kept := bson.A{a[0]}
		for _, el := range afList(a) {
			if !gone[afIDOf(afGet(el.(bson.D), "$ID"))] {
				kept = append(kept, el)
			}
		}
		return kept
	}
	for i := range v.doc {
		switch v.doc[i].Key {
		case "Flows":
			v.doc[i].Value = prune(v.doc[i].Value)
		case "ObjectCollection":
			oc := v.doc[i].Value.(bson.D)
			for j := range oc {
				if oc[j].Key == "Objects" {
					oc[j].Value = prune(oc[j].Value)
				}
			}
		}
	}
	if err := exec.newExecContext(context.Background()).Backend.UpdateRawUnit(string(id), afMarshal(t, v.doc)); err != nil {
		t.Fatal(err)
	}
}

// splitFlowValues is the values of each flow leaving Pick's split.
func splitFlowValues(t *testing.T, exec *Executor) [][]string {
	t.Helper()
	_, raw := pickUnit(t, exec)
	v := parseFlowView(t, raw)
	var out [][]string
	for _, f := range v.flows {
		if afGet(v.objs[afIDOf(afGet(f, "OriginPointer"))], "$Type") != "Microflows$ExclusiveSplit" {
			continue
		}
		values := caseValuesOf(f)
		sort.Strings(values)
		out = append(out, values)
	}
	return out
}

func TestEnumSplitMultiValueFlow_DescribeAndRestate_3009(t *testing.T) {
	exec, out := openPedAppFixture(t)
	if err := afRun(t, exec, multiValueCaseSetup+multiValueCaseFlow); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}
	redrawAsStudioPro(t, exec)
	if got := splitFlowValues(t, exec); len(got) != 2 {
		t.Fatalf("the redrawn split has %d flows, want 2: %v", len(got), got)
	}

	out.Reset()
	if err := afRun(t, exec, "describe microflow Bug3009.Pick;"); err != nil {
		t.Fatal(err)
	}
	described := out.String()
	for _, want := range []string{"when A, B then", "when C, (empty) then"} {
		if !strings.Contains(described, want) {
			t.Errorf("describe does not print %q:\n%s", want, described)
		}
	}

	// Restating the values, as the issue's agent did, adds no flow.
	out.Reset()
	if err := afRun(t, exec, multiValueCaseFlow); err != nil {
		t.Fatalf("restate: %v\n%s", err, out.String())
	}
	got := splitFlowValues(t, exec)
	seen := map[string]int{}
	for _, values := range got {
		for _, v := range values {
			seen[v]++
		}
	}
	for _, v := range []string{"A", "B", "C", "(empty)"} {
		if seen[v] != 1 {
			t.Errorf("%s leaves the split on %d flows, want 1: %v", v, seen[v], got)
		}
	}

	// Moving a value across branches still leaves each on one flow.
	out.Reset()
	moved := strings.Replace(strings.Replace(multiValueCaseFlow, "when A, B then", "when A then", 1), "when C, (empty) then", "when B, C, (empty) then", 1)
	if err := afRun(t, exec, moved); err != nil {
		t.Fatalf("move B: %v\n%s", err, out.String())
	}
	got = splitFlowValues(t, exec)
	seen = map[string]int{}
	for _, values := range got {
		for _, v := range values {
			seen[v]++
		}
	}
	for _, v := range []string{"A", "B", "C", "(empty)"} {
		if seen[v] != 1 {
			t.Errorf("after moving B, %s leaves the split on %d flows, want 1: %v", v, seen[v], got)
		}
	}
	out.Reset()
	if err := afRun(t, exec, "describe microflow Bug3009.Pick;"); err != nil {
		t.Fatal(err)
	}
	if d := out.String(); !strings.Contains(d, "when A then") || !strings.Contains(d, "when C, (empty), B then") && !strings.Contains(d, "when B, C, (empty) then") {
		t.Errorf("after moving B, describe prints:\n%s", d)
	}
}
