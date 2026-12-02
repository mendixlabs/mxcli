package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPlanManyScripts covers three or more scripts: every pair is compared, the
// findings of each pair are independent, and Culprits names the scripts that
// have to give way.
func TestPlanManyScripts(t *testing.T) {
	const (
		setA   = `alter page M.P { set (Class: 'a') on w1; };`
		setB   = `alter page M.P { set (Class: 'b') on w1; };`
		setC   = `alter page M.P { set (Class: 'c') on w1; };`
		setOth = `alter page M.P { set (Style: 'c') on w1; };`
		entA   = `create persistent entity M.A ("X": String(10));`
		entB   = `create persistent entity M.B ("X": String(10));`
		entA2  = `create persistent entity M.A ("Z": String(10));`
	)
	runPlanCases(t, []planCase{
		{"three scripts that all set one property", []string{setA, setB, setC}, []string{"CONFLICT", "CONFLICT", "CONFLICT"}, ""},
		{"three scripts, only the first and third collide", []string{setA, setOth, setC}, []string{"CONFLICT"}, ""},
		{"three independent scripts", []string{entA, entB, setOth}, nil, ""},
		{"four scripts, one pair collides", []string{entA, entB, setOth, entA2}, []string{"CONFLICT"}, ""},
	})
	t.Run("three conflicting scripts: the later two give way", func(t *testing.T) {
		_, res := run(t, setA, setB, setC)
		got := res.Culprits()
		if _, ok := got["s2"]; !ok {
			t.Fatalf("culprits = %v, want s2", got)
		}
		if _, ok := got["s3"]; !ok {
			t.Fatalf("culprits = %v, want s3", got)
		}
		if _, ok := got["s1"]; ok {
			t.Fatalf("culprits = %v, s1 is applied first and must not give way", got)
		}
	})
	t.Run("a culprit is named once, with the first conflict as the reason", func(t *testing.T) {
		_, res := run(t, setA, setB, setC)
		if !strings.Contains(res.Culprits()["s3"], "conflicts with s1") {
			t.Fatalf("culprit reason = %q, want the first conflict (with s1)", res.Culprits()["s3"])
		}
	})
	t.Run("no conflicts, no culprits", func(t *testing.T) {
		_, res := run(t, entA, entB, setOth)
		if len(res.Culprits()) != 0 {
			t.Fatalf("culprits = %v, want none", res.Culprits())
		}
	})
	t.Run("an ORDER finding is not a culprit", func(t *testing.T) {
		_, res := run(t,
			`alter page M.P { insert after w1 { actionbutton b1 (Caption: 'a') }; };`,
			`alter page M.P { insert after w1 { actionbutton b2 (Caption: 'b') }; };`)
		if len(res.Findings) != 1 || res.Conflicts() != 0 || len(res.Culprits()) != 0 {
			t.Fatalf("findings = %d, conflicts = %d, culprits = %v, want one ORDER and no culprit", len(res.Findings), res.Conflicts(), res.Culprits())
		}
	})
	t.Run("the names are the apply order", func(t *testing.T) {
		_, res := run(t, entA, entB, setA)
		if strings.Join(res.Names, ",") != "s1,s2,s3" {
			t.Fatalf("names = %v", res.Names)
		}
	})
}

// TestPlanCycles covers scripts that need each other. The planner compares
// scripts pairwise, never as a graph: a cycle shows up as one wrong-order
// CONFLICT per edge that points backwards, and is never reported as a cycle.
func TestPlanCycles(t *testing.T) {
	const (
		mfAcallsB = "create microflow M.A ()\nbegin\n  call microflow M.B();\nend;"
		mfBcallsA = "create microflow M.B ()\nbegin\n  call microflow M.A();\nend;"
		mfBcallsC = "create microflow M.B ()\nbegin\n  call microflow M.C();\nend;"
		mfCcallsA = "create microflow M.C ()\nbegin\n  call microflow M.A();\nend;"
		mfCcallsB = "create microflow M.C ()\nbegin\n  call microflow M.B();\nend;"
		mfDcallsC = "create microflow M.D ()\nbegin\n  call microflow M.C();\nend;"
	)
	t.Run("two scripts that create and call each other", func(t *testing.T) {
		// s1 needs M.B from s2 (applied later: CONFLICT); s2 needs M.A from s1 (DEPENDS).
		got, res := run(t, mfAcallsB, mfBcallsA)
		if strings.Join(got, ",") != "CONFLICT,DEPENDS" {
			t.Fatalf("findings = %v, want [CONFLICT DEPENDS]\n%s", got, flowFindings(res))
		}
		if _, ok := res.Culprits()["s1"]; !ok || len(res.Culprits()) != 1 {
			t.Fatalf("culprits = %v, want only s1", res.Culprits())
		}
	})
	t.Run("the same cycle in the other order", func(t *testing.T) {
		got, res := run(t, mfBcallsA, mfAcallsB)
		if strings.Join(got, ",") != "CONFLICT,DEPENDS" {
			t.Fatalf("findings = %v, want [CONFLICT DEPENDS]\n%s", got, flowFindings(res))
		}
		if _, ok := res.Culprits()["s1"]; !ok || len(res.Culprits()) != 1 {
			t.Fatalf("culprits = %v, want only s1", res.Culprits())
		}
	})
	t.Run("a chain in apply order has only DEPENDS", func(t *testing.T) {
		// s1 creates B (it calls C, created by s2 later: use mfBcallsA instead, whose A exists nowhere).
		got, res := run(t, mfBcallsA, mfCcallsB, mfDcallsC)
		if strings.Join(got, ",") != "DEPENDS,DEPENDS" || res.Conflicts() != 0 {
			t.Fatalf("findings = %v, conflicts = %d, want [DEPENDS DEPENDS] and 0\n%s", got, res.Conflicts(), flowFindings(res))
		}
	})
	t.Run("a chain applied in reverse is a conflict per backward edge", func(t *testing.T) {
		got, res := run(t, mfDcallsC, mfCcallsB, mfBcallsA)
		if strings.Join(got, ",") != "CONFLICT,CONFLICT" {
			t.Fatalf("findings = %v, want [CONFLICT CONFLICT]\n%s", got, flowFindings(res))
		}
		c := res.Culprits()
		if _, ok := c["s1"]; !ok {
			t.Fatalf("culprits = %v, want s1", c)
		}
		if _, ok := c["s2"]; !ok {
			t.Fatalf("culprits = %v, want s2", c)
		}
	})
	t.Run("a three-script cycle", func(t *testing.T) {
		// s1: A calls B; s2: B calls C; s3: C calls A.
		got, res := run(t, mfAcallsB, mfBcallsC, mfCcallsA)
		if strings.Join(got, ",") != "CONFLICT,CONFLICT,DEPENDS" {
			t.Fatalf("findings = %v, want [CONFLICT CONFLICT DEPENDS]\n%s", got, flowFindings(res))
		}
		c := res.Culprits()
		if _, ok := c["s1"]; !ok {
			t.Fatalf("culprits = %v, want s1", c)
		}
		if _, ok := c["s2"]; !ok {
			t.Fatalf("culprits = %v, want s2", c)
		}
		if _, ok := c["s3"]; ok {
			t.Fatalf("culprits = %v, s3 only depends on an earlier script", c)
		}
	})
}

// TestPlanNanoflowCallee covers a nanoflow that is called. A call mentions the
// nanoflow's qualified name, which is all the name-based check reads, so it
// behaves like a microflow callee.
func TestPlanNanoflowCallee(t *testing.T) {
	const (
		nf       = "create nanoflow M.NF ()\nreturns boolean as $r\nbegin\n  declare $r boolean = true;\n  return $r;\nend;"
		nfMod    = "create or modify nanoflow M.NF ()\nreturns boolean as $r\nbegin\n  declare $r boolean = true;\n  return $r;\nend;"
		callNF   = "create nanoflow M.Caller ()\nbegin\n  declare $x boolean = false;\n  $x = call nanoflow M.NF();\nend;"
		mfCaller = "create microflow M.MFCaller ()\nbegin\n  declare $x boolean = false;\n  $x = call nanoflow M.NF();\nend;"
		dropNF   = `drop nanoflow M.NF;`
		renNF    = `rename nanoflow M.NF to NF2;`
		altNF    = `alter nanoflow M.NF { insert after $A { log info node 'n' 'a'; } };`
	)
	runPlanCases(t, []planCase{
		{"nanoflow created first, then its caller", []string{nf, callNF}, []string{"DEPENDS"}, "needs M.NF created by s1"},
		{"a microflow calls a nanoflow created first", []string{nf, mfCaller}, []string{"DEPENDS"}, "needs M.NF"},
		{"caller first, nanoflow created after", []string{callNF, nf}, []string{"CONFLICT"}, "applied AFTER"},
		{"nanoflow dropped before its caller", []string{dropNF, callNF}, []string{"CONFLICT"}, "drops or renames before"},
		{"nanoflow renamed away before its caller", []string{renNF, callNF}, []string{"CONFLICT"}, "drops or renames before"},
		{"caller before the nanoflow is dropped", []string{callNF, dropNF}, nil, ""},
		{"nanoflow created or modified first, then its caller", []string{nfMod, callNF}, []string{"DEPENDS"}, "needs M.NF"},
		{"caller first, nanoflow created or modified after", []string{callNF, nfMod}, nil, ""},
		{"nanoflow created, then altered by another script", []string{nf, altNF}, []string{"DEPENDS", "DEPENDS"}, "create must come first"},
	})
}

// TestAnalyzeFiles covers reading scripts from disk: BOM, parse errors, missing
// files and the display names.
func TestAnalyzeFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string, bom bool) string {
		t.Helper()
		p := filepath.Join(dir, name)
		b := []byte(body)
		if bom {
			b = append([]byte{0xEF, 0xBB, 0xBF}, b...)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const (
		ent1 = "mdl 1;\ncreate persistent entity M.A (\"X\": String(10));\n"
		ent2 = "mdl 1;\ncreate persistent entity M.A (\"Z\": String(10));\n"
		entB = "mdl 1;\ncreate persistent entity M.B (\"Y\": String(10));\n"
	)
	t.Run("two scripts that collide", func(t *testing.T) {
		res, err := AnalyzeFiles([]string{write("a.mdl", ent1, false), write("b.mdl", ent2, false)})
		if err != nil {
			t.Fatal(err)
		}
		if res.Conflicts() != 1 || strings.Join(res.Names, ",") != "a.mdl,b.mdl" {
			t.Fatalf("conflicts = %d, names = %v, want 1 and a.mdl,b.mdl", res.Conflicts(), res.Names)
		}
	})
	t.Run("a UTF-8 BOM is skipped", func(t *testing.T) {
		res, err := AnalyzeFiles([]string{write("bom1.mdl", ent1, true), write("bom2.mdl", ent2, true)})
		if err != nil {
			t.Fatalf("a script with a BOM must parse: %v", err)
		}
		if res.Conflicts() != 1 {
			t.Fatalf("conflicts = %d, want 1", res.Conflicts())
		}
	})
	t.Run("one script with a BOM and one without", func(t *testing.T) {
		res, err := AnalyzeFiles([]string{write("bom3.mdl", ent1, true), write("nobom.mdl", entB, false)})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Findings) != 0 || len(res.Touches) != 2 {
			t.Fatalf("findings = %v, touches = %d, want none and 2", res.Findings, len(res.Touches))
		}
	})
	t.Run("a parse error names the file", func(t *testing.T) {
		bad := write("bad.mdl", "mdl 1;\nthis is not mdl ((\n", false)
		_, err := AnalyzeFiles([]string{write("good.mdl", ent1, false), bad})
		if err == nil || !strings.Contains(err.Error(), "bad.mdl") || !strings.Contains(err.Error(), "parse error") {
			t.Fatalf("err = %v, want a parse error naming bad.mdl", err)
		}
	})
	t.Run("a missing file names the file", func(t *testing.T) {
		missing := filepath.Join(dir, "missing.mdl")
		_, err := AnalyzeFiles([]string{write("here.mdl", ent1, false), missing})
		if err == nil || !strings.Contains(err.Error(), "read ") || !strings.Contains(err.Error(), "missing.mdl") {
			t.Fatalf("err = %v, want a read error naming missing.mdl", err)
		}
	})
	t.Run("the first bad script is the one reported", func(t *testing.T) {
		b1 := write("bad1.mdl", "mdl 1;\nnope ((\n", false)
		b2 := write("bad2.mdl", "mdl 1;\nnope ((\n", false)
		_, err := AnalyzeFiles([]string{b1, b2})
		if err == nil || !strings.Contains(err.Error(), "bad1.mdl") || strings.Contains(err.Error(), "bad2.mdl") {
			t.Fatalf("err = %v, want only bad1.mdl", err)
		}
	})
	t.Run("a script with no statements has no touches", func(t *testing.T) {
		res, err := AnalyzeFiles([]string{write("empty1.mdl", "mdl 1;\n", false), write("empty2.mdl", ent1, false)})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Findings) != 0 || len(res.Touches) != 1 {
			t.Fatalf("findings = %v, touches = %d, want none and 1", res.Findings, len(res.Touches))
		}
	})
	t.Run("two files with one base name get distinct display names", func(t *testing.T) {
		sub := filepath.Join(dir, "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(sub, "a.mdl")
		if err := os.WriteFile(other, []byte(ent2), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := AnalyzeFiles([]string{filepath.Join(dir, "a.mdl"), other})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(res.Names, ",") != "a.mdl,a.mdl#2" || res.Conflicts() != 1 {
			t.Fatalf("names = %v, conflicts = %d, want a.mdl,a.mdl#2 and 1", res.Names, res.Conflicts())
		}
	})
}
