// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3172: `create or modify translations` was keyed on the source text
// across a whole module, so translating the new text on one page rewrote every
// other use of the same text — 35 texts on 3 untouched pages in one run.
// `in Module.Document` scopes the run to that one document.
func TestTranslations_DocumentScope(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	setup := `mdl 1;
create page MyFirstModule.Tr3172_A (Title: 'Tr A', Layout: Atlas_Core.Atlas_Default) { dynamictext txtA (Content: 'Aantal3172') };
create page MyFirstModule.Tr3172_B (Title: 'Tr B', Layout: Atlas_Core.Atlas_Default) { dynamictext txtB (Content: 'Aantal3172') };`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	ctx := exec.newExecContext(context.Background())
	unitOf := func(name string) model.ID {
		t.Helper()
		u, err := ctx.Backend.FindDocumentUnit("MyFirstModule", name)
		if err != nil || u == nil {
			t.Fatalf("%s: %v", name, err)
		}
		return u.ID
	}
	a, b := unitOf("Tr3172_A"), unitOf("Tr3172_B")
	raw := func(id model.ID) string {
		t.Helper()
		bs, err := ctx.Backend.GetRawUnitBytes(id)
		if err != nil {
			t.Fatal(err)
		}
		return string(bs)
	}
	beforeA, beforeB := raw(a), raw(b)

	out.Reset()
	if err := afRun(t, exec, "mdl 1;\ncreate or modify translations in MyFirstModule.Tr3172_A for de_DE ('Aantal3172' as 'Anzahl3172');"); err != nil {
		t.Fatalf("document-scoped translations refused: %v\n%s", err, out.String())
	}
	if raw(a) == beforeA || !strings.Contains(raw(a), "Anzahl3172") {
		t.Errorf("the named page did not get the translation:\n%s", out.String())
	}
	if raw(b) != beforeB {
		t.Errorf("the other page using the same text was rewritten too:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "across 1 document(s)") {
		t.Errorf("want one document written, got:\n%s", out.String())
	}

	// describe takes the same scope.
	out.Reset()
	if err := afRun(t, exec, "describe translations in MyFirstModule.Tr3172_B for de_DE;"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "'Aantal3172' as ''") {
		t.Errorf("describe in the other page should show the text untranslated:\n%s", out.String())
	}

	// A document that does not exist is refused, not taken as the module.
	if err := afRun(t, exec, "mdl 1;\ncreate or modify translations in MyFirstModule.NoSuchPage3172 for de_DE ('x' as 'y');"); err == nil {
		t.Error("an unknown document must be refused")
	}
}
