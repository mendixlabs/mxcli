// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// mendixlabs/mxcli#1691: a builder's script must give the same result when it
// runs twice. Each guard below is run twice on the Studio Pro-authored PedApp
// fixture, check and exec both accepting the second run, and is paired with the
// unguarded statement as the control that shows what the guard prevents.

const rerunSetup = `mdl 1;
create module RR;
create persistent entity RR.Sale ( /** Old text */ Status: String(200) );
create microflow RR.SUB_Old () returns Boolean as $Result
begin
  declare $Result Boolean = true;
  return $Result;
end;
create page RR.P1 (Title: 'P1', Layout: Atlas_Core.Atlas_Default) {
  container ctnMain { dynamictext txt1 (Content: 'one') }
};
`

func openRerunApp(t *testing.T) (*Executor, string) {
	t.Helper()
	exec, out, dir := openPedAppCopy(t)
	if err := agreeExec(t, exec, rerunSetup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	return exec, dir
}

// runTwice runs src twice, check then exec each time, and fails unless both
// accept both runs. It returns what the second exec printed.
func runTwice(t *testing.T, exec *Executor, dir, src string) string {
	t.Helper()
	assertAgree(t, exec, dir, src, "")
	saved := exec.output
	var second strings.Builder
	exec.output = &second
	defer func() { exec.output = saved }()
	assertAgree(t, exec, dir, src, "")
	return second.String()
}

func TestRerun1691_RenameIfExists(t *testing.T) {
	exec, dir := openRerunApp(t)
	const rename = "mdl 1;\nrename microflow if exists RR.SUB_Old to SUB_New;"
	second := runTwice(t, exec, dir, rename)
	if !strings.Contains(second, "skipped (if exists)") {
		t.Errorf("the second run does not say it skipped the rename:\n%s", second)
	}
	if got := describeOut(t, exec, "describe microflow RR.SUB_New"); !strings.Contains(got, "RR.SUB_New") {
		t.Errorf("the first run did not rename the microflow:\n%s", got)
	}

	// The script's next step: a thin wrapper under the old name. A rerun must
	// leave both alone, not rename the wrapper onto the taken name.
	const wrapper = "mdl 1;\ncreate microflow RR.SUB_Old () returns Boolean as $R\nbegin\n  $R = call microflow RR.SUB_New();\n  return $R;\nend;"
	if err := agreeExec(t, exec, wrapper); err != nil {
		t.Fatalf("wrapper: %v", err)
	}
	second = runTwice(t, exec, dir, rename)
	if !strings.Contains(second, "skipped (if exists)") {
		t.Errorf("a rename onto a taken name does not say it skipped:\n%s", second)
	}
	if got := describeOut(t, exec, "describe microflow RR.SUB_Old"); !strings.Contains(got, "call microflow RR.SUB_New") {
		t.Errorf("the wrapper under the old name was changed by the rerun:\n%s", got)
	}

	// CONTROL: unguarded, the same rerun is refused.
	assertAgree(t, exec, dir, "mdl 1;\nrename microflow RR.SUB_Old to SUB_New;", "already")
	assertAgree(t, exec, dir, "mdl 1;\nrename microflow RR.SUB_Gone to SUB_Other;", "not found")
}

func TestRerun1691_PageInsertIfNotExists(t *testing.T) {
	exec, dir := openRerunApp(t)
	const insert = "mdl 1;\nalter page RR.P1 {\n  insert if not exists after txt1 { dynamictext txt2 (Content: 'two') }\n};"
	second := runTwice(t, exec, dir, insert)
	if !strings.Contains(second, "skipped (if not exists)") {
		t.Errorf("the second run does not say it skipped the insert:\n%s", second)
	}
	got := describeOut(t, exec, "describe page RR.P1")
	if strings.Count(got, "dynamictext txt2") != 1 {
		t.Errorf("want txt2 once on the page:\n%s", got)
	}

	// A fragment of which only some widgets are on the page is ambiguous.
	partial := "mdl 1;\nalter page RR.P1 {\n  insert if not exists after txt1 { dynamictext txt2 (Content: 'two') dynamictext txt3 (Content: 'three') }\n};"
	if err := agreeExec(t, exec, partial); err == nil || !strings.Contains(err.Error(), "txt3") {
		t.Errorf("a partly present fragment must be refused, naming the missing widget: %v", err)
	}

	// CONTROL: unguarded, the rerun is refused.
	if err := agreeExec(t, exec, strings.Replace(insert, "insert if not exists", "insert", 1)); err == nil ||
		!strings.Contains(err.Error(), "duplicate widget name") {
		t.Errorf("control: the unguarded insert must be refused on a rerun, got %v", err)
	}
}

func TestRerun1691_FlowInsertIfNotExists(t *testing.T) {
	exec, dir := openRerunApp(t)
	const insert = "mdl 1;\nalter microflow RR.SUB_Old {\n  insert if not exists after $Result begin log info node 'Repro' 'Checked'; end;\n};"
	second := runTwice(t, exec, dir, insert)
	if !strings.Contains(second, "skipped (if not exists)") {
		t.Errorf("the second run does not say it skipped the insert:\n%s", second)
	}
	got := describeOut(t, exec, "describe microflow RR.SUB_Old")
	if n := strings.Count(got, "'Checked'"); n != 1 {
		t.Errorf("want the log activity once, got %d:\n%s", n, got)
	}

	// insert before: the statement already sits before the return.
	before := "mdl 1;\nalter microflow RR.SUB_Old {\n  insert if not exists before return $Result begin log info node 'Repro' 'Checked'; end;\n};"
	second = runTwice(t, exec, dir, before)
	if !strings.Contains(second, "skipped (if not exists)") {
		t.Errorf("insert before does not see the statement in front of its target:\n%s", second)
	}

	// A different statement at the same spot is not the same fragment.
	other := strings.Replace(insert, "'Checked'", "'Other'", 1)
	if err := agreeExec(t, exec, other); err != nil {
		t.Fatalf("a different fragment: %v", err)
	}
	got = describeOut(t, exec, "describe microflow RR.SUB_Old")
	if !strings.Contains(got, "'Other'") || strings.Count(got, "'Checked'") != 1 {
		t.Errorf("a different fragment must be inserted, the first kept once:\n%s", got)
	}

	// CONTROL: unguarded, the rerun doubles the activity.
	unguarded := strings.Replace(other, "insert if not exists", "insert", 1)
	if err := agreeExec(t, exec, unguarded); err != nil {
		t.Fatalf("control: %v", err)
	}
	got = describeOut(t, exec, "describe microflow RR.SUB_Old")
	if strings.Count(got, "'Other'") != 2 {
		t.Errorf("control: the unguarded insert should double the activity:\n%s", got)
	}
}
