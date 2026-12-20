// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

const sendEmailHeader = "create microflow M.SUB_Send ($Msg: M.Msg, $Doc: M.Doc) returns Boolean\nbegin\n"

// The full statement, every setting at a non-default value, in the order
// describe prints them — so the statement is also the expected description.
const sendEmailFull = `send email (
    From: $Msg/Sender,
    To: $Msg/Recipient,
    Cc: 'cc@example.com',
    Bcc: 'bcc@example.com',
    Subject: 'Order {1} for {2}' with ({1} = $Msg/Number, {2} = $Msg/Name),
    Body: template 'Hello {1}' with ({1} = $Msg/Name),
    HtmlBody: template '<p>Hello</p>',
    Headers: ('X-Correlation-Id': 'abc-123', 'X-Priority': '1'),
    Attachment: $Doc,
    Host: @M.SmtpHost,
    Port: @M.SmtpPort,
    SecurityType: ssl,
    CheckServerIdentity: true,
    ConnectionTimeout: 30000,
    Authentication: basic (Username: @M.SmtpUser, Password: @M.SmtpPassword),
  );`

func sendEmailActionOf(t *testing.T, oc *microflows.MicroflowObjectCollection) *microflows.SendEmailAction {
	t.Helper()
	for _, obj := range oc.Objects {
		if aa, ok := obj.(*microflows.ActionActivity); ok {
			if a, ok := aa.Action.(*microflows.SendEmailAction); ok {
				return a
			}
		}
	}
	t.Fatal("no SendEmailAction in the built flow")
	return nil
}

// mendixlabs/mxcli#1315: `send email ( … )` builds a SendEmailAction holding exactly
// what the statement says, and describe gives the statement back — a fixed
// point, so describe → exec keeps the activity.
func TestSendEmail_BuildsAndDescribesRoundTrip(t *testing.T) {
	described, oc := describeFold(t, sendEmailHeader+"  "+sendEmailFull+"\n  return true;\nend;")
	a := sendEmailActionOf(t, oc)

	want := &microflows.SendEmailAction{
		BaseElement:         a.BaseElement,
		ErrorHandlingType:   microflows.ErrorHandlingTypeRollback,
		From:                "$Msg/Sender",
		Host:                "@M.SmtpHost",
		Port:                "@M.SmtpPort",
		SecurityType:        microflows.EmailSecuritySSL,
		CheckServerIdentity: true,
		ConnectionTimeout:   30000,
		UseAuthentication:   true,
		Username:            "@M.SmtpUser",
		Password:            "@M.SmtpPassword",
		To:                  "$Msg/Recipient",
		Cc:                  "'cc@example.com'",
		Bcc:                 "'bcc@example.com'",
		Subject:             microflows.EmailTemplate{Text: "Order {1} for {2}", Parameters: []string{"$Msg/Number", "$Msg/Name"}},
		BodyPlainText:       microflows.EmailTemplate{Text: "Hello {1}", Parameters: []string{"$Msg/Name"}},
		BodyHTML:            microflows.EmailTemplate{Text: "<p>Hello</p>"},
		CustomHeaders: []microflows.EmailCustomHeader{
			{Name: "X-Correlation-Id", Value: "abc-123"},
			{Name: "X-Priority", Value: "1"},
		},
		Attachment: "Doc",
	}
	if got, w := fmtAction(a), fmtAction(want); got != w {
		t.Errorf("built action differs\n got  %s\n want %s", got, w)
	}

	if !strings.Contains(described, sendEmailFull) {
		t.Errorf("describe did not give the statement back\n got:\n%s\n want to contain:\n%s", described, sendEmailFull)
	}
	again, _ := describeFold(t, sendEmailHeader+described+"\nend;")
	if again != described {
		t.Errorf("describe is not a fixed point\nfirst:\n%s\n\nsecond:\n%s", described, again)
	}
}

// Defaults are omitted from describe (R12) and the minimal statement builds
// the platform defaults: TLS, 20000 ms, no server-identity check, no auth.
func TestSendEmail_MinimalStatementUsesPlatformDefaults(t *testing.T) {
	minimal := "send email (\n    From: 'a@example.com',\n    To: 'b@example.com',\n    Subject: 'Hi',\n    Host: 'smtp.example.com',\n    Port: 25,\n  );"
	described, oc := describeFold(t, sendEmailHeader+"  "+minimal+"\n  return true;\nend;")
	a := sendEmailActionOf(t, oc)
	if a.SecurityType != microflows.EmailSecurityTLS || a.ConnectionTimeout != 20000 || a.CheckServerIdentity || a.UseAuthentication {
		t.Errorf("defaults: security %q timeout %d identity %v auth %v; want TLS 20000 false false",
			a.SecurityType, a.ConnectionTimeout, a.CheckServerIdentity, a.UseAuthentication)
	}
	if !strings.Contains(described, minimal) {
		t.Errorf("describe printed a default\n got:\n%s\n want to contain:\n%s", described, minimal)
	}
}

// A subject that is an expression rather than a template is stored the way
// Studio Pro would hold it: '{1}' with the expression as the parameter — the
// rule `log` applies to its message. Measured on mxbuild 11.15.0-rc.4: clean.
func TestSendEmail_ExpressionSubjectBecomesOneParameterTemplate(t *testing.T) {
	src := "  send email (From: 'a@x.com', To: 'b@x.com', Subject: $Msg/Subject, Host: 'h', Port: 25);\n  return true;"
	_, oc := describeFold(t, sendEmailHeader+src+"\nend;")
	a := sendEmailActionOf(t, oc)
	if a.Subject.Text != "{1}" || len(a.Subject.Parameters) != 1 || a.Subject.Parameters[0] != "$Msg/Subject" {
		t.Errorf("Subject = %+v, want {Text:{1} Parameters:[$Msg/Subject]}", a.Subject)
	}
}

// The custom error handler is wired as on any other activity: without it the
// activity stores CustomWithoutRollback with no error flow (CE0011).
func TestSendEmail_CustomErrorHandler(t *testing.T) {
	src := `  send email (From: 'a@x.com', To: 'b@x.com', Subject: 'Hi', Host: 'h', Port: 25)
    on error without rollback begin
      log error node 'Mail' 'failed';
      return false;
    end error;
  return true;`
	described, oc := describeFold(t, sendEmailHeader+src+"\nend;")
	if a := sendEmailActionOf(t, oc); a.ErrorHandlingType != microflows.ErrorHandlingTypeCustomWithoutRollback {
		t.Errorf("ErrorHandlingType = %q, want CustomWithoutRollback", a.ErrorHandlingType)
	}
	errorFlows := 0
	for _, f := range oc.Flows {
		if f.IsErrorHandler {
			errorFlows++
		}
	}
	if errorFlows != 1 {
		t.Errorf("got %d error-handler flows, want 1", errorFlows)
	}
	if !strings.Contains(described, "on error without rollback begin") || !strings.Contains(described, "log error node 'Mail' 'failed';") {
		t.Errorf("describe lost the error handler:\n%s", described)
	}
}

// sendEmailViolations validates a statement with settings appended to a
// minimal valid list and returns the MDL-EMAIL rules it trips.
func sendEmailViolations(t *testing.T, settings string) map[string]string {
	t.Helper()
	prog, errs := visitor.Build("create microflow M.SUB_Send () begin\n  send email (From: 'a@x.com', To: 'b@x.com', Host: 'h', Port: 25, " +
		settings + ");\nend;")
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	out := map[string]string{}
	for _, v := range ValidateMicroflow(prog.Statements[0].(*ast.CreateMicroflowStmt)) {
		if strings.HasPrefix(v.RuleID, "MDL-EMAIL") {
			out[v.RuleID] = v.Severity.String()
		}
	}
	return out
}

func TestSendEmail_CheckRules(t *testing.T) {
	for _, tc := range []struct {
		settings string
		want     map[string]string
	}{
		{"Subject: 'Hi'", map[string]string{}},
		{"SecurityType: ssl, CheckServerIdentity: true", map[string]string{}},
		{"SecurityType: none", map[string]string{}},
		{"Headers: ('X-Correlation-Id': 'abc')", map[string]string{}},
		// MDL-EMAIL02: a warning, because mxbuild accepts it. Only without
		// security: from 11.18 the check applies to tls (STARTTLS) as well as
		// ssl, and is on by default there (ako/mxcli#3223).
		{"SecurityType: none, CheckServerIdentity: true", map[string]string{"MDL-EMAIL02": "warning"}},
		{"SecurityType: none, CheckServerIdentity: false", map[string]string{}},
		{"SecurityType: tls, CheckServerIdentity: true", map[string]string{}},
		{"CheckServerIdentity: true", map[string]string{}},
		// MDL-EMAIL03: Studio Pro's header rules, also accepted by mxbuild.
		{"Headers: ('Bad Name!': 'v')", map[string]string{"MDL-EMAIL03": "warning"}},
		{"Headers: ('X-Empty': '')", map[string]string{"MDL-EMAIL03": "warning"}},
	} {
		t.Run(tc.settings, func(t *testing.T) {
			got := sendEmailViolations(t, tc.settings)
			if fmtMap(got) != fmtMap(tc.want) {
				t.Errorf("violations = %v, want %v", got, tc.want)
			}
		})
	}
}

// The activity is server-side SMTP: a nanoflow cannot contain it.
func TestSendEmail_RefusedInNanoflow(t *testing.T) {
	errs := validateNanoflowBody([]ast.MicroflowStatement{&ast.SendEmailStmt{}})
	if len(errs) == 0 || !strings.Contains(errs[0], "SEND EMAIL") {
		t.Fatalf("validateNanoflowBody = %v, want a SEND EMAIL refusal", errs)
	}
}

// 11.13.0 is the floor: the 11.12 EmailMessage still carries the expression
// Subject/MessageBody* that 11.13 deleted, and 10.x has no such activity.
func TestSendEmail_VersionGate(t *testing.T) {
	at := func(major, minor int) *ExecContext {
		ctx, _ := newMockCtx(t, withBackend(&mock.MockBackend{
			IsConnectedFunc: func() bool { return true },
			ProjectVersionFunc: func() *types.ProjectVersion {
				return &types.ProjectVersion{MajorVersion: major, MinorVersion: minor}
			},
		}))
		return ctx
	}
	stmt := parseMicroflowStmt(t, "create microflow M.SUB_Send () begin\n  send email (From: 'a@x.com', To: 'b@x.com', Host: 'h', Port: 25);\nend;")

	for _, v := range [][2]int{{10, 24}, {11, 12}} {
		_, err := buildMicroflowFromStmt(at(v[0], v[1]), stmt, buildFlowOpts{})
		if err == nil || !strings.Contains(err.Error(), "send email") || !strings.Contains(err.Error(), "11.13") {
			t.Errorf("%d.%d: err = %v, want the send email version refusal naming 11.13", v[0], v[1], err)
		}
	}
	if _, err := buildMicroflowFromStmt(at(11, 13), stmt, buildFlowOpts{}); err != nil && strings.Contains(err.Error(), "send email") {
		t.Errorf("11.13 satisfies the minimum; got: %v", err)
	}
}

func parseMicroflowStmt(t *testing.T, src string) *ast.CreateMicroflowStmt {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	return prog.Statements[0].(*ast.CreateMicroflowStmt)
}

func fmtAction(a *microflows.SendEmailAction) string {
	c := *a
	c.BaseElement = model.BaseElement{}
	return fmt.Sprintf("%+v", c)
}

func fmtMap(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		keys = append(keys, k+"="+v)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

// ako/mxcli#3223: Mendix 11.18 turns Check server identity on for new Send
// email actions over STARTTLS (MDL `tls`) and SSL, and the upgrade turns it on
// for existing ones (11.18.0 release notes; ako/TestApp's converted
// Email.EmailMF stores true with TLS). Below 11.18 the option is SSL-only and
// off by default. An unstated CheckServerIdentity follows that default, and
// describe omits exactly the default, so describe → exec is a fixed point on
// both sides of 11.18.
func TestSendEmail_CheckServerIdentityDefaultFollowsVersion(t *testing.T) {
	at := func(major, minor int) *ExecContext {
		ctx, _ := newMockCtx(t, withBackend(&mock.MockBackend{
			IsConnectedFunc: func() bool { return true },
			ProjectVersionFunc: func() *types.ProjectVersion {
				return &types.ProjectVersion{MajorVersion: major, MinorVersion: minor}
			},
		}))
		return ctx
	}
	build := func(ctx *ExecContext, settings string) (*microflows.SendEmailAction, string) {
		t.Helper()
		stmt := parseMicroflowStmt(t, "create microflow M.SUB_Send () begin\n  send email (From: 'a@x.com', To: 'b@x.com', Host: 'h', Port: 25"+settings+");\nend;")
		bf, err := buildMicroflowFromStmt(ctx, stmt, buildFlowOpts{})
		if err != nil {
			t.Fatalf("build %q: %v", settings, err)
		}
		a := sendEmailActionOf(t, bf.Microflow.ObjectCollection)
		return a, strings.Join(formatMicroflowActivities(ctx, bf.Microflow, nil, nil), "\n")
	}
	for _, tc := range []struct {
		major, minor int
		settings     string
		want         bool
		described    string // "" = describe omits the key
	}{
		{11, 17, "", false, ""},
		{11, 17, ", SecurityType: ssl", false, ""},
		{11, 17, ", SecurityType: ssl, CheckServerIdentity: true", true, "CheckServerIdentity: true"},
		{11, 18, "", true, ""},
		{11, 18, ", SecurityType: ssl", true, ""},
		{11, 18, ", SecurityType: none", false, ""},
		{11, 18, ", CheckServerIdentity: false", false, "CheckServerIdentity: false"},
		{11, 18, ", SecurityType: ssl, CheckServerIdentity: false", false, "CheckServerIdentity: false"},
		{11, 18, ", CheckServerIdentity: true", true, ""},
		{12, 0, "", true, ""},
	} {
		t.Run(fmt.Sprintf("%d.%d%s", tc.major, tc.minor, tc.settings), func(t *testing.T) {
			ctx := at(tc.major, tc.minor)
			a, described := build(ctx, tc.settings)
			if a.CheckServerIdentity != tc.want {
				t.Errorf("CheckServerIdentity = %v, want %v", a.CheckServerIdentity, tc.want)
			}
			has := strings.Contains(described, "CheckServerIdentity")
			if tc.described == "" && has {
				t.Errorf("describe printed the version's default:\n%s", described)
			}
			if tc.described != "" && !strings.Contains(described, tc.described) {
				t.Errorf("describe lost the non-default setting %q:\n%s", tc.described, described)
			}
		})
	}
}
