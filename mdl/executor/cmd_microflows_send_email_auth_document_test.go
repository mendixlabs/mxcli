// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// ako/mxcli#3230: `Authentication: Module.Doc` authenticates the mail with an
// authentication document (Microflows$AuthenticationDocumentConfig, the shape
// Studio Pro 11.18 saved in ako/TestApp AuthDoc.SendMail). It builds the
// action and describe gives it back, so describe -> exec keeps the activity
// instead of the "-- Unsupported action" it was.
func TestSendEmail_AuthenticationDocumentRoundTrip(t *testing.T) {
	const stmt = `send email (
    From: 'abc@def.com',
    To: 'someone@example.com',
    Subject: 'subject',
    Host: 'smtp.example.com',
    Port: 25,
    Authentication: AuthDoc.AuthExample1,
  );`
	header := "create microflow AuthDoc.SendMail ()\nbegin\n"
	described, oc := describeFold(t, header+"  "+stmt+"\nend;")
	a := sendEmailActionOf(t, oc)
	if a.AuthenticationDocument != "AuthDoc.AuthExample1" || a.UseAuthentication {
		t.Errorf("built AuthenticationDocument %q, UseAuthentication %v", a.AuthenticationDocument, a.UseAuthentication)
	}
	if !strings.Contains(described, "Authentication: AuthDoc.AuthExample1,") {
		t.Errorf("describe lost the document:\n%s", described)
	}
	again, _ := describeFold(t, header+described+"\nend;")
	if again != described {
		t.Errorf("describe is not a fixed point\nfirst:\n%s\n\nsecond:\n%s", described, again)
	}
}

// Naming a document is 11.18+, where the document type exists; the rest of
// send email stays at its 11.13 floor.
func TestSendEmail_AuthenticationDocumentIsGatedOn1118(t *testing.T) {
	at := func(major, minor int) *ExecContext {
		ctx, _ := newMockCtx(t, withBackend(&mock.MockBackend{
			IsConnectedFunc: func() bool { return true },
			ProjectVersionFunc: func() *types.ProjectVersion {
				return &types.ProjectVersion{MajorVersion: major, MinorVersion: minor}
			},
		}))
		return ctx
	}
	const base = "create microflow M.SUB_Send () begin\n  send email (From: 'a@x.com', To: 'b@x.com', Host: 'h', Port: 25%s);\nend;"
	withDoc := parseMicroflowStmt(t, strings.Replace(base, "%s", ", Authentication: M.SmtpAuth", 1))
	if _, err := buildMicroflowFromStmt(at(11, 17), withDoc, buildFlowOpts{}); err == nil || !strings.Contains(err.Error(), "11.18") {
		t.Errorf("11.17 with a document: err = %v, want the 11.18 refusal", err)
	}
	if _, err := buildMicroflowFromStmt(at(11, 18), withDoc, buildFlowOpts{}); err != nil && strings.Contains(err.Error(), "11.18") {
		t.Errorf("11.18 with a document refused: %v", err)
	}
	// CONTROL: without a document 11.17 is fine.
	plain := parseMicroflowStmt(t, strings.Replace(base, "%s", "", 1))
	if _, err := buildMicroflowFromStmt(at(11, 17), plain, buildFlowOpts{}); err != nil && strings.Contains(err.Error(), "11.18") {
		t.Errorf("11.17 without a document refused: %v", err)
	}
}

// A document that does not exist is reported by check --references, as for
// get authentication data.
func TestSendEmail_UnknownAuthenticationDocument(t *testing.T) {
	ctx, _, _, _ := authCtxOut(t, storedBasic())
	errs := func(doc string) string {
		body := parsedFlowBody(t, "create microflow AuthDoc.MF () begin\n  send email (From: 'a@x.com', To: 'b@x.com', Host: 'h', Port: 25, Authentication: "+doc+");\nend;")
		return strings.Join(validateFlowBodyReferences(ctx, body, newScriptContext()), "\n")
	}
	if got := errs("AuthDoc.Nope"); !strings.Contains(got, "authentication not found: AuthDoc.Nope (referenced by send email") {
		t.Errorf("unknown document: got %q", got)
	}
	if got := errs("AuthDoc.AuthExample1"); got != "" {
		t.Errorf("stored document reported: %s", got)
	}
}
