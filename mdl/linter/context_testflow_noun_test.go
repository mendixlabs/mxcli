// SPDX-License-Identifier: Apache-2.0

package linter

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// A testflow shares microflows() with the other flow flavours
// (ako/mxcli#3225), so a finding on one must not call it a microflow.
func TestDocumentNounNamesATestflow(t *testing.T) {
	m := Microflow{MicroflowType: catalog.MicroflowTypeTestflow}
	if got := m.DocumentNoun(); got != "testflow" {
		t.Errorf("DocumentNoun() = %q, want testflow", got)
	}
	if got := m.DocumentNounTitle(); got != "Testflow" {
		t.Errorf("DocumentNounTitle() = %q, want Testflow", got)
	}
}
