// SPDX-License-Identifier: Apache-2.0

package executor

import "github.com/mendixlabs/mxcli/mdl/oqltext"

// stripOQLComments blanks out the comments in an OQL query so the text-level
// checks never read one as query text: see oqltext.StripComments.
func stripOQLComments(oql string) string { return oqltext.StripComments(oql) }
