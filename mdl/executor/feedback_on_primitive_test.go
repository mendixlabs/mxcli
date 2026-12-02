// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// check-gap f142: `validation feedback $S/Name` with $S a String passed check
// -p, and exec wrote the feedback's attribute as the bare name `Name` — there
// is no entity to qualify it with. A stored attribute reference is
// Module.Entity.Attribute and nothing else, so MxBuild 11.16.1 could not load
// the project at all: "Validation feedback … has an invalid value ” for
// property Attribute. The text 'Name' is not a valid AttributeIdentifier."
func TestValidationFeedbackOnPrimitive(t *testing.T) {
	const head = "mdl 1;\ncreate module FB;\ncreate persistent entity FB.Item ( Name: String(100) );\n"
	cases := []struct{ name, src, want string }{
		{"string parameter", head + "create microflow FB.F ($S: String) begin validation feedback $S/Name message 'x'; end;",
			"$S is a String, not an object"},
		{"integer variable", head + "create microflow FB.F () begin declare $N Integer = 1; validation feedback $N/Name message 'x'; end;",
			"$N is an Integer, not an object"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			assertAgree(t, exec, dir, c.src, c.want)
		})
	}
	t.Run("control: an object", func(t *testing.T) {
		exec, _, dir := openPedAppCopy(t)
		assertAgree(t, exec, dir, head+"create microflow FB.F ($I: FB.Item) begin validation feedback $I/Name message 'x'; end;", "")
	})
}
