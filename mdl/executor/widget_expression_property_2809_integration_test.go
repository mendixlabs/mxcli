// SPDX-License-Identifier: Apache-2.0

//go:build integration

package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2809 (mendixlabs/mxcli#2050): a pluggable widget's Expression
// property in `create or modify page` must reach the stored document, in the
// shape Studio Pro uses (the text in Expression, PrimitiveValue empty), describe
// back, re-execute unchanged and pass mx check. The vanilla project's Progress
// Bar stands in for the report's Marketplace entity picker: both are generic
// pluggable widgets whose expression properties take the generated mapping.
// The bracketed spelling, which used to be dropped, is refused.
const expr2809Page = `create or modify page RoundtripTest.Expr2809 (Title: 'E', Layout: Atlas_Core.Atlas_Default, Params: ($Rec: RoundtripTest.Expr2809Rec)) {
  layoutgrid g { row r { column c (DesktopWidth: autofill) {
    dataview dv (DataSource: $Rec) {
      progressbar pb (type: expression, expressionCurrentValue: '$currentObject/Amount', expressionMinValue: '0', expressionMaxValue: '$currentObject/Amount * 2')
    }
  } } }
};`

func TestPluggableExpressionProperty_StoredDescribedChecked_2809(t *testing.T) {
	env := setupTestEnv(t)
	defer env.teardown()

	if err := env.executeMDL(`create persistent entity RoundtripTest.Expr2809Rec (Amount: Decimal);`); err != nil {
		t.Fatalf("entity: %v", err)
	}
	if err := env.executeMDL(expr2809Page); err != nil {
		t.Fatalf("create page: %v", err)
	}

	// The encoded document: each value's Expression, PrimitiveValue empty.
	got := storedExpressionValues(t, env, "Expr2809")
	for _, want := range []string{"$currentObject/Amount", "0", "$currentObject/Amount * 2"} {
		pv, ok := got[want]
		if !ok {
			t.Errorf("expression %q not stored (stored: %v)", want, got)
			continue
		}
		if pv != "" {
			t.Errorf("expression %q stored with PrimitiveValue %q; Studio Pro leaves it empty", want, pv)
		}
	}

	// describe prints it back, and its output re-executes unchanged.
	out, err := env.describeMDL(`describe page RoundtripTest.Expr2809;`)
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if !strings.Contains(out, "expressionCurrentValue: '$currentObject/Amount'") ||
		!strings.Contains(out, "expressionMaxValue: '$currentObject/Amount * 2'") {
		t.Fatalf("describe omits the expressions:\n%s", out)
	}
	if err := env.executeMDL(out); err != nil {
		t.Fatalf("re-exec describe output: %v", err)
	}
	if !strings.Contains(env.output.String(), "Unchanged page") {
		t.Errorf("describe output did not re-execute unchanged: %s", env.output.String())
	}

	// The bracketed spelling is refused, not written as the template default.
	bracketed := strings.Replace(expr2809Page, "expressionMaxValue: '$currentObject/Amount * 2'",
		"expressionMaxValue: [$currentObject/Amount]", 1)
	if err := env.executeMDL(bracketed); err == nil || !strings.Contains(err.Error(), "bracketed") {
		t.Errorf("bracketed expression: err = %v, want a refusal", err)
	}
	if _, kept := storedExpressionValues(t, env, "Expr2809")["$currentObject/Amount * 2"]; !kept {
		t.Error("the refused statement changed the stored page: expressionMaxValue is gone")
	}

	if !mxCheckAvailable() {
		t.Skip("mx not available: BSON and describe verified, mx check skipped")
	}
	env.teardown()
	runMxUpdateWidgets(t, env.projectPath)
	output, err := runMxCheck(t, env.projectPath)
	if err != nil || strings.Contains(output, "[error]") {
		t.Fatalf("mx check: %v\n%s", err, output)
	}
}

// storedExpressionValues maps every non-empty Expression of the page's
// CustomWidgets$WidgetValue elements to its PrimitiveValue.
func storedExpressionValues(t *testing.T, env *testEnv, page string) map[string]string {
	t.Helper()
	pages, err := env.executor.Backend().ListPages()
	if err != nil {
		t.Fatalf("list pages: %v", err)
	}
	for _, p := range pages {
		if p.Name != page {
			continue
		}
		raw, err := env.executor.Backend().GetRawUnit(p.ID)
		if err != nil {
			t.Fatalf("raw unit: %v", err)
		}
		data, err := bson.Marshal(raw)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		out := map[string]string{}
		walkBSON(data, func(d bson.D) {
			m := map[string]any{}
			for _, e := range d {
				m[e.Key] = e.Value
			}
			if m["$Type"] != "CustomWidgets$WidgetValue" {
				return
			}
			if e, _ := m["Expression"].(string); e != "" {
				pv, _ := m["PrimitiveValue"].(string)
				out[e] = pv
			}
		})
		return out
	}
	t.Fatalf("page %s not found", page)
	return nil
}
