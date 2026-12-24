// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3310 (upstream mendixlabs/mxcli#2251). Studio Pro can draw a
// microflow's lines orthogonally, storing each flow's line as a
// Microflows$OrthogonalPath. describe printed no line style, so rebuilding a
// flow from its description with drop + create wrote every line as a
// BezierCurve, silently. @curve(orthogonal) is the line style, with the stored
// segment offsets as @curve(orthogonal: (525, 281)).

const orthogonalFlowMDL = `create microflow MyFirstModule.ProcessOrder ($Amount: Integer)
returns Boolean
begin
  log info node 'App' 'start';
  if $Amount > 10 then
    log info node 'App' 'big';
    return true;
  else
    log info node 'App' 'small';
  end if;
  return false;
end;
/
`

// makeLinesOrthogonal rewrites every sequence flow line of a stored microflow
// the way Studio Pro stores an orthogonal one. One line gets a bent segment at
// 300, so the segment offsets are tested as well as the style.
func makeLinesOrthogonal(t *testing.T, exec *Executor, name string) int {
	t.Helper()
	_, g := rawFlow(t, exec, "microflow", name)
	raw, err := exec.backend.GetRawUnitBytes(g.id)
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var startID any
	walkStoredDocs(doc, func(d bson.D) {
		if afGet(d, "$Type") == "Microflows$StartEvent" {
			startID = afGet(d, "$ID")
		}
	})
	n, bent := 0, false
	walkStoredDocs(doc, func(d bson.D) {
		if afGet(d, "$Type") != "Microflows$SequenceFlow" {
			return
		}
		// The flow out of the start event has no statement to carry a bent
		// segment, so the segment goes on a flow a statement addresses.
		fromStart := reflect.DeepEqual(afGet(d, "OriginPointer"), startID)
		for i := range d {
			if d[i].Key != "Line" {
				continue
			}
			line, _ := d[i].Value.(bson.D)
			seg := bson.A{int32(1)}
			if !bent && !fromStart {
				seg = append(seg, int64(300))
				bent = true
			}
			d[i].Value = bson.D{
				{Key: "$ID", Value: afGet(line, "$ID")},
				{Key: "$Type", Value: "Microflows$OrthogonalPath"},
				{Key: "SegmentPositions", Value: seg},
			}
			n++
		}
	})
	b, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := exec.newExecContext(context.Background()).Backend.UpdateRawUnit(string(g.id), b); err != nil {
		t.Fatal(err)
	}
	return n
}

// storedLineTypes counts the stored flow lines by $Type, and collects the
// segment offsets of the orthogonal ones.
func storedLineTypes(t *testing.T, exec *Executor, name string) (map[string]int, [][]int64) {
	t.Helper()
	_, g := rawFlow(t, exec, "microflow", name)
	raw, err := exec.backend.GetRawUnitBytes(g.id)
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	types := map[string]int{}
	var segments [][]int64
	walkStoredDocs(doc, func(d bson.D) {
		if afGet(d, "$Type") != "Microflows$SequenceFlow" {
			return
		}
		line, _ := afGet(d, "Line").(bson.D)
		typ, _ := afGet(line, "$Type").(string)
		types[typ]++
		if arr, ok := afGet(line, "SegmentPositions").(bson.A); ok && len(arr) > 1 {
			var s []int64
			for _, v := range arr[1:] {
				s = append(s, v.(int64))
			}
			segments = append(segments, s)
		}
	})
	return types, segments
}

// The symptom as reported: describe, then drop + create from that description
// in one script. Every orthogonal line has to come back orthogonal, with its
// bent segment where it was.
func TestOrthogonalLinesSurviveDropAndCreate_3310(t *testing.T) {
	exec, out := describeExecutor(t)
	run(t, exec, orthogonalFlowMDL)

	// Control: a flow mxcli draws stays on bezier curves, so the counts below
	// can tell the two apart.
	if types, _ := storedLineTypes(t, exec, "MyFirstModule.ProcessOrder"); types["Microflows$OrthogonalPath"] != 0 {
		t.Fatalf("a flow mxcli created has orthogonal lines: %v", types)
	}

	n := makeLinesOrthogonal(t, exec, "MyFirstModule.ProcessOrder")
	if n == 0 {
		t.Fatal("the fixture flow has no sequence flow lines to make orthogonal")
	}

	mdl := describeText(t, exec, out, "describe microflow MyFirstModule.ProcessOrder;")
	if !strings.Contains(mdl, "@curve(orthogonal") {
		t.Fatalf("describe prints no line style for an orthogonal flow:\n%s", mdl)
	}
	if !strings.Contains(mdl, "orthogonal: (300)") {
		t.Errorf("describe drops the bent segment at 300:\n%s", mdl)
	}

	body := strings.Replace(withoutGrant(mdl), "mdl 1;\n", "", 1)
	rebuild := "mdl 1;\ndrop microflow MyFirstModule.ProcessOrder;\n" +
		strings.Replace(body, "create or modify microflow", "create microflow", 1)
	run(t, exec, rebuild)

	types, segments := storedLineTypes(t, exec, "MyFirstModule.ProcessOrder")
	if types["Microflows$BezierCurve"] != 0 || types["Microflows$OrthogonalPath"] != n {
		t.Errorf("after drop + create the lines are %v, want all %d Microflows$OrthogonalPath\n--- rebuild ---\n%s",
			types, n, rebuild)
	}
	if !reflect.DeepEqual(segments, [][]int64{{300}}) {
		t.Errorf("segment offsets after the rebuild = %v, want [[300]]", segments)
	}
}

func TestCurveAnnotationParsesOrthogonal_3310(t *testing.T) {
	for _, tc := range []struct {
		annotation string
		check      func(*ast.ActivityAnnotations) bool
	}{
		{"@curve(orthogonal)", func(a *ast.ActivityAnnotations) bool {
			return a.Curve != nil && a.Curve.Orthogonal && a.Curve.Segments == nil
		}},
		{"@curve(orthogonal: (525, 281))", func(a *ast.ActivityAnnotations) bool {
			return a.Curve != nil && a.Curve.Orthogonal && reflect.DeepEqual(a.Curve.Segments, []int{525, 281})
		}},
		{"@curve(orthogonal: (-40))", func(a *ast.ActivityAnnotations) bool {
			return a.Curve != nil && a.Curve.Orthogonal && reflect.DeepEqual(a.Curve.Segments, []int{-40})
		}},
		{"@curve(true: (orthogonal), false: (orthogonal: (300)))", func(a *ast.ActivityAnnotations) bool {
			return a.Curve == nil && a.TrueCurve != nil && a.TrueCurve.Orthogonal &&
				a.FalseCurve != nil && a.FalseCurve.Orthogonal && reflect.DeepEqual(a.FalseCurve.Segments, []int{300})
		}},
	} {
		t.Run(tc.annotation, func(t *testing.T) {
			ann := parseFirstStatementAnnotations(t, tc.annotation)
			if len(ann.InvalidCurves) != 0 {
				t.Fatalf("refused as invalid: %v", ann.InvalidCurves)
			}
			if !tc.check(ann) {
				t.Errorf("parsed %+v / true %+v / false %+v", ann.Curve, ann.TrueCurve, ann.FalseCurve)
			}
		})
	}
}

// A line is either orthogonal or a bezier curve; both at once, or an offset
// that is not a whole number, is refused rather than half applied.
func TestCurveAnnotationRefusesMixedOrthogonal_3310(t *testing.T) {
	for _, annotation := range []string{
		"@curve(orthogonal, from: (40, -90))",
		"@curve(orthogonal: (1.5))",
		"@curve(orthogonal: (a))",
	} {
		t.Run(annotation, func(t *testing.T) {
			if ann := parseFirstStatementAnnotations(t, annotation); len(ann.InvalidCurves) == 0 {
				t.Errorf("accepted: %+v", ann.Curve)
			}
		})
	}
}

func parseFirstStatementAnnotations(t *testing.T, annotation string) *ast.ActivityAnnotations {
	t.Helper()
	script := "create microflow M.F ()\nbegin\n  " + annotation +
		"\n  declare $A String = 'x';\n  return $A;\nend;\n"
	prog, errs := visitor.Build(script)
	if len(errs) != 0 {
		t.Fatalf("does not parse: %v\n%s", errs, script)
	}
	ann := ast.StatementAnnotations(prog.Statements[0].(*ast.CreateMicroflowStmt).Body[0])
	if ann == nil {
		t.Fatalf("no annotations on the statement")
	}
	return ann
}

func TestApplyFlowCurvesStampsOrthogonal_3310(t *testing.T) {
	a, b := model.ID("a"), model.ID("b")
	fb := &flowBuilder{
		flows: []*microflows.SequenceFlow{{OriginID: a, DestinationID: b}, {OriginID: b}},
		curveByOrigin: map[model.ID]*ast.FlowCurve{
			a: {Orthogonal: true, Segments: []int{525, 281}},
		},
	}
	fb.applyFlowCurves()
	if f := fb.flows[0]; !f.Orthogonal || !reflect.DeepEqual(f.SegmentPositions, []int{525, 281}) {
		t.Errorf("a→b = orthogonal %v segments %v, want orthogonal [525 281]", f.Orthogonal, f.SegmentPositions)
	}
	if fb.flows[1].Orthogonal {
		t.Errorf("b→ was made orthogonal but carries no @curve")
	}
}

func TestEmitCurveAnnotationOrthogonal_3310(t *testing.T) {
	act := &microflows.ActionActivity{}
	act.ID = model.ID("a")
	for _, tc := range []struct {
		flow *microflows.SequenceFlow
		want string
	}{
		{&microflows.SequenceFlow{Orthogonal: true}, "@curve(orthogonal)"},
		{&microflows.SequenceFlow{Orthogonal: true, SegmentPositions: []int{525, 281}}, "@curve(orthogonal: (525, 281))"},
	} {
		tc.flow.OriginID = act.ID
		var lines []string
		emitCurveAnnotation(act, map[model.ID][]*microflows.SequenceFlow{act.ID: {tc.flow}}, nil, &lines, "")
		if len(lines) != 1 || lines[0] != tc.want {
			t.Errorf("emitted %q, want %q", lines, tc.want)
		}
	}
}

// A decision whose two outcomes have different line styles says so per outcome.
func TestEmitCurveAnnotationOrthogonalPerOutcome_3310(t *testing.T) {
	split := &microflows.ExclusiveSplit{}
	split.ID = model.ID("s")
	tf := &microflows.SequenceFlow{OriginID: split.ID, CaseValue: &microflows.ExpressionCase{Expression: "true"}, Orthogonal: true}
	ff := &microflows.SequenceFlow{OriginID: split.ID, CaseValue: &microflows.ExpressionCase{Expression: "false"}, OriginControlVector: "40;-90"}
	var lines []string
	emitCurveAnnotation(split, map[model.ID][]*microflows.SequenceFlow{split.ID: {tf, ff}}, nil, &lines, "")
	want := "@curve(true: (orthogonal), false: (from: (40, -90)))"
	if len(lines) != 1 || lines[0] != want {
		t.Errorf("emitted %q, want %q", lines, want)
	}
}

// buildFlows runs MDL text through the real builder.
func buildFlows(t *testing.T, src string) []*microflows.SequenceFlow {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) != 0 {
		t.Fatalf("parse: %v", errs)
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	fb := &flowBuilder{
		posX: 100, posY: 100, spacing: HorizontalSpacing,
		varTypes: map[string]string{}, declaredVars: map[string]string{},
		measurer: &layoutMeasurer{},
	}
	fb.buildFlowGraph(mf.Body, mf.ReturnType)
	return fb.flows
}

// The flows out of the start event and out of a merge have no statement to
// carry an @curve, so they follow the orthogonal lines around them; otherwise
// a rebuilt orthogonal flow kept a curve at its start and after every merge.
func TestUnaddressedFlowsFollowOrthogonalLines_3310(t *testing.T) {
	// ANN marks where each statement's annotation goes.
	const body = "create microflow M.F ($Amount: Integer)\nreturns Boolean\nbegin\n" +
		"  ANN\n  log info node 'App' 'start';\n" +
		"  ANN\n  if $Amount > 10 then\n    ANN\n    log info node 'App' 'big';\n  end if;\n" +
		"  ANN\n  log info node 'App' 'after';\n  return false;\nend;\n"
	src := func(ann string) string { return strings.ReplaceAll(body, "ANN", ann) }

	flows := buildFlows(t, src("@curve(orthogonal)"))
	for _, f := range flows {
		if !f.Orthogonal {
			t.Errorf("flow %s → %s is a curve; every line around it is orthogonal", f.OriginID, f.DestinationID)
		}
	}

	// Control: with no @curve every line stays a curve, so the pass changes
	// nothing for a flow drawn as before.
	for _, f := range buildFlows(t, src("")) {
		if f.Orthogonal {
			t.Errorf("flow %s → %s was made orthogonal with no @curve(orthogonal) anywhere", f.OriginID, f.DestinationID)
		}
	}
}
