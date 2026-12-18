// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// An activity inside an `on error begin … end error` block keeps its own
// error handling. The handler-body describer printed the bare statement, so a
// rebuild from DESCRIBE stored the default Rollback on a call the author set to
// continue (ako/mxcli#3144).
func TestCollectErrorHandlerStatements_KeepsOnErrorContinue_3144(t *testing.T) {
	e := newTestExecutor()

	activityMap := map[model.ID]microflows.MicroflowObject{
		mkID("err_call"): &microflows.ActionActivity{
			BaseActivity: microflows.BaseActivity{BaseMicroflowObject: mkObj("err_call")},
			Action: &microflows.MicroflowCallAction{
				ErrorHandlingType: microflows.ErrorHandlingTypeContinue,
				MicroflowCall:     &microflows.MicroflowCall{Microflow: "MyModule.SUB_Notify"},
			},
		},
		mkID("err_end"): &microflows.EndEvent{BaseMicroflowObject: mkObj("err_end")},
	}
	flowsByOrigin := map[model.ID][]*microflows.SequenceFlow{
		mkID("err_call"): {mkFlow("err_call", "err_end")},
	}

	stmts := statementLines(e.collectErrorHandlerStatements(mkID("err_call"), activityMap, flowsByOrigin, nil, nil, nil))
	if len(stmts) == 0 {
		t.Fatal("no statements")
	}
	if !strings.Contains(stmts[0], "on error continue;") {
		t.Fatalf("handler-body call lost its error handling: %q", stmts[0])
	}
}
