// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// check-gap sweep 6 (found measuring f135): `home nanoflow` on a web profile
// passed check -p, and exec refused it ("a web profile's home is a page or a
// microflow") in checkProfileClauses. check now asks the same function.
func TestCheckExecAgree_WebProfileNanoflowHome(t *testing.T) {
	const head = "mdl 1;\ncreate module NP;\n"
	t.Run("nanoflow home on Responsive", func(t *testing.T) {
		exec, _, dir := openPedAppCopy(t)
		assertAgree(t, exec, dir, head+"create nanoflow NP.Home () begin end;\n"+
			"create or modify navigation Responsive home nanoflow NP.Home;\n", "a web profile's home is a page or a microflow")
	})
	t.Run("control: microflow home on Responsive", func(t *testing.T) {
		exec, _, dir := openPedAppCopy(t)
		assertAgree(t, exec, dir, head+"create microflow NP.Home () begin log info node 'x' 'y'; end;\n"+
			"create or modify navigation Responsive home microflow NP.Home;\n", "")
	})
}
