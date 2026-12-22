// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2591 (upstream mendixlabs/mxcli#1949): DESCRIBE leaves out a
// layout annotation the builder would derive on its own, so a tool reading the
// description into a per-activity model cannot tell "not stated" from
// "default". `describe … with layout` states the whole layout: @start, every
// @position and an @anchor with both sides for every connected activity.
func TestDescribeWithLayout_StatesDerivedLayout_2591(t *testing.T) {
	exec, out := describeExecutor(t)
	run(t, exec, `create microflow FeedbackModule.ACT_layout ()
begin
  @start(0, 200)
  @position(160, 200)
  @anchor(from: right, to: left)
  @caption 'Activity'
  declare $x Boolean = false;
  @position(340, 200)
  return;
end;`)
	want := []string{"@start(0, 200)", "@position(160, 200)", "@anchor(from: right, to: left)", "@position(340, 200)"}

	// The control: the canonical description leaves the derived layout out.
	plain := describeText(t, exec, out, "describe microflow FeedbackModule.ACT_layout;")
	if strings.Contains(plain, "@start(") || strings.Contains(plain, "@anchor(") {
		t.Fatalf("control: the canonical description already states the derived layout, so this test proves nothing:\n%s", plain)
	}

	full := describeText(t, exec, out, "describe microflow FeedbackModule.ACT_layout with layout;")
	for _, w := range want {
		if !strings.Contains(full, w) {
			t.Errorf("with layout: %q is missing:\n%s", w, full)
		}
	}

	// It still re-executes to the same flow.
	before := fullGeometry(t, exec, "microflow", "FeedbackModule.ACT_layout")
	run(t, exec, strings.Replace(withoutGrant(full), "create microflow", "create or modify microflow", 1))
	sameGeometry(t, "re-executing the with-layout description", before, fullGeometry(t, exec, "microflow", "FeedbackModule.ACT_layout"))
}

// A decision states its incoming side and both branches' sides; a nanoflow
// takes the option too.
func TestDescribeWithLayout_DecisionAndNanoflow_2591(t *testing.T) {
	exec, out := describeExecutor(t)
	for _, kind := range []string{"microflow", "nanoflow"} {
		t.Run(kind, func(t *testing.T) {
			name := "FeedbackModule.ACT_layout_if_" + kind
			run(t, exec, `create `+kind+` `+name+` ($Flag: Boolean)
begin
  if $Flag then
    declare $x Boolean = true;
  end if;
  return;
end;`)
			full := describeText(t, exec, out, "describe "+kind+" "+name+" with layout;")
			for _, w := range []string{"@start(", "true: (from: ", "false: (from: ", "@anchor(from: right, to: left)"} {
				if !strings.Contains(full, w) {
					t.Errorf("with layout: %q is missing:\n%s", w, full)
				}
			}
			before := fullGeometry(t, exec, kind, name)
			run(t, exec, strings.Replace(withoutGrant(full), "create "+kind, "create or modify "+kind, 1))
			sameGeometry(t, "re-executing the with-layout description", before, fullGeometry(t, exec, kind, name))
		})
	}
}

// Studio Pro-drawn flows: the with-layout description of each re-executes to
// the stored geometry, as the canonical one does.
func TestDescribeWithLayout_StudioProFlowsRoundTrip_2591(t *testing.T) {
	exec, out := describeExecutor(t)
	for _, tc := range []struct{ kind, name string }{
		{"microflow", "Administration.ChangeMyPassword"},
		{"microflow", "Administration.SaveNewAccount"},
		{"nanoflow", "FeedbackModule.ACT_Feedback_UploadImage"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := fullGeometry(t, exec, tc.kind, tc.name)
			full := describeText(t, exec, out, "describe "+tc.kind+" "+tc.name+" with layout;")
			if !strings.Contains(full, "@start(") {
				t.Errorf("with layout: no @start:\n%s", full)
			}
			run(t, exec, withoutGrant(full))
			sameGeometry(t, "re-executing the with-layout description", before, fullGeometry(t, exec, tc.kind, tc.name))
		})
	}
}
