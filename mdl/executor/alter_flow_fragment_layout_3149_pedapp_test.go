// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// ako/mxcli#3149 (mendixlabs/mxcli#2184): layout lines in an ALTER MICROFLOW
// fragment. `@position` was used as stated with nothing moved, so the new log
// was drawn 80px into the commit after it, which then connected back right to
// left; `@anchor` on the fragment was dropped — the two connectors the splice
// draws faced their neighbours whatever the script said.
func TestAlterFlowFragmentLayout_Issue3149(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	src := `mdl 1;
create module L3149;
create persistent entity L3149.Order (Name: String(200));
create microflow L3149.ACT_Order ()
begin
  $X = create L3149.Order (Name = 'a');
  commit $X;
  log info node 'Orders' 'end';
end;
create microflow L3149.ACT_Anchor ()
begin
  $X = create L3149.Order (Name = 'a');
  commit $X;
end;
alter microflow L3149.ACT_Order {
  insert after $X begin
    @position(600, 200)
    log info node 'Orders' 'saved';
  end;
};
alter microflow L3149.ACT_Anchor {
  insert after $X begin
    @anchor(from: bottom, to: top)
    log info node 'Orders' 'anchored';
  end;
};`
	if err := afRun(t, exec, src); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}

	// The placed log stays at 600; the commit after it is moved clear of it,
	// so it is no longer drawn at the 520 it had.
	order := describeOut(t, exec, "describe microflow L3149.ACT_Order")
	if !strings.Contains(order, "@position(600, 200)\n") {
		t.Fatalf("the stated position was not kept:\n%s", order)
	}
	if strings.Contains(order, "@position(520, 200)\n  commit") {
		t.Errorf("the commit was left where the placed log is drawn over it:\n%s", order)
	}
	if strings.Contains(order, "@anchor(from: left)") {
		t.Errorf("the flow from the placed log runs back right to left:\n%s", order)
	}
	// What follows the log is all to its right.
	re := regexp.MustCompile(`@position\((\d+), 200\)\n\s*return`)
	if m := re.FindStringSubmatch(order); m != nil {
		if x, _ := strconv.Atoi(m[1]); x <= 600 {
			t.Errorf("the end event at x=%d is not past the placed log:\n%s", x, order)
		}
	}

	anchor := describeOut(t, exec, "describe microflow L3149.ACT_Anchor")
	if !strings.Contains(anchor, "@anchor(from: bottom, to: top)\n") {
		t.Errorf("the fragment's @anchor was dropped:\n%s", anchor)
	}
}

// A placed fragment drawn over the activity it follows is refused rather than
// written on top of it: nothing past that activity can move to clear it.
func TestAlterFlowPlacedFragmentOverItsPredecessorIsRefused_Issue3149(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	src := `mdl 1;
create module P3149;
create persistent entity P3149.Order (Name: String(200));
create microflow P3149.ACT ()
begin
  @position(300, 200)
  $X = create P3149.Order (Name = 'a');
  commit $X;
end;`
	if err := afRun(t, exec, src); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}
	err := afRun(t, exec, `alter microflow P3149.ACT {
  insert after $X begin
    @position(300, 200)
    log info node 'Orders' 'on top';
  end;
};`)
	if err == nil || !strings.Contains(err.Error(), "drawn over") {
		t.Fatalf("want a refusal naming the overlap, got %v\n%s", err, describeOut(t, exec, "describe microflow P3149.ACT"))
	}
}
