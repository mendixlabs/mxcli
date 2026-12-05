// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// An association is not a condition in Mendix XPath (ako/mxcli#2793, upstream
// mendixlabs/mxcli#2042). `[M.Doc_Org]` and `[not(M.Doc_Org)]` read naturally as
// "has an org" and "has none", and check passed them; mxbuild rejects both with
// CE0161 "Error(s) in XPath constraint." — in an access rule and in a retrieve
// alike, and inside a nested predicate too. The test is the path to the entity
// the association leads to. Measured on 11.12.6, security level Production:
//
//	CE0161  [not(M.Doc_Org)]  [M.Doc_Org]  [M.Doc_Org/M.Org[M.Org_Holder]]
//	        [M.Doc_Org/M.Org[IsActive = true() and not(M.Org_Holder)]]
//	0       [not(M.Doc_Org/M.Org)]  [M.Doc_Org/M.Org[not(M.Org_Holder/M.Holder)]]
//
// No project is needed. A path from the constrained entity alternates
// association and entity, so a path of qualified names only, an odd number of
// them, ends on an association; one that names an attribute, a variable or a
// token is something else and is left alone. It is reported as MDL047, the rule
// for the other association test Mendix XPath lacks (`= empty`), with the same
// fix.

// xpathBareAssociationTerms returns each association path an XPath constraint
// uses as a condition, as written, in order and once each. The constraint may
// carry its [ ] groups (as stored) or not (a retrieve's WHERE).
func xpathBareAssociationTerms(xpath string) []string {
	text := strings.TrimSpace(xpath)
	if text == "" {
		return nil
	}
	if !strings.HasPrefix(text, "[") {
		text = "[" + text + "]"
	}
	groups := visitor.SplitXPathPredicateGroups(text)
	if len(groups) == 0 {
		groups = []string{text}
	}
	var out []string
	seen := map[string]bool{}
	for _, grp := range groups {
		expr, ok := visitor.ParseXPathConstraint(grp)
		if !ok || expr == nil {
			continue
		}
		walkXPathConditions(expr, true, func(path string) {
			if !seen[path] {
				seen[path] = true
				out = append(out, path)
			}
		})
	}
	return out
}

// walkXPathConditions visits e; cond says e stands where a condition is
// expected. Each path that ends on an association there is passed to hit. The
// predicates of every path step are conditions of their own, wherever the path
// stands.
func walkXPathConditions(e ast.Expression, cond bool, hit func(string)) {
	switch x := e.(type) {
	case *ast.SourceExpr:
		walkXPathConditions(x.Expression, cond, hit)
	case *ast.ParenExpr:
		walkXPathConditions(x.Inner, cond, hit)
	case *ast.UnaryExpr:
		walkXPathConditions(x.Operand, cond, hit)
	case *ast.FunctionCallExpr:
		isNot := strings.EqualFold(x.Name, "not")
		for _, a := range x.Arguments {
			walkXPathConditions(a, isNot, hit)
		}
	case *ast.BinaryExpr:
		op := strings.ToLower(x.Operator)
		both := op == "and" || op == "or"
		walkXPathConditions(x.Left, both && cond, hit)
		walkXPathConditions(x.Right, both && cond, hit)
	case *ast.QualifiedNameExpr:
		if cond && x.QualifiedName.Module != "" {
			hit(x.QualifiedName.String())
		}
	case *ast.XPathPathExpr:
		if cond {
			if path, ok := associationEndedPath(x); ok {
				hit(path)
			}
		}
		for _, st := range x.Steps {
			for _, p := range st.Predicates {
				walkXPathConditions(p, true, hit)
			}
		}
	}
}

// associationEndedPath renders p when every step is a module-qualified name,
// there is an odd number of them, and the last carries no predicate: a path
// from the constrained entity that stops on an association.
func associationEndedPath(p *ast.XPathPathExpr) (string, bool) {
	if len(p.Steps)%2 == 0 || len(p.Steps[len(p.Steps)-1].Predicates) > 0 {
		return "", false
	}
	parts := make([]string, len(p.Steps))
	for i, st := range p.Steps {
		q, ok := st.Expr.(*ast.QualifiedNameExpr)
		if !ok || q.QualifiedName.Module == "" {
			return "", false
		}
		parts[i] = q.QualifiedName.String()
	}
	return strings.Join(parts, "/"), true
}

// bareAssociationMessage and bareAssociationFix are MDL047's text for one hit;
// where names the constraint's owner ("retrieve '$L' constraint",
// "access rule on M.Doc: the constraint").
func bareAssociationMessage(where, path string) string {
	return fmt.Sprintf("%s uses association `%s` as a condition, which Mendix XPath does not support "+
		"(CE0161 \"Error(s) in XPath constraint\") — an association is tested by a path to the object it leads to", where, path)
}

func bareAssociationFix(path string) string {
	return fmt.Sprintf("Add the entity it leads to: `[%s/<Module.TargetEntity>]` for an object that has one, "+
		"`[not(%s/<Module.TargetEntity>)]` for one that has none.", path, path)
}
