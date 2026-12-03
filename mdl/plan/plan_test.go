package plan

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// run parses each MDL body (applied in the order given) and returns the sorted
// level of every finding, plus the whole Result.
func run(t *testing.T, scripts ...string) ([]string, Result) {
	t.Helper()
	return runWith(t, Options{}, scripts...)
}

// runWith is run for a planner given options.
func runWith(t *testing.T, opts Options, scripts ...string) ([]string, Result) {
	t.Helper()
	names := make([]string, len(scripts))
	progs := make([]*ast.Program, len(scripts))
	for i, s := range scripts {
		names[i] = fmt.Sprintf("s%d", i+1)
		prog, errs := visitor.Build("mdl 1;\n" + s)
		if len(errs) > 0 {
			t.Fatalf("script %d does not parse: %v\n%s", i+1, errs[0], s)
		}
		progs[i] = prog
	}
	res := AnalyzeWith(names, progs, opts)
	var lv []string
	for _, f := range res.Findings {
		lv = append(lv, f.Level)
	}
	sort.Strings(lv)
	return lv, res
}

func TestPlan(t *testing.T) {
	const (
		setA     = `alter page M.P { set (Class: 'x') on w1; };`
		setB     = `alter page M.P { set (Style: 'y') on w1; };`
		setC     = `alter page M.P { set (Class: 'z') on w1; };`
		setD     = `alter page M.P { set (Class: 'z') on w2; };`
		dropW1   = `alter page M.P { drop widget w1; };`
		entA     = `create persistent entity M.A ("X": String(10));`
		entA2    = `create persistent entity M.A ("Z": String(10));`
		entB     = `create persistent entity M.B ("Y": String(10));`
		dropA    = `drop entity M.A;`
		enumE    = `create enumeration M.E (Low 'Low');`
		entUsesE = `create persistent entity M.U ("N": Enumeration(M.E));`
		grant1   = `grant execute on microflow M.F to M.R1;`
		grant2   = `grant execute on microflow M.F to M.R2;`
		revoke1  = `revoke execute on microflow M.F from M.R1;`
		mf1      = "create or modify microflow M.F ()\nreturns boolean as $r\nbegin\n  declare $r boolean = true;\n  return $r;\nend;"
		mf2      = "create or modify microflow M.F ()\nreturns boolean as $r\nbegin\n  declare $r boolean = false;\n  return $r;\nend;"
		home1    = `alter navigation Responsive { set home page M.P1; };`
		home2    = `alter navigation Responsive { set home page M.P2; };`
		wfSet    = `alter workflow M.WF { set (Display: 'x'); };`
		wfIns    = `alter workflow M.WF { insert after p2 { call microflow M.F(SCC = $WorkflowContext) as p3 caption 'x'; } };`
		wfDrop   = `alter workflow M.WF { drop p2; };`
		renAB    = `rename entity M.A to Z;`
		useA     = "create persistent entity M.C (\"R\": String(10));\ncreate association M.C_A from M.C to M.A;"
	)
	cases := []struct {
		name    string
		scripts []string
		want    []string // sorted levels; nil = no findings
	}{
		{"set different properties of one widget", []string{setA, setB}, nil},
		{"set the same property of one widget", []string{setA, setC}, []string{"CONFLICT"}},
		{"set the same property of different widgets", []string{setA, setD}, nil},
		{"drop a widget the other sets", []string{setA, dropW1}, []string{"CONFLICT"}},
		{"different entities in one module", []string{entA, entB}, nil},
		{"same entity created twice", []string{entA, entA2}, []string{"CONFLICT"}},
		{"create then drop the same entity", []string{entA, dropA}, []string{"CONFLICT", "DEPENDS"}},
		{"enumeration then entity that uses it", []string{enumE, entUsesE}, []string{"DEPENDS"}},
		{"entity that uses an enumeration, enumeration last", []string{entUsesE, enumE}, []string{"CONFLICT"}},
		{"grants of different roles", []string{grant1, grant2}, nil},
		{"grant then revoke of one role", []string{grant1, revoke1}, []string{"CONFLICT"}},
		{"one microflow rewritten by two", []string{mf1, mf2}, []string{"CONFLICT"}},
		{"grant before the microflow is rewritten", []string{grant1, mf1}, []string{"ORDER"}},
		{"grant after the microflow is rewritten", []string{mf1, grant1}, nil},
		{"two home pages", []string{home1, home2}, []string{"CONFLICT"}},
		{"workflow set and insert", []string{wfSet, wfIns}, nil},
		{"workflow drop and insert on the same activity", []string{wfIns, wfDrop}, []string{"CONFLICT"}},
		{"rename an entity, then a script uses the old name", []string{renAB, useA}, []string{"CONFLICT"}},
		{"a script uses the entity before it is renamed", []string{useA, renAB}, nil},
		{"drop an entity, then a script uses it", []string{dropA, useA}, []string{"CONFLICT"}},
		{"a script uses the entity before it is dropped", []string{useA, dropA}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, res := run(t, c.scripts...)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				var lines []string
				for _, f := range res.Findings {
					lines = append(lines, fmt.Sprintf("%s %s <> %s :: %s", f.Level, f.A, f.B, f.Why))
				}
				t.Fatalf("findings = %v, want %v\n%s", got, c.want, strings.Join(lines, "\n"))
			}
		})
	}
}

func TestUniqueNames(t *testing.T) {
	got := uniqueNames([]string{`C:\a\x.mdl`, `C:\b\x.mdl`, `C:\a\y.mdl`})
	want := []string{"x.mdl", "x.mdl#2", "y.mdl"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("uniqueNames = %v, want %v", got, want)
	}
}

func TestCulprits(t *testing.T) {
	_, res := run(t,
		`alter page M.P { set (Class: 'x') on w1; };`,
		`alter page M.P { set (Class: 'z') on w1; };`,
		`alter page M.Q { set (Class: 'a') on w9; };`)
	got := res.Culprits()
	if _, ok := got["s2"]; !ok || len(got) != 1 {
		t.Fatalf("culprits = %v, want only s2 (the later of the two that set Class)", got)
	}
	// A script that needs a document created by a later one is the one to skip.
	_, res = run(t, `create persistent entity M.U ("N": Enumeration(M.E));`, `create enumeration M.E (Low 'Low');`)
	got = res.Culprits()
	if _, ok := got["s1"]; !ok || len(got) != 1 {
		t.Fatalf("culprits = %v, want only s1 (the user, applied before its dependency)", got)
	}
}

// flowFindings renders the findings of a run, for failure messages.
func flowFindings(res Result) string {
	var lines []string
	for _, f := range res.Findings {
		lines = append(lines, fmt.Sprintf("%s %s <> %s :: %s", f.Level, f.A, f.B, f.Why))
	}
	return strings.Join(lines, "\n")
}

// TestPlanAlterFlow covers ALTER MICROFLOW / ALTER NANOFLOW. Every operation of
// an alter is one "flowop" touch whose element is the target text as written
// (insert after/before included), so two alters of one flow collide when they
// write the same target and compose otherwise. "replace body of" is a
// "flowbody" touch with no element: it collides with every other alter of that
// flow. wantWhy, when set, must appear in the Why of some finding.
func TestPlanAlterFlow(t *testing.T) {
	const (
		insA     = `alter microflow M.F { insert after $A { log info node 'n' 'a'; } };`
		insA2    = `alter microflow M.F { insert after $A { log info node 'n' 'b'; } };`
		insBefA  = `alter microflow M.F { insert before $A { log info node 'n' 'b'; } };`
		insB     = `alter microflow M.F { insert after $B { log info node 'n' 'b'; } };`
		insOther = `alter microflow M.G { insert after $A { log info node 'n' 'b'; } };`
		repA     = `alter microflow M.F { replace $A with { log info node 'n' 'r1'; } };`
		repA2    = `alter microflow M.F { replace $A with { log info node 'n' 'r2'; } };`
		repB     = `alter microflow M.F { replace $B with { log info node 'n' 'r2'; } };`
		dropA    = `alter microflow M.F { drop $A; };`
		rbL1     = `alter microflow M.F { replace body of $L with { log info node 'n' 'a'; } };`
		rbL1b    = `alter microflow M.F { replace body of $L with { log info node 'n' 'c'; } };`
		rbL2     = `alter microflow M.F { replace body of $L2 with { log info node 'n' 'a'; } };`
		nfInsA   = `alter nanoflow M.F { insert after $A { log info node 'n' 'a'; } };`
		nfInsA2  = `alter nanoflow M.F { insert after $A { log info node 'n' 'b'; } };`
		nfInsB   = `alter nanoflow M.F { insert after $B { log info node 'n' 'b'; } };`
		nfRbL1   = `alter nanoflow M.F { replace body of $L with { log info node 'n' 'a'; } };`
		nfRbL1b  = `alter nanoflow M.F { replace body of $L with { log info node 'n' 'c'; } };`
		mfCreate = "create microflow M.F ()\nbegin\n  log info node 'n' 'x';\nend;"
		mfModify = "create or modify microflow M.F ()\nbegin\n  log info node 'n' 'x';\nend;"
		mfDrop   = `drop microflow M.F;`
	)
	cases := []struct {
		name    string
		scripts []string
		want    []string
		wantWhy string
	}{
		// ALTER MICROFLOW: inserts.
		{"microflow: insert after the same anchor", []string{insA, insA2}, []string{"CONFLICT"}, "same flow activity"},
		{"microflow: insert before and after the same anchor", []string{insA, insBefA}, []string{"CONFLICT"}, "same flow activity"},
		{"microflow: insert after different anchors", []string{insA, insB}, nil, ""},
		{"microflow: insert after the same anchor of different microflows", []string{insA, insOther}, nil, ""},
		// ALTER MICROFLOW: replace and drop of a target.
		{"microflow: replace the same target twice", []string{repA, repA2}, []string{"CONFLICT"}, "same flow activity"},
		{"microflow: replace different targets", []string{repA, repB}, nil, ""},
		{"microflow: drop a target the other inserts after", []string{dropA, insA}, []string{"CONFLICT"}, "same flow activity"},
		// ALTER MICROFLOW: replace body of (a stored loop's body).
		{"microflow: replace body of the same loop twice", []string{rbL1, rbL1b}, []string{"CONFLICT"}, "replace body"},
		// Conservative: the planner does not look at which loop, nor at the other
		// script's targets, so these two also collide (see the report).
		{"microflow: replace body of different loops", []string{rbL1, rbL2}, []string{"CONFLICT"}, "replace body"},
		{"microflow: replace body of a loop, insert elsewhere", []string{rbL1, insB}, []string{"CONFLICT"}, "replace body"},
		{"microflow: insert elsewhere, then replace body of a loop", []string{insB, rbL1}, []string{"CONFLICT"}, "replace body"},
		// ALTER NANOFLOW follows the same rules, in its own unit.
		{"nanoflow: insert after the same anchor", []string{nfInsA, nfInsA2}, []string{"CONFLICT"}, "same flow activity"},
		{"nanoflow: insert after different anchors", []string{nfInsA, nfInsB}, nil, ""},
		{"nanoflow: replace body of the same loop twice", []string{nfRbL1, nfRbL1b}, []string{"CONFLICT"}, "replace body"},
		{"a microflow and a nanoflow with one name are different documents", []string{insA, nfInsA}, nil, ""},
		// An alter against a whole-document statement.
		{"alter, then create or modify of the same microflow", []string{insA, mfModify}, []string{"CONFLICT"}, "whole document"},
		{"create or modify, then alter of the same microflow", []string{mfModify, insA}, []string{"CONFLICT"}, "whole document"},
		{"create or modify of a microflow and alter of another", []string{mfModify, insOther}, nil, ""},
		{"create, then alter of the same microflow", []string{mfCreate, insA}, []string{"DEPENDS", "DEPENDS"}, "create must come first"},
		// The alter comes first: the name-based check calls it wrong order, but the
		// pairwise check still says "create must come first" (see the report).
		{"alter, then create of the same microflow", []string{insA, mfCreate}, []string{"CONFLICT", "DEPENDS"}, "applied AFTER"},
		{"alter, then drop of the same microflow", []string{insA, mfDrop}, []string{"CONFLICT"}, "whole document"},
		{"drop, then alter of the same microflow", []string{mfDrop, insA}, []string{"CONFLICT", "CONFLICT"}, "drops or renames before"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, res := run(t, c.scripts...)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("findings = %v, want %v\n%s", got, c.want, flowFindings(res))
			}
			if c.wantWhy == "" {
				return
			}
			for _, f := range res.Findings {
				if strings.Contains(f.Why, c.wantWhy) {
					return
				}
			}
			t.Fatalf("no finding says %q\n%s", c.wantWhy, flowFindings(res))
		})
	}
}

// TestPlanCallDependency covers the name-based check for microflows that call
// microflows: a script that calls M.Callee needs the script that creates it
// (DEPENDS in the right order, CONFLICT in the wrong one) and must not run after
// a script that drops or renames it.
func TestPlanCallDependency(t *testing.T) {
	const (
		callee     = "create microflow M.Callee ()\nbegin\n  log info node 'n' 'x';\nend;"
		callee2    = "create microflow M.Callee2 ()\nbegin\n  log info node 'n' 'x';\nend;"
		calleeBoth = "create microflow M.Callee ()\nbegin\n  log info node 'n' 'x';\nend;\ncreate microflow M.Callee2 ()\nbegin\n  log info node 'n' 'x';\nend;"
		caller     = "create microflow M.Caller ()\nbegin\n  call microflow M.Callee();\nend;"
		callerTwo  = "create microflow M.Caller ()\nbegin\n  call microflow M.Callee();\n  call microflow M.Callee2();\nend;"
		callerAlt  = `alter microflow M.Other { insert after $A { call microflow M.Callee(); } };`
		selfBoth   = callee + "\n" + caller
		dropCallee = `drop microflow M.Callee;`
		renCallee  = `rename microflow M.Callee to Renamed;`
		callerLog  = "create microflow M.Caller ()\nbegin\n  log info node 'n' 'M.Callee';\nend;"
	)
	cases := []struct {
		name    string
		scripts []string
		want    []string
		wantWhy string
	}{
		{"callee created first, then the caller", []string{callee, caller}, []string{"DEPENDS"}, "needs M.Callee created by s1 (apply order ok)"},
		{"caller first, callee created after", []string{caller, callee}, []string{"CONFLICT"}, "applied AFTER"},
		{"caller and callee in one script", []string{selfBoth, callee2}, nil, ""},
		{"a call inserted by an alter, callee created first", []string{callee, callerAlt}, []string{"DEPENDS"}, "needs M.Callee"},
		{"a call inserted by an alter, callee created after", []string{callerAlt, callee}, []string{"CONFLICT"}, "applied AFTER"},
		{"caller needs two documents of one script", []string{calleeBoth, callerTwo}, []string{"DEPENDS"}, "needs M.Callee, M.Callee2 created by s1"},
		{"callee dropped before the caller", []string{dropCallee, caller}, []string{"CONFLICT"}, "which s1 drops or renames before it runs"},
		{"caller before the callee is dropped", []string{caller, dropCallee}, nil, ""},
		{"callee renamed away before the caller", []string{renCallee, caller}, []string{"CONFLICT"}, "which s1 drops or renames before it runs"},
		{"caller before the callee is renamed away", []string{caller, renCallee}, nil, ""},
		{"callee dropped, a caller that calls another microflow", []string{dropCallee, callee2}, nil, ""},
		{"callee dropped and recreated by one script, then the caller", []string{dropCallee + "\n" + callee, caller}, []string{"DEPENDS"}, "needs M.Callee created by s1"},
		// refsOf reads every "Module.Name" string, so a log message that is only
		// text still counts as a use (see the report).
		{"a log text that looks like a name counts as a use", []string{dropCallee, callerLog}, []string{"CONFLICT"}, "which s1 drops or renames before it runs"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, res := run(t, c.scripts...)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("findings = %v, want %v\n%s", got, c.want, flowFindings(res))
			}
			if c.wantWhy == "" {
				return
			}
			for _, f := range res.Findings {
				if strings.Contains(f.Why, c.wantWhy) {
					return
				}
			}
			t.Fatalf("no finding says %q\n%s", c.wantWhy, flowFindings(res))
		})
	}

	// `create or modify` may create the document, or only rewrite one the
	// project already has. Applied first it is a dependency worth showing; applied
	// after the caller it cannot be called wrong, because the callee may already
	// exist.
	t.Run("callee that create or modify may create is a dependency when it runs first", func(t *testing.T) {
		mod := "create or modify microflow M.Callee ()\nbegin\n  log info node 'n' 'x';\nend;"
		got, _ := run(t, mod, caller)
		if strings.Join(got, ",") != "DEPENDS" {
			t.Fatalf("findings = %v, want [DEPENDS]", got)
		}
		got, _ = run(t, caller, mod)
		if len(got) != 0 {
			t.Fatalf("callee rewritten after its caller: findings = %v, want none (it may already exist)", got)
		}
	})

	t.Run("a plain create still decides the order", func(t *testing.T) {
		plain := "create microflow M.Callee ()\nbegin\n  log info node 'n' 'x';\nend;"
		got, _ := run(t, caller, plain)
		if strings.Join(got, ",") != "CONFLICT" {
			t.Fatalf("findings = %v, want [CONFLICT]", got)
		}
	})

	t.Run("create or modify of the same document by both is not a dependency", func(t *testing.T) {
		mod := "create or modify microflow M.Callee ()\nbegin\n  log info node 'n' 'x';\nend;"
		both := "create or modify microflow M.Callee ()\nbegin\n  log info node 'n' 'y';\nend;\n" + caller
		got, _ := run(t, mod, both)
		for _, l := range got {
			if l == "DEPENDS" {
				t.Fatalf("findings = %v: a script that rewrites the callee itself does not depend on the other", got)
			}
		}
	})

	t.Run("culprit is the caller that runs before its callee exists", func(t *testing.T) {
		_, res := run(t, caller, callee)
		got := res.Culprits()
		if _, ok := got["s1"]; !ok || len(got) != 1 {
			t.Fatalf("culprits = %v, want only s1 (the caller)", got)
		}
	})
	t.Run("culprit is the caller that runs after its callee is dropped", func(t *testing.T) {
		_, res := run(t, dropCallee, caller)
		got := res.Culprits()
		if _, ok := got["s2"]; !ok || len(got) != 1 {
			t.Fatalf("culprits = %v, want only s2 (the caller)", got)
		}
	})
}

// TestPlanUnmodelled covers the "not modelled" list that `mxcli plan --strict`
// turns into exit status 3. A statement lands there only when it is not
// read-only and names no target at all (no qualified name, no usual naming
// field), such as `alter entities` with no module. cmd_plan.go calls os.Exit,
// so the exit status itself is not testable here: the command exits 1 when
// Conflicts() > 0, else 3 when --strict and len(Unmodelled) > 0.
func TestPlanUnmodelled(t *testing.T) {
	const (
		sweepA   = `alter entities add attribute Note: String(10);`
		sweepB   = `alter entities add attribute Other: String(10);`
		sweepIn  = `alter entities in Sales add attribute Note: String(10);`
		sweepIn2 = `alter entities in Sales add attribute Other: String(10);`
		entA     = `create persistent entity M.A ("X": String(10));`
		entA2    = `create persistent entity M.A ("Z": String(10));`
		descr    = `describe entity M.A;`
		show     = `show entities;`
	)
	t.Run("a statement with no target is listed", func(t *testing.T) {
		got, res := run(t, sweepA, entA)
		if len(got) != 0 {
			t.Fatalf("findings = %v, want none\n%s", got, flowFindings(res))
		}
		if len(res.Unmodelled) != 1 {
			t.Fatalf("unmodelled = %d, want 1: %v", len(res.Unmodelled), res.Unmodelled)
		}
		u := res.Unmodelled[0]
		if u.Script != "s1" || u.Line != 1 || u.Unit != "module:*" || !u.Guess || strings.Join(u.Props, ",") != "AlterEntitiesStmt" {
			t.Fatalf("unmodelled touch = %+v, want s1 statement 1 of type AlterEntitiesStmt on module:*", u)
		}
	})
	t.Run("two such statements are never compared with each other", func(t *testing.T) {
		got, res := run(t, sweepA, sweepB)
		if len(got) != 0 {
			t.Fatalf("findings = %v, want none\n%s", got, flowFindings(res))
		}
		if len(res.Unmodelled) != 2 {
			t.Fatalf("unmodelled = %d, want 2", len(res.Unmodelled))
		}
	})
	t.Run("the line is the statement index, counting modelled ones", func(t *testing.T) {
		_, res := run(t, entA+"\n"+sweepA)
		if len(res.Unmodelled) != 1 || res.Unmodelled[0].Line != 2 {
			t.Fatalf("unmodelled = %+v, want one at statement 2", res.Unmodelled)
		}
	})
	t.Run("a modelled script has nothing unmodelled", func(t *testing.T) {
		_, res := run(t, entA, `create persistent entity M.B ("Y": String(10));`)
		if len(res.Unmodelled) != 0 {
			t.Fatalf("unmodelled = %v, want none", res.Unmodelled)
		}
	})
	t.Run("read-only statements are neither touches nor unmodelled", func(t *testing.T) {
		_, res := run(t, descr, show)
		if len(res.Touches) != 0 || len(res.Unmodelled) != 0 {
			t.Fatalf("touches = %v, unmodelled = %v, want none", res.Touches, res.Unmodelled)
		}
	})
	t.Run("a guessed statement that has a target is not listed", func(t *testing.T) {
		// `alter entities in Sales` is also a guess (treated as the document
		// "entities:Sales") but it names Sales, so --strict would not exit 3 for it.
		got, res := run(t, sweepIn, entA)
		if len(got) != 0 {
			t.Fatalf("findings = %v, want none\n%s", got, flowFindings(res))
		}
		if len(res.Unmodelled) != 0 {
			t.Fatalf("unmodelled = %v, want none", res.Unmodelled)
		}
		guessed := 0
		for _, x := range res.Touches {
			if x.Guess {
				guessed++
			}
		}
		if guessed != 1 {
			t.Fatalf("guessed touches = %d, want 1: %v", guessed, res.Touches)
		}
	})
	t.Run("two guessed statements on one target still collide", func(t *testing.T) {
		got, _ := run(t, sweepIn, sweepIn2)
		if strings.Join(got, ",") != "CONFLICT" {
			t.Fatalf("findings = %v, want [CONFLICT]", got)
		}
	})
	t.Run("a conflict and an unmodelled statement together", func(t *testing.T) {
		// plan exits 1 here even with --strict: the conflict wins over exit 3.
		_, res := run(t, entA+"\n"+sweepA, entA2)
		if res.Conflicts() != 1 || len(res.Unmodelled) != 1 {
			t.Fatalf("conflicts = %d, unmodelled = %d, want 1 and 1", res.Conflicts(), len(res.Unmodelled))
		}
	})
	t.Run("strict condition: no conflict, something unmodelled", func(t *testing.T) {
		_, res := run(t, sweepA, entA)
		if res.Conflicts() != 0 || len(res.Unmodelled) == 0 {
			t.Fatalf("conflicts = %d, unmodelled = %d, want 0 and >0 (exit 3 with --strict)", res.Conflicts(), len(res.Unmodelled))
		}
	})
	t.Run("output lists the unmodelled statements", func(t *testing.T) {
		_, res := run(t, sweepA, entA)
		var all, only bytes.Buffer
		res.Write(&all)
		res.WriteFindings(&only)
		for name, out := range map[string]string{"Write": all.String(), "WriteFindings": only.String()} {
			if !strings.Contains(out, "not modelled: 1 statement(s)") || !strings.Contains(out, "s1#1 [AlterEntitiesStmt]") {
				t.Fatalf("%s output lacks the unmodelled section:\n%s", name, out)
			}
		}
		if !strings.Contains(all.String(), "[statement type not modelled: treated as the whole document]") {
			t.Fatalf("Write output does not mark the guessed touch:\n%s", all.String())
		}
		if strings.Contains(only.String(), "== what each script touches") {
			t.Fatalf("WriteFindings printed the touches:\n%s", only.String())
		}
	})
	t.Run("output with no findings and nothing unmodelled", func(t *testing.T) {
		_, res := run(t, entA, `create persistent entity M.B ("Y": String(10));`)
		var out bytes.Buffer
		res.WriteFindings(&out)
		if !strings.Contains(out.String(), "none: the scripts compose in any order") || strings.Contains(out.String(), "not modelled") {
			t.Fatalf("unexpected output:\n%s", out.String())
		}
	})
}
