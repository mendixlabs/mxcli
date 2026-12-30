// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// UnprotectedNumberingRule flags a microflow that numbers a new object as
// "last number + 1" into an attribute with no unique validation rule
// (ako/mxcli#3369, rule 2).
//
// The last number is read, raised and saved without a lock, so two users who
// place an order at the same moment both read 41 and both store 42. Nothing
// refuses the second one: the attribute has no unique rule. The defect needs
// two requests at once, so no single-user test, check or build sees it.
//
// What counts as the last number: a variable from a database retrieve whose
// XPath names no variable (one row of the whole table, typically sorted
// descending, or the whole list), or the Maximum or Count aggregate over one. The
// value is that variable, or one of its attributes, plus a whole-number
// constant, written into a member of a newly created object of a persistent
// entity, directly or through a variable that holds the sum. A retrieve whose
// XPath names a variable (`[M.Line_Order = $Order]`) is a number within a
// parent, such as a line number, and is left alone, as are counters that go
// into an existing object (quantity, attempts).
type UnprotectedNumberingRule struct{}

// NewUnprotectedNumberingRule creates the rule.
func NewUnprotectedNumberingRule() *UnprotectedNumberingRule { return &UnprotectedNumberingRule{} }

func (r *UnprotectedNumberingRule) ID() string       { return "CONV031" }
func (r *UnprotectedNumberingRule) Name() string     { return "UnprotectedNumbering" }
func (r *UnprotectedNumberingRule) Category() string { return "correctness" }
func (r *UnprotectedNumberingRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}

func (r *UnprotectedNumberingRule) Description() string {
	return "A new object is numbered as the last stored number plus a constant, into an attribute with no unique rule, so two requests at once can store the same number"
}

// Check walks every non-excluded microflow.
func (r *UnprotectedNumberingRule) Check(ctx *linter.LintContext) []linter.Violation {
	if ctx.Reader() == nil {
		return nil
	}
	persistent := map[string]bool{}
	for e := range ctx.Entities() {
		if e.EntityType == "" || strings.EqualFold(e.EntityType, "Persistent") {
			persistent[e.QualifiedName] = true
		}
	}
	attrs := map[string]map[string]linter.Attribute{}
	attribute := func(entity, name string) (linter.Attribute, bool) {
		m, ok := attrs[entity]
		if !ok {
			m = map[string]linter.Attribute{}
			for a := range ctx.AttributesFor(entity) {
				m[a.Name] = a
			}
			attrs[entity] = m
		}
		a, ok := m[name]
		return a, ok
	}

	var violations []linter.Violation
	for mf := range ctx.Microflows() {
		if mf.MicroflowType != "MICROFLOW" || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		full, err := ctx.FullMicroflow(model.ID(mf.ID))
		if err != nil || full == nil {
			continue
		}
		for _, n := range counterNumberings(full) {
			if !persistent[n.Entity] {
				continue
			}
			declaring, attrName := splitMember(n.Attribute)
			a, ok := attribute(declaring, attrName)
			if !ok || a.IsUnique || a.IsCalculated || strings.EqualFold(a.DataType, "AutoNumber") {
				continue
			}
			violations = append(violations, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("Microflow %s sets %s on a new %s to `%s`, the last stored number plus a constant, and %s has no unique rule. "+
					"Two requests at the same moment read the same last number and store the same value.",
					mf.QualifiedName, attrName, n.Entity, n.Value, attrName),
				Location: linter.Location{
					Module:       mf.ModuleName,
					DocumentType: "microflow",
					DocumentName: mf.Name,
					DocumentID:   mf.ID,
				},
				Suggestion: fmt.Sprintf("Make %s an AutoNumber, or lock the counter (a counter object changed and committed before it is read, in one transaction). "+
					"Either way add a unique validation rule on %s as the safety net.", attrName, attrName),
			})
		}
	}
	return violations
}

// splitMember splits Module.Entity.Attribute into Module.Entity and Attribute.
func splitMember(qn string) (string, string) {
	i := strings.LastIndex(qn, ".")
	if i < 0 {
		return "", qn
	}
	return qn[:i], qn[i+1:]
}

// counterNumbering is a member of a new object set to "last number + n".
type counterNumbering struct {
	Entity    string // the created object's entity
	Attribute string // qualified member
	Value     string // the expression as written
}

var (
	// lastPlusConst is `$Var` or `$Var/path` plus a whole number.
	lastPlusConst = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)(?:/[A-Za-z0-9_./]+)?\s*\+\s*[0-9]+\b`)
	varToken      = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// counterNumberings finds every "last number + n" written into a new object
// in mf, loop bodies included.
func counterNumberings(mf *microflows.Microflow) []counterNumbering {
	if mf == nil || mf.ObjectCollection == nil {
		return nil
	}
	var actions []microflows.MicroflowAction
	var collect func(oc *microflows.MicroflowObjectCollection)
	collect = func(oc *microflows.MicroflowObjectCollection) {
		for _, obj := range oc.Objects {
			switch o := obj.(type) {
			case *microflows.ActionActivity:
				if o.Action != nil {
					actions = append(actions, o.Action)
				}
			case *microflows.LoopedActivity:
				if o.ObjectCollection != nil {
					collect(o.ObjectCollection)
				}
			}
		}
	}
	collect(mf.ObjectCollection)

	last := map[string]bool{}    // variables holding the last stored row(s)
	counter := map[string]bool{} // variables holding last + n
	created := map[string]string{}
	for _, a := range actions {
		switch x := a.(type) {
		case *microflows.RetrieveAction:
			if src, ok := x.Source.(*microflows.DatabaseRetrieveSource); ok && x.OutputVariable != "" &&
				!strings.Contains(src.XPathConstraint, "$") {
				last[x.OutputVariable] = true
			}
		case *microflows.CreateObjectAction:
			if x.OutputVariable != "" {
				created[x.OutputVariable] = x.EntityQualifiedName
			}
		}
	}
	// Aggregates and variables can be declared in any object order; two
	// rounds settle max-over-retrieve and a sum held in a variable.
	isCounter := func(expr string) bool {
		for _, m := range lastPlusConst.FindAllStringSubmatch(expr, -1) {
			if last[m[1]] {
				return true
			}
		}
		for _, m := range varToken.FindAllStringSubmatch(expr, -1) {
			if counter[m[1]] {
				return true
			}
		}
		return false
	}
	for round := 0; round < 2; round++ {
		for _, a := range actions {
			switch x := a.(type) {
			case *microflows.AggregateListAction:
				if (x.Function == microflows.AggregateFunctionMax || x.Function == microflows.AggregateFunctionCount) && last[x.InputVariable] && x.OutputVariable != "" {
					last[x.OutputVariable] = true
				}
			case *microflows.CreateVariableAction:
				if isCounter(x.InitialValue) {
					counter[x.VariableName] = true
				}
			case *microflows.ChangeVariableAction:
				if isCounter(x.Value) {
					counter[x.VariableName] = true
				}
			}
		}
	}

	var out []counterNumbering
	seen := map[string]bool{}
	add := func(entity string, changes []*microflows.MemberChange) {
		for _, c := range changes {
			if c == nil || c.AttributeQualifiedName == "" || !isCounter(c.Value) {
				continue
			}
			key := entity + "|" + c.AttributeQualifiedName
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, counterNumbering{Entity: entity, Attribute: c.AttributeQualifiedName, Value: strings.TrimSpace(c.Value)})
		}
	}
	for _, a := range actions {
		switch x := a.(type) {
		case *microflows.CreateObjectAction:
			add(x.EntityQualifiedName, x.InitialMembers)
		case *microflows.ChangeObjectAction:
			if e, ok := created[x.ChangeVariable]; ok {
				add(e, x.Changes)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Attribute < out[j].Attribute })
	return out
}
