// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/scriptdiff"
)

// ako/mxcli#2757: with --format json, a script diff refuses for a statement
// outside the scratch copy still gets a JSON report; any other error does not.
func TestDiffRefusedReport(t *testing.T) {
	refusal := fmt.Errorf("run: %w", &scriptdiff.OutsideError{})
	rep, ok := diffRefusedReport(refusal)
	if !ok || rep == nil {
		t.Fatalf("an OutsideError (wrapped) is not reported as a refusal")
	}
	if _, ok := diffRefusedReport(errors.New("copy the project: disk full")); ok {
		t.Error("an ordinary error was reported as a refusal")
	}
	if _, ok := diffRefusedReport(nil); ok {
		t.Error("no error was reported as a refusal")
	}
}
