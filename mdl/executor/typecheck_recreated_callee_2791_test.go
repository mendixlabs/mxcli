// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#2791 (upstream mendixlabs/mxcli#2040): the stored callee returns
// Boolean; the script drops it and recreates it returning String, and a caller
// in the same script passes the result on to a String parameter. check typed
// the call result from the STORED signature and reported E009 "the argument
// passed to it is a Boolean", so exec refused a script that builds. The
// script's own create replaced the stored parameters (#2096) but not the
// stored return type.

const recreatedCaller = `
CREATE MICROFLOW MyFirstModule.Caller2791 ()
BEGIN
  $E = CALL MICROFLOW MyFirstModule.Host2791(Text = 'a');
  $T = CALL MICROFLOW MyFirstModule.Host2791(Text = $E);
END;
`

func e009(vs []linter.Violation) []string {
	var out []string
	for _, v := range vs {
		if v.RuleID == "E009" {
			out = append(out, v.Message)
		}
	}
	return out
}

func TestTypeCheckRecreatedCalleeReturn_Issue2791(t *testing.T) {
	for name, recreate := range map[string]string{
		"drop and create": `DROP MICROFLOW MyFirstModule.Host2791;
CREATE MICROFLOW MyFirstModule.Host2791 ($Text: String) RETURNS String BEGIN RETURN $Text; END;`,
		"create or modify": `CREATE OR MODIFY MICROFLOW MyFirstModule.Host2791 ($Text: String) RETURNS String BEGIN RETURN $Text; END;`,
	} {
		t.Run(name, func(t *testing.T) {
			exec := typeCheckFixture(t)
			run(t, exec, `CREATE MICROFLOW MyFirstModule.Host2791 ($Text: String) RETURNS Boolean BEGIN RETURN true; END;`)
			if got := e009(typeCheck(t, exec, recreate+recreatedCaller)); len(got) != 0 {
				t.Errorf("the script's own return type must win, got E009: %s", strings.Join(got, "; "))
			}
		})
	}
}

// CONTROL: without the recreate, the stored Boolean return is passed to a
// String parameter, which is the mistake E009 exists for.
func TestTypeCheckRecreatedCalleeReturn_Control_Issue2791(t *testing.T) {
	exec := typeCheckFixture(t)
	run(t, exec, `CREATE MICROFLOW MyFirstModule.Host2791 ($Text: String) RETURNS Boolean BEGIN RETURN true; END;`)
	if got := e009(typeCheck(t, exec, recreatedCaller)); len(got) == 0 {
		t.Error("a stored Boolean result passed to a String parameter must still be E009")
	}
}
