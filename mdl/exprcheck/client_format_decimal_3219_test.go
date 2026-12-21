// SPDX-License-Identifier: Apache-2.0

package exprcheck

import "testing"

// ako/mxcli#3219 (upstream mendixlabs/mxcli#2234): in a client expression — a
// page or a nanoflow — formatDecimal takes only the value and formats it by the
// user's locale, and parseDecimal takes the value and an optional default, no
// format. The microflow signatures (a format and a language tag) are CE0117
// there. Every row measured with mx check on 11.18.0: a dynamic text's template
// parameter, and a nanoflow `declare`, against a microflow as the control.
func TestClientBuiltinArity_Issue3219(t *testing.T) {
	cases := []struct {
		name   string
		src    string
		client bool
		want   string // hint code, or "" for none
	}{
		// Client: refused.
		{"client formatDecimal with format", "formatDecimal(1.5, '#,##0.00')", true, "E006"},
		{"client formatDecimal with format and tag", "formatDecimal(1.5, '#,##0.00', 'en_US')", true, "E006"},
		{"client parseDecimal with format", "parseDecimal('1', '#.##')", true, "E005"},
		{"client parseDecimal with format and default", "parseDecimal('1', '#.##', 0.5)", true, "E006"},
		// Client: builds.
		{"client formatDecimal value only", "formatDecimal(1.5)", true, ""},
		{"client parseDecimal value only", "parseDecimal('1')", true, ""},
		{"client parseDecimal with default", "parseDecimal('1', 0.5)", true, ""},
		// Microflow controls: the format is required there (mendixlabs/mxcli#1515).
		{"microflow formatDecimal with format", "formatDecimal(1.5, '#,##0.00')", false, ""},
		{"microflow formatDecimal value only", "formatDecimal(1.5)", false, "E006"},
		{"microflow parseDecimal with format", "parseDecimal('1', '#.##')", false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var hs []Hint
			if c.client {
				hs = BuiltinClientCallHints(c.src, nil)
			} else {
				hs = BuiltinCallHints(c.src, nil)
			}
			got := ""
			if len(hs) > 0 {
				got = hs[0].Code
			}
			if got != c.want || len(hs) > 1 {
				t.Fatalf("hints = %+v, want %q", hs, c.want)
			}
		})
	}
}
