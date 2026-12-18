// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// errorAttributeEntityAccessRule is CE0150: a microflow that applies entity
// access may not read an attribute of System.Error or System.SoapFault. Check
// passed `$latestError/Message` in a log message under @applyentityaccess and
// the build failed (ako/mxcli#3161). Mendix's own advice is the suggestion:
// pass the object to a microflow that does not apply entity access.
const errorAttributeEntityAccessRule = "MDL-ERRORATTR01"

// errorObjectAttributeRead matches an attribute read on the two error objects
// a microflow's error handler has: `$latestError/Message`,
// `$latestSoapFault/Code`. Passing the object itself is allowed.
var errorObjectAttributeRead = regexp.MustCompile(`\$(latestError|latestSoapFault)\s*/\s*[A-Za-z_]`)

func (v *microflowValidator) checkErrorAttributeEntityAccess(label, src string) {
	if !v.appliesEntityAccess {
		return
	}
	m := errorObjectAttributeRead.FindStringSubmatch(withoutStringLiterals(src))
	if m == nil {
		return
	}
	entity := "System.Error"
	if m[1] == "latestSoapFault" {
		entity = "System.SoapFault"
	}
	v.addViolation(errorAttributeEntityAccessRule, linter.SeverityError,
		fmt.Sprintf("%s reads an attribute of $%s (%s), but %s applies entity access, and Mendix does not allow "+
			"reading System.Error or System.SoapFault attributes there (CE0150).", label, m[1], entity, v.mfName),
		fmt.Sprintf("Pass $%s to a microflow that does not apply entity access and read it there, "+
			"or remove @applyentityaccess.", m[1]))
}
