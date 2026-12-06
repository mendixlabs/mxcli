// SPDX-License-Identifier: Apache-2.0

// Tests for @anchor annotation parsing — sets OriginConnectionIndex /
// DestinationConnectionIndex hints on microflow statements so that DESCRIBE →
// re-execute round-trips preserve the visual side on which each SequenceFlow
// attaches.
package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

func firstStatement(t *testing.T, src string) ast.MicroflowStatement {
	t.Helper()
	input := "create microflow MfTest.M () begin\n" + src + "\nend;"
	prog, errs := Build(input)
	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("parse: %v", e)
		}
		t.FailNow()
	}
	if len(prog.Statements) == 0 {
		t.Fatal("no statements parsed")
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	if len(mf.Body) == 0 {
		t.Fatal("no body statements")
	}
	return mf.Body[0]
}

func TestAnchorAnnotation_FromAndTo(t *testing.T) {
	stmt := firstStatement(t, "@anchor(from: right, to: left)\nlog info node 'App' 'hi';")

	log, ok := stmt.(*ast.LogStmt)
	if !ok {
		t.Fatalf("expected LogStmt, got %T", stmt)
	}
	if log.Annotations == nil || log.Annotations.Anchor == nil {
		t.Fatal("expected Anchor annotation to be set")
	}
	if log.Annotations.Anchor.From != ast.AnchorSideRight {
		t.Errorf("From: got %v, want Right", log.Annotations.Anchor.From)
	}
	if log.Annotations.Anchor.To != ast.AnchorSideLeft {
		t.Errorf("To: got %v, want Left", log.Annotations.Anchor.To)
	}
}

func TestAnchorAnnotation_OnlyFrom(t *testing.T) {
	stmt := firstStatement(t, "@anchor(from: bottom)\nlog info node 'App' 'hi';")
	log := stmt.(*ast.LogStmt)
	if log.Annotations.Anchor == nil {
		t.Fatal("expected Anchor")
	}
	if log.Annotations.Anchor.From != ast.AnchorSideBottom {
		t.Errorf("From: got %v, want Bottom", log.Annotations.Anchor.From)
	}
	if log.Annotations.Anchor.To != ast.AnchorSideUnset {
		t.Errorf("To: got %v, want Unset", log.Annotations.Anchor.To)
	}
}

func TestAnchorAnnotation_AllFourSides(t *testing.T) {
	cases := []struct {
		name string
		side string
		want ast.AnchorSide
	}{
		{"top", "top", ast.AnchorSideTop},
		{"right", "right", ast.AnchorSideRight},
		{"bottom", "bottom", ast.AnchorSideBottom},
		{"left", "left", ast.AnchorSideLeft},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stmt := firstStatement(t, "@anchor(from: "+tc.side+")\nlog info node 'App' 'hi';")
			log := stmt.(*ast.LogStmt)
			if log.Annotations.Anchor.From != tc.want {
				t.Errorf("From for %s: got %v, want %v", tc.side, log.Annotations.Anchor.From, tc.want)
			}
		})
	}
}

func TestAnchorAnnotation_SplitBranches(t *testing.T) {
	src := `@anchor(true: (from: right, to: left), false: (from: bottom, to: top))
if true then
  log info node 'App' 'yes';
else
  log info node 'App' 'no';
end if;`
	stmt := firstStatement(t, src)
	ifStmt, ok := stmt.(*ast.IfStmt)
	if !ok {
		t.Fatalf("expected IfStmt, got %T", stmt)
	}
	if ifStmt.Annotations == nil {
		t.Fatal("expected Annotations")
	}
	if ifStmt.Annotations.TrueBranchAnchor == nil {
		t.Fatal("expected TrueBranchAnchor")
	}
	if ifStmt.Annotations.TrueBranchAnchor.From != ast.AnchorSideRight ||
		ifStmt.Annotations.TrueBranchAnchor.To != ast.AnchorSideLeft {
		t.Errorf("true branch: got from=%v to=%v; want right/left",
			ifStmt.Annotations.TrueBranchAnchor.From, ifStmt.Annotations.TrueBranchAnchor.To)
	}
	if ifStmt.Annotations.FalseBranchAnchor == nil {
		t.Fatal("expected FalseBranchAnchor")
	}
	if ifStmt.Annotations.FalseBranchAnchor.From != ast.AnchorSideBottom ||
		ifStmt.Annotations.FalseBranchAnchor.To != ast.AnchorSideTop {
		t.Errorf("false branch: got from=%v to=%v; want bottom/top",
			ifStmt.Annotations.FalseBranchAnchor.From, ifStmt.Annotations.FalseBranchAnchor.To)
	}
}

func TestAnchorAnnotation_MissingLeavesUnset(t *testing.T) {
	// A statement without @anchor should have Annotations.Anchor == nil,
	// signalling "builder picks the default".
	stmt := firstStatement(t, "log info node 'App' 'hi';")
	log := stmt.(*ast.LogStmt)
	if log.Annotations != nil && log.Annotations.Anchor != nil {
		t.Errorf("expected Anchor nil on statement without @anchor, got %+v", log.Annotations.Anchor)
	}
}

// Parser/visitor regression coverage for the LOOP/WHILE form
// @anchor(iterator: (...), tail: (...)). Feeding real MDL text pins the
// grammar and visitor wiring so the AST fields IteratorAnchor /
// BodyTailAnchor are populated — the executor-side tests only exercise
// synthetic AST values and would not catch a grammar regression.

func TestAnchorAnnotation_LoopIteratorAndTail(t *testing.T) {
	src := `retrieve $items from MfTest.Entity;
@anchor(iterator: (from: bottom, to: top), tail: (from: right, to: bottom))
loop $item in $items begin
  log info node 'App' 'step';
end loop;`
	prog, errs := Build("create microflow MfTest.M () begin\n" + src + "\nend;")
	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("parse: %v", e)
		}
		t.FailNow()
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	// Body[0] is the retrieve, Body[1] is the loop — the annotation sits on the loop.
	if len(mf.Body) < 2 {
		t.Fatalf("expected at least 2 body statements, got %d", len(mf.Body))
	}
	loop, ok := mf.Body[1].(*ast.LoopStmt)
	if !ok {
		t.Fatalf("expected Body[1] to be LoopStmt, got %T", mf.Body[1])
	}
	if loop.Annotations == nil {
		t.Fatal("expected LoopStmt.Annotations, got nil")
	}
	if loop.Annotations.IteratorAnchor == nil {
		t.Fatal("expected IteratorAnchor to be populated")
	}
	if loop.Annotations.IteratorAnchor.From != ast.AnchorSideBottom ||
		loop.Annotations.IteratorAnchor.To != ast.AnchorSideTop {
		t.Errorf("iterator anchor: got from=%v to=%v; want Bottom/Top",
			loop.Annotations.IteratorAnchor.From, loop.Annotations.IteratorAnchor.To)
	}
	if loop.Annotations.BodyTailAnchor == nil {
		t.Fatal("expected BodyTailAnchor to be populated")
	}
	if loop.Annotations.BodyTailAnchor.From != ast.AnchorSideRight ||
		loop.Annotations.BodyTailAnchor.To != ast.AnchorSideBottom {
		t.Errorf("tail anchor: got from=%v to=%v; want Right/Bottom",
			loop.Annotations.BodyTailAnchor.From, loop.Annotations.BodyTailAnchor.To)
	}
}

func TestAnchorAnnotation_WhileIteratorAndTail(t *testing.T) {
	src := `@anchor(iterator: (from: top, to: left), tail: (from: bottom, to: right))
while true begin
  log info node 'App' 'tick';
end while;`
	prog, errs := Build("create microflow MfTest.M () begin\n" + src + "\nend;")
	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("parse: %v", e)
		}
		t.FailNow()
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	while, ok := mf.Body[0].(*ast.WhileStmt)
	if !ok {
		t.Fatalf("expected Body[0] to be WhileStmt, got %T", mf.Body[0])
	}
	if while.Annotations == nil {
		t.Fatal("expected WhileStmt.Annotations, got nil")
	}
	if while.Annotations.IteratorAnchor == nil {
		t.Fatal("expected IteratorAnchor to be populated")
	}
	if while.Annotations.IteratorAnchor.From != ast.AnchorSideTop ||
		while.Annotations.IteratorAnchor.To != ast.AnchorSideLeft {
		t.Errorf("iterator anchor: got from=%v to=%v; want Top/Left",
			while.Annotations.IteratorAnchor.From, while.Annotations.IteratorAnchor.To)
	}
	if while.Annotations.BodyTailAnchor == nil {
		t.Fatal("expected BodyTailAnchor to be populated")
	}
	if while.Annotations.BodyTailAnchor.From != ast.AnchorSideBottom ||
		while.Annotations.BodyTailAnchor.To != ast.AnchorSideRight {
		t.Errorf("tail anchor: got from=%v to=%v; want Bottom/Right",
			while.Annotations.BodyTailAnchor.From, while.Annotations.BodyTailAnchor.To)
	}
}

func TestAnchorAnnotation_LoopIteratorOnly(t *testing.T) {
	// Only iterator is provided — tail stays nil.
	src := `retrieve $items from MfTest.Entity;
@anchor(iterator: (from: top, to: left))
loop $item in $items begin
  log info node 'App' 'step';
end loop;`
	prog, errs := Build("create microflow MfTest.M () begin\n" + src + "\nend;")
	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("parse: %v", e)
		}
		t.FailNow()
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	loop := mf.Body[1].(*ast.LoopStmt)
	if loop.Annotations.IteratorAnchor == nil {
		t.Fatal("expected IteratorAnchor, got nil")
	}
	if loop.Annotations.BodyTailAnchor != nil {
		t.Errorf("expected BodyTailAnchor nil when `tail:` omitted, got %+v",
			loop.Annotations.BodyTailAnchor)
	}
}

// mendixlabs/mxcli#992. `@anchor(true: (to: top))` — ONE side in the nested
// pair, the form describe emits — parsed without error and set nothing: `(to:
// top)` matched annotationValue's expression alternative first, as `to : top`
// (`:` is Mendix's division operator), so the nested-anchor reader never saw
// it and the true edge kept the builder's default sides.
func TestAnchorAnnotation_SplitBranchWithOneSide(t *testing.T) {
	for _, tc := range []struct {
		src      string
		from, to ast.AnchorSide
	}{
		{"@anchor(true: (to: top))", ast.AnchorSideUnset, ast.AnchorSideTop},
		{"@anchor(true: (from: bottom))", ast.AnchorSideBottom, ast.AnchorSideUnset},
	} {
		stmt := firstStatement(t, tc.src+"\nif true then\n  log info node 'App' 'yes';\nend if;")
		ifStmt := stmt.(*ast.IfStmt)
		a := ifStmt.Annotations.TrueBranchAnchor
		if a == nil {
			t.Errorf("%s: TrueBranchAnchor not set", tc.src)
			continue
		}
		if a.From != tc.from || a.To != tc.to {
			t.Errorf("%s: got from=%v to=%v, want from=%v to=%v", tc.src, a.From, a.To, tc.from, tc.to)
		}
	}
}

// An @anchor parameter the reader cannot use is recorded, so validation can
// refuse it rather than leave the edge on its default sides in silence.
//
// `sideways: (…)` has the shape of a CASE outcome, so it is recorded as one;
// validation refuses an outcome key that is not on a CASE, or that names no
// WHEN value (TestCaseOutcomeAnchorValidation in mdl/executor).
func TestAnchorAnnotation_RecordsWhatItCannotUse(t *testing.T) {
	for _, src := range []string{
		"@anchor(true: (to: middle))",
		"@anchor(sideways: (to: top))",
		"@anchor(from: up)",
	} {
		stmt := firstStatement(t, src+"\nif true then\n  log info node 'App' 'yes';\nend if;")
		ann := stmt.(*ast.IfStmt).Annotations
		if ann == nil || len(ann.InvalidAnchors)+len(ann.CaseAnchors) == 0 {
			t.Errorf("%s: nothing recorded", src)
		}
	}
}

// A CASE names each outcome's edge by its WHEN value, including the (empty)
// value and a value that is a lexer keyword (mendixlabs/mxcli#1587). Before,
// the keyword key and `(empty)` fell through to the positional form and every
// value key was recorded as invalid.
func TestAnchorAnnotation_CaseOutcomes(t *testing.T) {
	stmt := firstStatement(t, `@anchor(A: (from: right), (empty): (to: top), Open: (from: bottom, to: left))
case $E
  when A then log info node 'App' 'a';
  when Open then log info node 'App' 'o';
  when (empty) then log info node 'App' 'e';
end case;`)
	cs, ok := stmt.(*ast.EnumSplitStmt)
	if !ok {
		t.Fatalf("expected EnumSplitStmt, got %T", stmt)
	}
	ann := cs.Annotations
	if ann == nil || len(ann.InvalidAnchors) != 0 {
		t.Fatalf("annotations %+v", ann)
	}
	want := []ast.CaseAnchor{
		{Value: "A", Anchors: &ast.FlowAnchors{From: ast.AnchorSideRight, To: ast.AnchorSideUnset}},
		{Value: "(empty)", Anchors: &ast.FlowAnchors{From: ast.AnchorSideUnset, To: ast.AnchorSideTop}},
		{Value: "Open", Anchors: &ast.FlowAnchors{From: ast.AnchorSideBottom, To: ast.AnchorSideLeft}},
	}
	if len(ann.CaseAnchors) != len(want) {
		t.Fatalf("case anchors %+v, want %d", ann.CaseAnchors, len(want))
	}
	for i, w := range want {
		got := ann.CaseAnchors[i]
		if got.Value != w.Value || *got.Anchors != *w.Anchors {
			t.Errorf("case anchor %d = %s %+v, want %s %+v", i, got.Value, *got.Anchors, w.Value, *w.Anchors)
		}
	}
}

// ako/mxcli#2851: a split's branch entry takes `merge:`, the side the branch's
// last flow enters the closing merge by. A loop's iterator and tail reach no
// such merge, so there it is refused rather than dropped.
func TestAnchorAnnotation_BranchMergeSide(t *testing.T) {
	ifStmt := firstStatement(t, "@anchor(true: (from: bottom, merge: left), false: (merge: top))\nif true then\n  log info node 'A' 'x';\nend if;").(*ast.IfStmt)
	a := ifStmt.Annotations
	if a.TrueBranchAnchor == nil || a.TrueBranchAnchor.Merge == nil || *a.TrueBranchAnchor.Merge != ast.AnchorSideLeft ||
		a.TrueBranchAnchor.From != ast.AnchorSideBottom {
		t.Errorf("true branch: got %+v, want from bottom, merge left", a.TrueBranchAnchor)
	}
	if a.FalseBranchAnchor == nil || a.FalseBranchAnchor.Merge == nil || *a.FalseBranchAnchor.Merge != ast.AnchorSideTop {
		t.Errorf("false branch: got %+v, want merge top", a.FalseBranchAnchor)
	}

	caseStmt := firstStatement(t, "@anchor(B: (merge: bottom))\ncase $E\n  when A then log info node 'A' 'a';\n  when B then log info node 'A' 'b';\nend case;").(*ast.EnumSplitStmt)
	if ca := caseStmt.Annotations.CaseAnchors; len(ca) != 1 || ca[0].Anchors.Merge == nil || *ca[0].Anchors.Merge != ast.AnchorSideBottom {
		t.Errorf("case outcome: got %+v, want B merge bottom", ca)
	}

	loop := firstStatement(t, "@anchor(tail: (merge: left))\nloop $U in $L\nbegin\n  log info node 'A' 'x';\nend loop;").(*ast.LoopStmt)
	if loop.Annotations.BodyTailAnchor != nil || len(loop.Annotations.InvalidAnchors) != 1 {
		t.Errorf("loop tail: want `merge:` refused, got tail %+v, invalid %q",
			loop.Annotations.BodyTailAnchor, loop.Annotations.InvalidAnchors)
	}
}

// ako/mxcli#2826: `free:` on a note states free or attached outright; any
// other value, or `free: true` beside `existing:`, is refused, not ignored.
func TestNoteAnnotation_FreeKey(t *testing.T) {
	log := firstStatement(t, "@annotation(text: 'n', free: true)\nlog info node 'A' 'x';").(*ast.LogStmt)
	if len(log.Annotations.FreeNotes) != 1 || len(log.Annotations.Notes) != 0 {
		t.Errorf("free: true: got %d free / %d attached, want 1 / 0", len(log.Annotations.FreeNotes), len(log.Annotations.Notes))
	}
	log = firstStatement(t, "@annotation(text: 'n', free: false)\n@position(1, 2)\nlog info node 'A' 'x';").(*ast.LogStmt)
	if len(log.Annotations.Notes) != 1 || len(log.Annotations.FreeNotes) != 0 {
		t.Errorf("free: false: got %d attached / %d free, want 1 / 0", len(log.Annotations.Notes), len(log.Annotations.FreeNotes))
	}
	for _, src := range []string{
		"@annotation(text: 'n', free: maybe)\nlog info node 'A' 'x';",
		"@annotation(existing: 'n', free: true)\nlog info node 'A' 'x';",
	} {
		log = firstStatement(t, src).(*ast.LogStmt)
		if len(log.Annotations.InvalidNotes) == 0 {
			t.Errorf("%q: want the note refused, got none invalid", src)
		}
	}
}
