// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// Three domain-model gaps the check-gap parity sweep found (sweep 10, f211 f212
// f214): each passed `check -p` and `exec`, and MxBuild rejected the project.
// Measured on 11.16.1 and again on 11.18.0, with identical results.
const (
	autoNumberSeedRule       = "MDL137"
	nonPersistentIndexRule   = "MDL138"
	duplicateIndexColumnRule = "MDL139"
)

// ---------------------------------------------------------------------------
// MDL137 — an AutoNumber start value that is not a whole number of at least 1
// (CE7247). Measured: `default 'x'` and `default 1.5` are CE7247 "Value must be
// a whole number."; `default 0` and `default -1` are CE7247 "Value must be 1 or
// higher."; `default 1` and `default '5'` are clean. A quoted value is judged by
// what it holds, as Mendix reads it.

// autoNumberSeedProblem returns the message MxBuild gives for an AutoNumber
// default, or "" when the value is accepted or cannot be judged.
func autoNumberSeedProblem(v any) string {
	const whole, atLeastOne = "Value must be a whole number.", "Value must be 1 or higher."
	var f float64
	switch x := v.(type) {
	case int64:
		f = float64(x)
	case int:
		f = float64(x)
	case float64:
		f = x
	case string:
		t := strings.TrimSpace(x)
		if t == "" {
			return "" // MDL023's case, reported there
		}
		if n, err := strconv.ParseFloat(t, 64); err == nil {
			f = n
		} else {
			return whole
		}
	default:
		return ""
	}
	if f != math.Trunc(f) {
		return whole
	}
	if f < 1 {
		return atLeastOne
	}
	return ""
}

// ---------------------------------------------------------------------------
// MDL138 — an index on an entity that is not persistable (CE0071) — and
// MDL139 — an index that lists the same attribute twice in the same direction
// (CE0800).
//
// Measured: an index on a non-persistent entity, declared with it or added by
// `alter entity … add index`, on a specialization of a non-persistent entity,
// and on a non-persistent project entity (Administration.AccountPasswordData)
// is CE0071 "Entity '…' may not have indexes, because it is not persistable.";
// a persistent entity's index is clean. `index (V, V)`, declared or added, is
// CE0800 "An index must contain unique attributes."; `index (V asc, V desc)`
// and two indexes sharing an attribute are clean.

func ValidateEntityIndexes(prog *ast.Program, project func() backend.FullBackend) []linter.Violation {
	if prog == nil || !programHasIndexes(prog) {
		return nil
	}
	var ctx *ExecContext
	if project != nil {
		if b := project(); b != nil {
			ctx = &ExecContext{Backend: b}
		}
	}
	fromProject := projectEntityPersistence(ctx)
	decls := map[string]*ast.CreateEntityStmt{}
	var persistable func(qn ast.QualifiedName, depth int) (bool, bool)
	persistable = func(qn ast.QualifiedName, depth int) (bool, bool) {
		d, ok := decls[strings.ToLower(qn.String())]
		if !ok {
			return fromProject(qn)
		}
		switch {
		case d.Kind == ast.EntityView || d.Kind == ast.EntityExternal:
			return false, false
		case d.KindStated:
			return d.Kind != ast.EntityNonPersistent, true
		case d.Generalization != nil:
			if depth > 16 {
				return false, false
			}
			return persistable(*d.Generalization, depth+1)
		}
		return d.Kind != ast.EntityNonPersistent, true
	}

	var out []linter.Violation
	judge := func(entity ast.QualifiedName, idx ast.Index) {
		loc := linter.Location{Module: entity.Module, DocumentType: "entity", DocumentName: entity.Name}
		if p, known := persistable(entity, 0); known && !p {
			out = append(out, linter.Violation{
				RuleID:   nonPersistentIndexRule,
				Severity: linter.SeverityError,
				Message: fmt.Sprintf("entity %s is not persistable, so it cannot have an index — mxbuild reports CE0071 "+
					"\"Entity '%s' may not have indexes, because it is not persistable.\"", entity, entity),
				Location:   loc,
				Suggestion: "Drop the index: an index belongs to a database table, and a non-persistent entity has none.",
			})
		}
		seen := map[string]bool{}
		for _, col := range idx.Columns {
			key := fmt.Sprintf("%s/%t", col.Name, col.Descending)
			if seen[key] {
				out = append(out, linter.Violation{
					RuleID:   duplicateIndexColumnRule,
					Severity: linter.SeverityError,
					Message: fmt.Sprintf("entity %s: an index lists %s twice in the same direction — mxbuild reports "+
						"CE0800 \"An index must contain unique attributes.\"", entity, col.Name),
					Location:   loc,
					Suggestion: fmt.Sprintf("List %s once in the index.", col.Name),
				})
			}
			seen[key] = true
		}
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			decls[strings.ToLower(s.Name.String())] = s
			for _, idx := range s.Indexes {
				judge(s.Name, idx)
			}
		case *ast.AlterEntityStmt:
			if s.Operation == ast.AlterEntityAddIndex && s.Index != nil {
				judge(s.Name, *s.Index)
			}
		}
	}
	return out
}

func programHasIndexes(prog *ast.Program) bool {
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			if len(s.Indexes) > 0 {
				return true
			}
		case *ast.AlterEntityStmt:
			if s.Operation == ast.AlterEntityAddIndex && s.Index != nil {
				return true
			}
		}
	}
	return false
}
