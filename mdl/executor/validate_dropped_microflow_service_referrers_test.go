// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Dropping a microflow that only a scheduled event, a project setting or a
// published service names. #2915 taught MDL108 the flows, pages, entities and
// navigation that use a document, and left these out: measured on MxBuild
// 11.17.0, one project per case, `check --references` passed each drop, exec
// applied it, and `mx check` then reported CE1613 at the user:
//
//	scheduled event Kern.Nightly runs it            at Scheduled event 'Kern.Nightly'
//	AfterStartupMicroflow / BeforeShutdownMicroflow at Runtime settings
//	a published REST operation runs it              at Operation GET /items
//	a published REST service authenticates with it  at Published REST service
//	a published OData read/auth/action flow         at Published entity / service / microflow
//	a business event service handles with it        at Business Events Service
//	drop microflow nothing uses (control)           clean
func TestCheckDroppedMicroflowServiceReferrers(t *testing.T) {
	edges := [][4]string{
		{"SCHEDULED_EVENT", "Kern.Nightly", "Kern.SE_Run", "schedule"},
		{"PROJECT_SETTINGS", "AfterStartupMicroflow", "Kern.ASU_Start", "settings"},
		{"PROJECT_SETTINGS", "BeforeShutdownMicroflow", "Kern.BSD_Stop", "settings"},
		{"PUBLISHED_REST_OPERATION", "Kern.Api items Get", "Kern.PRS_List", "publish"},
		{"PUBLISHED_REST_SERVICE", "Kern.Api", "Kern.Auth", "publish"},
		{"PUBLISHED_ODATA_SERVICE", "Kern.OData", "Kern.Read_Rows", "publish"},
		{"BUSINESS_EVENT_SERVICE", "Kern.Events", "Kern.OnChanged", "event"},
		// A page drop never had these users; they must not leak into it.
		{"SCHEDULED_EVENT", "Kern.Odd", "Kern.SomePage", "schedule"},
	}
	cases := []struct {
		name, script string
		want         []string // sources the violation names; nil = none
	}{
		{"scheduled event", `drop microflow Kern.SE_Run;`, []string{"scheduled event Kern.Nightly"}},
		{"after-startup setting", `drop microflow Kern.ASU_Start;`, []string{"project settings AfterStartupMicroflow"}},
		{"before-shutdown setting", `drop microflow Kern.BSD_Stop;`, []string{"project settings BeforeShutdownMicroflow"}},
		{"published REST operation", `drop microflow Kern.PRS_List;`, []string{"published rest operation Kern.Api items Get"}},
		{"published REST auth microflow", `drop microflow Kern.Auth;`, []string{"published rest service Kern.Api"}},
		{"published OData service", `drop microflow Kern.Read_Rows;`, []string{"published odata service Kern.OData"}},
		{"business event handler", `drop microflow Kern.OnChanged;`, []string{"business event service Kern.Events"}},

		{"scheduled event repointed first (control)",
			"create microflow Kern.SE_New () begin end;\n" +
				"create or modify scheduled event Kern.Nightly (Microflow: Kern.SE_New, Repeat: Daily, HourOfDay: 4, MinuteOfHour: 0, TimeZone: Server, Enabled: true);\n" +
				"drop microflow Kern.SE_Run;", nil},
		{"scheduled event repointed after the drop (control)",
			"drop microflow Kern.SE_Run;\n" +
				"create or modify scheduled event Kern.Nightly (Microflow: Kern.SE_New, Repeat: Daily, HourOfDay: 4, MinuteOfHour: 0, TimeZone: Server, Enabled: true);", nil},
		{"scheduled event dropped too (control)",
			"drop scheduled event Kern.Nightly;\ndrop microflow Kern.SE_Run;", nil},
		{"another scheduled event rewritten does not excuse this one",
			"drop scheduled event Kern.Other;\ndrop microflow Kern.SE_Run;", []string{"scheduled event Kern.Nightly"}},
		{"after-startup repointed (control)",
			"alter settings runtime (AfterStartupMicroflow: 'Kern.ASU_New');\ndrop microflow Kern.ASU_Start;", nil},
		{"the other setting repointed does not excuse this one",
			"alter settings runtime (BeforeShutdownMicroflow: '');\ndrop microflow Kern.ASU_Start;",
			[]string{"project settings AfterStartupMicroflow"}},
		{"REST service altered (control)",
			"alter published rest service Kern.Api drop resource 'items';\ndrop microflow Kern.PRS_List;", nil},
		{"REST service dropped (control)",
			"drop published rest service Kern.Api;\ndrop microflow Kern.PRS_List;", nil},
		{"OData service dropped (control)",
			"drop odata service Kern.OData;\ndrop microflow Kern.Read_Rows;", nil},
		{"business event service dropped (control)",
			"drop business event service Kern.Events;\ndrop microflow Kern.OnChanged;", nil},
		{"microflow nothing uses (control)", `drop microflow Kern.Unused;`, nil},
		{"a page drop ignores these sources (control)", `drop page Kern.SomePage;`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := droppedRefsCtx(t, edges...)
			got := CheckDroppedMemberReferences(ctx, mustBuild(t, "mdl 1;\n"+c.script))
			if len(c.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("want none, got %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want one violation, got %+v", got)
			}
			v := got[0]
			if v.RuleID != droppedMemberRefRule || !strings.Contains(v.Message, "CE1613") {
				t.Errorf("rule %s, message %s", v.RuleID, v.Message)
			}
			for _, src := range c.want {
				if !strings.Contains(v.Message, src) {
					t.Errorf("message does not name %q: %s", src, v.Message)
				}
			}
		})
	}
}
