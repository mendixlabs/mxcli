// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"
)

// validateFlowAuthenticationRefs reports a `get authentication data`, or a
// `send email ( Authentication: … )`, whose document is neither in the project
// nor created by the script. exec writes the name as given, and mx check 11.18
// reports CE1613 "The selected authentication (Beta) '…' no longer exists." at
// either activity (ako/mxcli#3230, both measured in ako/TestApp).
//
// A module the script creates, renames or fills opaquely cannot be judged from
// the statements, and neither can a project whose documents cannot be listed.
func validateFlowAuthenticationRefs(ctx *ExecContext, sc *scriptContext, refs []mappingRef) []string {
	if len(refs) == 0 {
		return nil
	}
	if _, err := ctx.Backend.ListAuthentications(); err != nil {
		return nil
	}
	var errors []string
	for _, ref := range refs {
		qn := ref.name
		module, name, ok := strings.Cut(qn, ".")
		if !ok {
			continue
		}
		if sc != nil && (sc.authentications[strings.ToLower(qn)] || sc.opaqueScript ||
			sc.modules[module] || sc.renamedModules[module] || sc.opaqueModules[module]) {
			continue
		}
		if findAuthentication(ctx, module, name) != nil {
			continue
		}
		errors = append(errors, fmt.Sprintf(
			"authentication not found: %s (referenced by %s; mxbuild CE1613 "+
				"\"The selected authentication (Beta) '%s' no longer exists\")", qn, ref.site, qn))
	}
	return errors
}
