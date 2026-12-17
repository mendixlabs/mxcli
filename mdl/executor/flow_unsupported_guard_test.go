// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// The unsupported-activity guards (validate_unsupported_actions.go) on Studio
// Pro's own flows. A drop + create from the description and the mdl 0
// whole-flow rebuild must be refused before anything is written — the rebuild
// in the verdict pass too (FlowUnsupportedRule), so a script is not left
// half-applied; the in-place splice under mdl 1 keeps the activity and stays
// allowed (mendixlabs/mxcli#1735, #1738).
//
// The subjects are WorkflowCommons' jump-to flows in ako/TestApp. Their
// actions (Generate jump-to options, Apply jump-to option) have MDL since
// ako/mxcli#2703, and no TestApp flow holds an action mxcli cannot describe any
// more. So the copy the tests open relabels those two stored actions as
// Microflows$GenerateDocumentAction, an action mxcli still has no MDL for
// (#1738): the flows stay Studio Pro's own — every other element, every $ID,
// position and flow untouched — and the activity is one the reader keeps as
// an UnsupportedAction, which is what the guards are about.

const (
	unsupportedFlow = "WorkflowCommons.ACT_Workflow_JumpTo"
	// unmappedAction is the $Type the stored jump-to actions are relabelled to.
	unmappedAction = "Microflows$GenerateDocumentAction"
)

// openTestAppWithUnmappedAction opens a TestApp copy whose stored
// GenerateJumpToOptionsAction and ApplyJumpToOptionAction carry
// unmappedAction as their $Type.
func openTestAppWithUnmappedAction(t *testing.T) (*Executor, *bytes.Buffer) {
	t.Helper()
	return openTestAppCopyPrepared(t, func(t *testing.T, dir string) {
		relabelled := 0
		err := filepath.WalkDir(filepath.Join(dir, "mprcontents"), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".mxunit") {
				return err
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if !bytes.Contains(raw, []byte("JumpToOption")) {
				return nil
			}
			var doc bson.D
			if err := bson.Unmarshal(raw, &doc); err != nil {
				return err
			}
			n := relabelJumpToActions(&doc)
			if n == 0 {
				return nil
			}
			relabelled += n
			out, err := bson.Marshal(doc)
			if err != nil {
				return err
			}
			return os.WriteFile(p, out, 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
		if relabelled == 0 {
			t.Fatal("control: the TestApp copy holds no jump-to action to relabel")
		}
	})
}

// relabelJumpToActions sets unmappedAction as the $Type of every jump-to
// action in doc, returning how many it changed.
func relabelJumpToActions(doc *bson.D) int {
	n := 0
	for i, e := range *doc {
		switch v := e.Value.(type) {
		case string:
			if e.Key == "$Type" && (v == "Microflows$GenerateJumpToOptionsAction" || v == "Microflows$ApplyJumpToOptionAction") {
				(*doc)[i].Value = unmappedAction
				n++
			}
		case bson.D:
			n += relabelJumpToActions(&v)
			(*doc)[i].Value = v
		case bson.A:
			for j, item := range v {
				if d, ok := item.(bson.D); ok {
					n += relabelJumpToActions(&d)
					v[j] = d
				}
			}
		}
	}
	return n
}

// describeQualified prints describe output for a flow named Module.Name.
func describeQualified(t *testing.T, exec *Executor, kind, name string) string {
	t.Helper()
	var buf bytes.Buffer
	saved := exec.output
	exec.output = &buf
	defer func() { exec.output = saved }()
	if err := afRun(t, exec, "describe "+kind+" "+name+";"); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func verdictRules(t *testing.T, exec *Executor, src string) map[string]string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	got := map[string]string{}
	for _, v := range exec.CheckFlowVerdicts(prog) {
		got[v.RuleID] += v.Message + "\n"
	}
	return got
}

// withoutHeader strips a leading `mdl n;` line from describe output.
func withoutHeader(s string) string {
	if i := strings.Index(s, "\n"); i >= 0 && strings.HasPrefix(strings.TrimSpace(s), "mdl ") {
		return s[i+1:]
	}
	return s
}

func dropRecreateRefusals(t *testing.T, exec *Executor, src string) []error {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	return validateDropRecreateKeepsActivities(exec.newExecContext(context.Background()), prog)
}

func TestUnsupportedActionGuard_DropAndCreateIsRefused(t *testing.T) {
	exec, _ := openTestAppWithUnmappedAction(t)
	described := describeQualified(t, exec, "microflow", unsupportedFlow)
	if !strings.Contains(described, "Unsupported action: "+unmappedAction) {
		t.Fatalf("control: %s no longer holds the unsupported action:\n%s", unsupportedFlow, described)
	}
	src := "mdl 1;\ndrop microflow " + unsupportedFlow + ";\n" + withoutHeader(described)
	errs := dropRecreateRefusals(t, exec, src)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), unmappedAction) {
		t.Fatalf("drop + create of %s: want one refusal naming the action, got %v", unsupportedFlow, errs)
	}
}

// Control: a drop + create of a flow with nothing unsupported is a deliberate
// rebuild and stays allowed.
func TestUnsupportedActionGuard_PlainRebuildIsAllowed(t *testing.T) {
	exec, _ := openTestAppCopy(t)
	const plain = "WorkflowCommons.SUB_WorkflowTaskDetail_Delete"
	described := describeQualified(t, exec, "microflow", plain)
	if strings.Contains(described, "Unsupported action") {
		t.Fatalf("control subject %s holds an unsupported action:\n%s", plain, described)
	}
	src := "mdl 1;\ndrop microflow " + plain + ";\n" + withoutHeader(described)
	if errs := dropRecreateRefusals(t, exec, src); len(errs) != 0 {
		t.Fatalf("a flow without unsupported actions was refused: %v", errs)
	}
}

// Under mdl 0 a `create or modify` the splice cannot make is rebuilt as a
// whole (MDL-V1-REBUILD warning) — the same loss, refused the same way. The
// insert at the start does not fit between the stored start event and the
// decision, which the script draws where they are, so the splice refuses it
// and mdl 0 falls back to the rebuild.
func TestUnsupportedActionGuard_Mdl0RebuildIsRefused(t *testing.T) {
	exec, _ := openTestAppWithUnmappedAction(t)
	// ACT_Workflow_JumpTo cannot be built from its description at all — the
	// unsupported action declares a variable the rest reads — so its verdict
	// is "unpredictable", not "rebuilt". This one builds.
	const applyFlow = "WorkflowCommons.ACT_WorkflowJumpToDetails_Apply"
	described := withoutHeader(describeQualified(t, exec, "microflow", applyFlow))
	if !strings.Contains(described, "Unsupported action: "+unmappedAction) {
		t.Fatalf("control: %s no longer holds the unsupported action:\n%s", applyFlow, described)
	}
	// Both paths' returns taken away, the else's replaced by an activity, makes
	// the two paths meet at a merge: a change to where the decision's paths
	// end, which the splice cannot make. mdl 1 refuses it, mdl 0 rebuilds the
	// flow (MDL-V1-REBUILD warning). Taking only the then-branch's return away
	// is not one: this microflow returns nothing, so that path still runs to
	// the end event, and it is the same graph (ako/mxcli#2958).
	i := strings.Index(described, "show page WorkflowCommons.Workflow_ActionConfirmation")
	if i < 0 {
		t.Fatalf("control: the then-branch's show page is gone:\n%s", described)
	}
	start := i + strings.Index(described[i:], "\n") + 1
	end := start + strings.Index(described[start:], "return;\n") + len("return;\n")
	src := "mdl 0;\n" + described[:start] + described[end:]
	if j := strings.Index(src, "  else\n"); j < 0 || !strings.Contains(src[j:], "    return;\n") {
		t.Fatalf("control: the else-branch's return is gone:\n%s", src)
	}
	j := strings.Index(src, "  else\n")
	src = src[:j] + strings.Replace(src[j:], "    return;\n", "    log info node 'X' 'invalid';\n", 1)
	if _, errs := visitor.Build(src); len(errs) > 0 {
		t.Fatalf("the edited script does not parse: %v\n%s", errs, src)
	}
	rules := verdictRules(t, exec, src)
	if _, rebuilt := rules[FlowRebuildRule]; !rebuilt {
		t.Fatalf("control: this edit no longer reaches the mdl 0 rebuild; verdicts: %v", rules)
	}
	if msg, ok := rules[FlowUnsupportedRule]; !ok || !strings.Contains(msg, unmappedAction) {
		t.Fatalf("the mdl 0 rebuild of %s was not refused naming the action; verdicts: %v", applyFlow, rules)
	}

	// exec without the verdict pass (--no-check, or the executor driven
	// directly) refuses the rewrite too, and the activity stays.
	if err := agreeExec(t, exec, src); err == nil || !strings.Contains(err.Error(), "cannot express") {
		t.Fatalf("exec of the rebuild = %v, want the refusal", err)
	}
	if got := describeQualified(t, exec, "microflow", applyFlow); !strings.Contains(got, "Unsupported action: "+unmappedAction) {
		t.Fatalf("the refused rebuild still lost the activity:\n%s", got)
	}
}

// Control: under mdl 1 the in-place splice keeps the unsupported activity, so
// an edit of the flow is not refused, and exec keeps the action.
func TestUnsupportedActionGuard_SpliceKeepsTheActivity(t *testing.T) {
	exec, out := openTestAppWithUnmappedAction(t)
	described := describeQualified(t, exec, "microflow", unsupportedFlow)
	if !strings.Contains(described, "Unsupported action: "+unmappedAction) {
		t.Fatalf("control: %s no longer holds the unsupported action:\n%s", unsupportedFlow, described)
	}
	const old = "'It is not allowed to apply jump to activity for this workflow.'"
	if !strings.Contains(described, old) {
		t.Fatalf("control: the message to edit is gone:\n%s", described)
	}
	src := "mdl 1;\n" + strings.Replace(withoutHeader(described), old, "'Jump to is not allowed for this workflow.'", 1)
	if msg, ok := verdictRules(t, exec, src)[FlowUnsupportedRule]; ok {
		t.Fatalf("an in-place splice was refused:\n%s", msg)
	}
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}
	if got := describeQualified(t, exec, "microflow", unsupportedFlow); !strings.Contains(got, "Jump to is not allowed") ||
		!strings.Contains(got, "Unsupported action: "+unmappedAction) {
		t.Fatalf("after the splice the flow lacks the edit or the unsupported activity:\n%s", got)
	}
}

// loopEditFlowOfQualified loads a stored microflow by its qualified name.
func loopEditFlowOfQualified(t *testing.T, exec *Executor, qn string) *microflows.Microflow {
	t.Helper()
	ctx := exec.newExecContext(context.Background())
	h, err := getHierarchy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	all, err := ctx.Backend.ListMicroflows()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if h.GetModuleName(h.FindModuleID(m.ContainerID))+"."+m.Name == qn {
			mf, err := ctx.Backend.GetMicroflow(m.ID)
			if err != nil {
				t.Fatal(err)
			}
			return mf
		}
	}
	t.Fatalf("%s not found", qn)
	return nil
}
