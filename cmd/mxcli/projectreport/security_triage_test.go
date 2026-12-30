// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"strings"
	"testing"
)

// The triage patterns of ako/mxcli#3370 read flow bodies from the activities
// and flow_expressions tables; these helpers fill them in the shape
// `refresh catalog full` writes (measured on a copy of testdata/pedapp).

func (f *fixture) attribute(entity, name, dataType string, length int) {
	f.exec(`INSERT INTO attributes_data (Id, Name, EntityQualifiedName, ModuleName, DataType, Length) VALUES (?, ?, ?, ?, ?, ?)`,
		f.id(), name, entity, moduleOf(entity), dataType, length)
}

// activity adds one flow object and returns its id.
func (f *fixture) activity(mf, actionType, entity, retrieveSource, output, input, parentLoop string) string {
	id := f.id()
	typ := "ActionActivity"
	if actionType == "Loop" {
		typ, actionType = "LoopedActivity", ""
	}
	if actionType == "Split" {
		typ, actionType = "ExclusiveSplit", ""
	}
	f.exec(`INSERT INTO activities_data (Id, ActivityType, MicroflowQualifiedName, ModuleName, EntityRef, ActionType, RetrieveSource, OutputVariable, InputVariable, ParentLoopId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, typ, mf, moduleOf(mf), entity, actionType, retrieveSource, output, input, parentLoop)
	return id
}

func (f *fixture) expr(activityID, mf, owner, property, kind, text string) {
	f.exec(`INSERT INTO flow_expressions_data (Id, ActivityId, MicroflowQualifiedName, ModuleName, OwnerType, Property, Kind, Text)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, f.id(), activityID, mf, moduleOf(mf), owner, property, kind, text)
}

func (f *fixture) scheduledEvent(qn, mf, schedule string, enabled bool) {
	f.exec(`INSERT INTO scheduled_events_data (Id, Name, QualifiedName, ModuleName, Microflow, RepeatDescription, Enabled) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		f.id(), shortName(qn), qn, moduleOf(qn), mf, schedule, enabled)
}

func triageFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.module("Shop", "")
	f.entity("Shop.Order", "PERSISTENT", "")
	f.attribute("Shop.Order", "OrderNumber", "AutoNumber", 0)
	f.attribute("Shop.Order", "Email", "String", 200)
	f.entity("Shop.Coupon", "PERSISTENT", "")
	f.attribute("Shop.Coupon", "Code", "String", 20)
	f.entity("Shop.LoginAttempt", "PERSISTENT", "")
	f.attribute("Shop.LoginAttempt", "AttemptCount", "Integer", 0)
	f.entity("Shop.Cart", "PERSISTENT", "")
	f.entity("Shop.ConfirmRequest", "NON_PERSISTENT", "")
	f.entity("Shop.DemoRow", "PERSISTENT", "")
	f.entity("Shop.AuditRow", "PERSISTENT", "")
	f.roleMapping("Anonymous", "Shop.Guest")
	f.roleMapping("Customer", "Shop.User")

	// 1. Order lookup by number and email, no counter.
	f.microflow("Shop.ACT_FindOrder", true, "Object:Shop.Order")
	f.param("Shop.ACT_FindOrder", "Number", "Integer")
	f.param("Shop.ACT_FindOrder", "Email", "String")
	f.permission("Shop.Guest", "MICROFLOW", "Shop.ACT_FindOrder", "EXECUTE", "")
	a := f.activity("Shop.ACT_FindOrder", "RetrieveAction", "Shop.Order", "database", "Order", "", "")
	f.expr(a, "Shop.ACT_FindOrder", "Microflows$DatabaseRetrieveSource", "XpathConstraint", "xpath", "[OrderNumber = $Number and Email = $Email]")
	// Coupon lookup that counts attempts in a persistent object.
	f.microflow("Shop.ACT_RedeemCoupon", true, "Boolean")
	f.param("Shop.ACT_RedeemCoupon", "Code", "String")
	f.permission("Shop.Guest", "MICROFLOW", "Shop.ACT_RedeemCoupon", "EXECUTE", "")
	a = f.activity("Shop.ACT_RedeemCoupon", "RetrieveAction", "Shop.Coupon", "database", "Coupon", "", "")
	f.expr(a, "Shop.ACT_RedeemCoupon", "Microflows$DatabaseRetrieveSource", "XpathConstraint", "xpath", "[Code = $Code]")
	f.ref("Shop.ACT_RedeemCoupon", "MICROFLOW", "Shop.LoginAttempt", "ENTITY", "change")
	f.ref("Shop.ACT_RedeemCoupon", "MICROFLOW", "Shop.LoginAttempt.AttemptCount", "ATTRIBUTE", "member")
	// The same lookup for a logged-in user is not a guest lookup.
	f.microflow("Shop.ACT_MyOrder", true, "Object:Shop.Order")
	f.param("Shop.ACT_MyOrder", "Number", "Integer")
	f.permission("Shop.User", "MICROFLOW", "Shop.ACT_MyOrder", "EXECUTE", "")
	a = f.activity("Shop.ACT_MyOrder", "RetrieveAction", "Shop.Order", "database", "Order", "", "")
	f.expr(a, "Shop.ACT_MyOrder", "Microflows$DatabaseRetrieveSource", "XpathConstraint", "xpath", "[OrderNumber = $Number]")

	// 2. A confirm request whose Extras is stored but only Note is checked.
	f.permission("Shop.User", "ENTITY", "Shop.ConfirmRequest", "MEMBER_WRITE", "")
	f.exec(`UPDATE permissions SET MemberName = 'Shop.ConfirmRequest.Extras' WHERE AccessType = 'MEMBER_WRITE'`)
	f.permission("Shop.User", "ENTITY", "Shop.ConfirmRequest", "MEMBER_WRITE", "")
	f.exec(`UPDATE permissions SET MemberName = 'Shop.ConfirmRequest.Note' WHERE AccessType = 'MEMBER_WRITE' AND MemberName IS NULL`)
	f.microflow("Shop.ACT_Confirm", true, "")
	f.param("Shop.ACT_Confirm", "Request", "Object:Shop.ConfirmRequest")
	f.permission("Shop.User", "MICROFLOW", "Shop.ACT_Confirm", "EXECUTE", "")
	s := f.activity("Shop.ACT_Confirm", "Split", "", "", "", "", "")
	f.expr(s, "Shop.ACT_Confirm", "Microflows$ExpressionSplitCondition", "Expression", "expression", "$Request/Note != empty")
	c := f.activity("Shop.ACT_Confirm", "CreateObjectAction", "Shop.Cart", "", "Cart", "", "")
	f.expr(c, "Shop.ACT_Confirm", "Microflows$ChangeActionItem", "Value", "expression", "$Request/Extras")
	f.expr(c, "Shop.ACT_Confirm", "Microflows$ChangeActionItem", "Value", "expression", "$Request/Note")

	// 3. Unattended deletes: a scheduled reset of every DemoRow, a constrained
	// delete (not a candidate), and an after-startup loop deleting every AuditRow
	// through a sub-microflow.
	f.microflow("Shop.SE_Reset", false, "")
	f.scheduledEvent("Shop.NightlyReset", "Shop.SE_Reset", "daily at 04:00", true)
	f.activity("Shop.SE_Reset", "RetrieveAction", "Shop.DemoRow", "database", "Rows", "", "")
	f.activity("Shop.SE_Reset", "DeleteObjectAction", "Shop.DemoRow", "", "", "Rows", "")
	a = f.activity("Shop.SE_Reset", "RetrieveAction", "Shop.AuditRow", "database", "Old", "", "")
	f.expr(a, "Shop.SE_Reset", "Microflows$DatabaseRetrieveSource", "XpathConstraint", "xpath", "[Old = true]")
	f.activity("Shop.SE_Reset", "DeleteObjectAction", "Shop.AuditRow", "", "", "Old", "")
	f.microflow("Shop.ASU_Start", false, "Boolean")
	f.microflow("Shop.SUB_Purge", false, "")
	f.call("Shop.ASU_Start", "Shop.SUB_Purge")
	f.activity("Shop.SUB_Purge", "RetrieveAction", "Shop.AuditRow", "database", "All", "", "")
	loop := f.activity("Shop.SUB_Purge", "Loop", "", "", "r", "All", "")
	f.activity("Shop.SUB_Purge", "DeleteObjectAction", "Shop.AuditRow", "", "", "r", loop)
	return f
}

func collectTriageFixture(t *testing.T, settings SecuritySettings) *SecurityData {
	t.Helper()
	f := triageFixture(t)
	d, err := CollectSecurity(f.cat, SecurityInput{Settings: settings, AfterStartup: "Shop.ASU_Start"})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var guestOn = SecuritySettings{Known: true, Level: "CheckEverything", GuestAccess: true, GuestRole: "Anonymous"}

func TestTriageGuessableLookups(t *testing.T) {
	d := collectTriageFixture(t, guestOn)
	got := map[string]GuessableLookup{}
	for _, l := range d.Lookups {
		got[l.Flow] = l
	}
	if _, ok := got["Shop.ACT_MyOrder"]; ok {
		t.Error("a flow only a signed-in role may call is not a guest lookup")
	}
	order, ok := got["Shop.ACT_FindOrder"]
	if !ok {
		t.Fatalf("Shop.ACT_FindOrder not listed: %+v", d.Lookups)
	}
	if order.Entity != "Shop.Order" || len(order.Keys) != 2 {
		t.Fatalf("order lookup = %+v", order)
	}
	if k := order.Keys[0]; k.Attribute != "OrderNumber" || k.Param != "Number" || !k.Sequential {
		t.Errorf("first key = %+v, want OrderNumber from $Number, sequential (AutoNumber)", k)
	}
	if len(order.Counters) != 0 {
		t.Errorf("order lookup counters = %v, want none", order.Counters)
	}
	coupon := got["Shop.ACT_RedeemCoupon"]
	if len(coupon.Counters) != 1 || coupon.Counters[0] != "Shop.LoginAttempt.AttemptCount" {
		t.Errorf("coupon counters = %v, want the attempt counter it writes", coupon.Counters)
	}
	if k := coupon.Keys[0]; k.Sequential || k.Type != "String(20)" {
		t.Errorf("coupon key = %+v, want a String(20) that is not sequential", k)
	}

	// Without guest access no flow is anonymous.
	off := collectTriageFixture(t, SecuritySettings{Known: true, Level: "CheckEverything"})
	if len(off.Lookups) != 0 {
		t.Errorf("guest access off, yet lookups = %+v", off.Lookups)
	}
}

func TestTriageRulesCheckedOnlyOnClick(t *testing.T) {
	d := collectTriageFixture(t, guestOn)
	if len(d.SaveSide) != 1 {
		t.Fatalf("save-side candidates = %+v, want Shop.ACT_Confirm only", d.SaveSide)
	}
	c := d.SaveSide[0]
	if c.Flow != "Shop.ACT_Confirm" || c.Param != "Request" || c.Entity != "Shop.ConfirmRequest" {
		t.Errorf("candidate = %+v", c)
	}
	stored := map[string]StoredMember{}
	for _, m := range c.Stored {
		stored[m.Member] = m
	}
	if m := stored["Extras"]; m.Into != "Shop.Cart" || m.Checked {
		t.Errorf("Extras = %+v, want stored into Shop.Cart and not read by a decision", m)
	}
	if m := stored["Note"]; !m.Checked {
		t.Errorf("Note = %+v, want read by a decision", m)
	}
}

func TestTriageUnattendedDeletes(t *testing.T) {
	d := collectTriageFixture(t, guestOn)
	got := map[string]UnattendedDelete{}
	for _, u := range d.BulkDeletes {
		got[u.Entity] = u
	}
	if len(got) != 2 {
		t.Fatalf("bulk deletes = %+v, want DemoRow (scheduled) and AuditRow (after startup)", d.BulkDeletes)
	}
	if u := got["Shop.DemoRow"]; u.Flow != "Shop.SE_Reset" || u.Trigger != "scheduled event `Shop.NightlyReset`" || u.Schedule != "daily at 04:00, enabled" {
		t.Errorf("DemoRow = %+v", u)
	}
	if u := got["Shop.AuditRow"]; u.Flow != "Shop.SUB_Purge" || u.Trigger != "after startup `Shop.ASU_Start`" {
		t.Errorf("AuditRow = %+v, want the sub that deletes, reached from after startup (the constrained delete is not one)", u)
	}
}

// An item's status is read from the annotations under its key, so an accepted
// one stays accepted on the next run.
func TestTriageRenderStatuses(t *testing.T) {
	d := collectTriageFixture(t, guestOn)
	env, err := NewEnvelope("security", "Shop", "", "", d, SecurityMethod, SecurityLimits, nil)
	if err != nil {
		t.Fatal(err)
	}
	ann := &Annotations{Items: map[string]Note{
		"lookup:Shop.ACT_FindOrder:Shop.Order":   {Status: "accepted", Note: "rate limited at the proxy"},
		"bulk-delete:Shop.SE_Reset:Shop.DemoRow": {Status: "intended", Note: "demo reset"},
	}}
	doc, err := RenderSecurity(env, ann)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := RenderMarkdown(&buf, doc); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	mustContain(t, out, "Guessable lookups", "accepted: rate limited at the proxy", "intended: demo reset",
		"`save-side:Shop.ACT_Confirm`", "No counter found", "Rules checked on click", "Unattended deletes")
	if u := ann.Unused(); len(u) != 0 {
		t.Errorf("annotation keys matched nothing: %v", u)
	}
	if strings.Contains(out, "`lookup:Shop.ACT_FindOrder:Shop.Order`") {
		t.Error("an annotated item should show its status, not its bare key")
	}
}
