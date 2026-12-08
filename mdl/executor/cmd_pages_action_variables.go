// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// A pluggable widget's action can offer ACTION VARIABLES — values the widget
// hands the action when it fires, declared in the package's widget XML and
// stored in the action property's ValueType: the Combo box's "On filter input
// change" offers filterInput. Studio Pro binds a flow parameter to one as a
// Forms$PageVariable naming the widget, with the variable's key in SubKey.
//
// `$cbKind` used to be read as the combo box's selection — the widget alone,
// SubKey empty — and mx check reported CE0115 on a statement check and exec
// passed (ako/mxcli#2923). Measured on 11.12.6, Combo box 2.5.1: SubKey
// "filterInput" is 0 errors, SubKey "nope" CE0115 again, so mx checks the key.
//
// On an action of widget W that offers action variables:
//
//	$W        the one it offers; refused when it offers several
//	$W.key    the named one; refused, naming the offered ones, when not offered
//
// An action offering none keeps `$W` as the widget's selection (#1560).

// actionVariableScope is the widget whose action is being built and the keys
// of the action variables that action offers.
type actionVariableScope struct {
	widget string
	keys   []string
}

// buildWidgetAction builds a pluggable widget's action, with widget's action
// variables (keys) in scope for its arguments.
func (pb *pageBuilder) buildWidgetAction(action *ast.ActionV3, widget string, keys []string) (pages.ClientAction, error) {
	prev := pb.actionVariables
	if widget != "" && len(keys) > 0 {
		pb.actionVariables = &actionVariableScope{widget: widget, keys: keys}
	} else {
		pb.actionVariables = nil
	}
	defer func() { pb.actionVariables = prev }()
	return pb.buildClientActionV3(action)
}

// actionVariableArg reports whether a flow argument names one of the action
// variables in scope, returning the widget (as `$W`) and the variable's key.
// An argument that names the widget but no variable it offers is an error.
func (pb *pageBuilder) actionVariableArg(value string) (widget, key string, ok bool, err error) {
	sc := pb.actionVariables
	if sc == nil {
		return "", "", false, nil
	}
	name, isRef := strings.CutPrefix(value, "$")
	if !isRef || strings.ContainsAny(name, "/ ()") {
		return "", "", false, nil
	}
	w, k, dotted := strings.Cut(name, ".")
	if !strings.EqualFold(w, sc.widget) {
		return "", "", false, nil
	}
	offered := "$" + sc.widget + "." + strings.Join(sc.keys, ", $"+sc.widget+".")
	if !dotted {
		if len(sc.keys) == 1 {
			return "$" + sc.widget, sc.keys[0], true, nil
		}
		return "", "", false, mdlerrors.NewValidation(fmt.Sprintf(
			"%s: this action of %s offers several action variables; name one: %s", value, sc.widget, offered))
	}
	for _, have := range sc.keys {
		if strings.EqualFold(have, k) {
			return "$" + sc.widget, have, true, nil
		}
	}
	return "", "", false, mdlerrors.NewValidation(fmt.Sprintf(
		"%s: this action of %s offers no action variable %q; it offers %s", value, sc.widget, k, offered))
}
