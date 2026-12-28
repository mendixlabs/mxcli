// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// Two gaps from the second check-gap parity sweep (mdl-examples/check-gap f40,
// f41, f46): each passed check and exec, and MxBuild 11.16.1 rejected the project.
const (
	eventHandlerSignatureRule = "MDL120"
	attributeDefaultRule      = "MDL121"
)

// ---------------------------------------------------------------------------
// MDL120 — an entity event handler whose microflow the build rejects (CE7247).
//
// Measured on MxBuild 11.16.1, one project per case, handlers on Sp.Item
// (Sp.Item extends Sp.Base; Sp.Sub extends Sp.Item):
//
//	parameter    before create: none (exec refuses one already).
//	             every other event: exactly one, the entity or a generalization —
//	               ($I: Sp.Item) and ($B: Sp.Base) clean;
//	               ($S: Sp.Sub), ($O: Sp.Other), ($T: String), ($L: List of Sp.Item),
//	               no parameter, two parameters: CE7247 "Microflow parameter 'S'
//	               should be of type Sp.Item." / "Microflow should have one
//	               parameter of type Sp.Item"
//	return type  every BEFORE handler (create, commit, delete, rollback) returns
//	               Boolean, with or without `raise error`: void or String is CE7247
//	               "Microflow return type should be Boolean."
//	             an AFTER handler returns anything, `raise error` or not.
//
//	             `call M.H()` passes no object: a microflow without parameters
//	               builds clean on every event (mendixlabs/mxcli#2100, 11.17.0).
//
// The microflow's signature comes from the script, then the project; one neither
// declares is not judged. A parameter entity whose relation to the handler's
// entity cannot be established (an incomplete generalization chain) is not judged.

type handlerSignature struct {
	params     []flowParam
	primitive  []string // per parameter: the primitive type name, "" for an object or list
	returns    string   // "" for nothing, else the type name ("Boolean", "String", an entity …)
	returnsSet bool
}

func astHandlerSignature(params []ast.MicroflowParam, ret *ast.MicroflowReturnType) *handlerSignature {
	sig := &handlerSignature{params: astFlowSignature(params, ret).Params, returnsSet: true}
	for _, p := range params {
		name := ""
		if p.Type.EntityRef == nil && p.Type.Kind != ast.TypeEntity && p.Type.Kind != ast.TypeListOf {
			name = p.Type.Kind.String()
		}
		sig.primitive = append(sig.primitive, name)
	}
	if ret != nil && ret.Type.Kind != ast.TypeVoid {
		sig.returns = ret.Type.Kind.String()
		if ret.Type.EntityRef != nil {
			sig.returns = ret.Type.EntityRef.String()
		}
	}
	return sig
}

// ValidateEntityEventHandlerSignatures reports MDL120 for every event handler whose
// microflow the build will reject.
func ValidateEntityEventHandlerSignatures(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	type use struct {
		entity ast.QualifiedName
		def    ast.EventHandlerDef
	}
	var uses []use
	scriptSigs := map[string]*handlerSignature{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			for _, d := range s.EventHandlers {
				uses = append(uses, use{s.Name, d})
			}
		case *ast.AlterEntityStmt:
			if s.Operation == ast.AlterEntityAddEventHandler && s.EventHandler != nil {
				uses = append(uses, use{s.Name, *s.EventHandler})
			}
		case *ast.CreateMicroflowStmt:
			scriptSigs[strings.ToLower(s.Name.String())] = astHandlerSignature(s.Parameters, s.ReturnType)
		}
	}
	if len(uses) == 0 {
		return nil
	}
	chains := newScriptProjectChains(prog, open)
	var projectSigs map[string]*handlerSignature
	signature := func(qn string) *handlerSignature {
		key := strings.ToLower(qn)
		if sig := scriptSigs[key]; sig != nil {
			return sig
		}
		if projectSigs == nil {
			projectSigs = loadProjectHandlerSignatures(chains.project())
		}
		return projectSigs[key]
	}

	var out []linter.Violation
	for _, u := range uses {
		entity := u.entity.String()
		mf := qualifyIn(u.entity.Module, u.def.Microflow.String())
		if u.def.Microflow.Name == "" {
			continue
		}
		sig := signature(mf)
		if sig == nil {
			continue
		}
		where := fmt.Sprintf("the %s %s event handler of %s calls %s, which",
			strings.ToLower(u.def.Moment), strings.ToLower(u.def.Event), entity, mf)
		report := func(msg, fix string) {
			out = append(out, linter.Violation{
				RuleID: eventHandlerSignatureRule, Severity: linter.SeverityError,
				Location:   linter.Location{Module: u.entity.Module, DocumentType: "entity", DocumentName: u.entity.Name},
				Message:    fmt.Sprintf("%s %s — mxbuild reports CE7247", where, msg),
				Suggestion: fix,
			})
		}
		before := strings.EqualFold(u.def.Moment, "Before")
		beforeCreate := before && strings.EqualFold(u.def.Event, "Create")

		// `call M.H()` does not pass the event object (#3000): the microflow takes
		// no parameter, and the parameter rules below are about the passed object.
		// One with parameters under that form is unmeasured and not judged.
		if !beforeCreate && u.def.PassEventObject {
			switch {
			case len(sig.params) != 1:
				report(fmt.Sprintf("takes %d parameters", len(sig.params)),
					fmt.Sprintf("Give %s exactly one parameter of type %s (or an entity it extends): the handler passes it the object.", mf, entity))
			default:
				p := sig.params[0]
				prim := ""
				if len(sig.primitive) > 0 {
					prim = sig.primitive[0]
				}
				fix := fmt.Sprintf("Type $%s as %s, or an entity %s extends.", p.Name, entity, entity)
				switch {
				case p.List:
					report(fmt.Sprintf("parameter $%s is a list", p.Name), fix)
				case !p.Object && prim != "":
					report(fmt.Sprintf("parameter $%s is a %s, not %s", p.Name, prim, entity), fix)
				case p.Object && p.Entity != "":
					pe := qualifyIn(u.entity.Module, p.Entity)
					chain, complete := chains.chain(entity)
					related := false
					for _, e := range chain {
						if strings.EqualFold(e, pe) {
							related = true
						}
					}
					if !related && complete {
						report(fmt.Sprintf("parameter $%s is %s, which is not %s or an entity it extends", p.Name, pe, entity), fix)
					}
				}
			}
		}
		if before && sig.returnsSet && !strings.EqualFold(sig.returns, "Boolean") {
			got := "returns nothing"
			if sig.returns != "" {
				got = "returns " + sig.returns
			}
			report(got+"; a before handler must return Boolean",
				fmt.Sprintf("Make %s return Boolean (true lets the %s go ahead), or move it to an after handler.",
					mf, strings.ToLower(u.def.Event)))
		}
	}
	return out
}

// loadProjectHandlerSignatures reads every project microflow's parameters and
// return type, keyed by lower-cased qualified name.
func loadProjectHandlerSignatures(b backend.FullBackend) map[string]*handlerSignature {
	out := map[string]*handlerSignature{}
	if b == nil {
		return out
	}
	h, err := NewContainerHierarchyFromBackend(b)
	if err != nil || h == nil {
		return out
	}
	mfs, err := b.ListMicroflows()
	if err != nil {
		return out
	}
	for _, mf := range mfs {
		if mf == nil {
			continue
		}
		qn := h.GetQualifiedName(mf.ContainerID, mf.Name)
		if qn == "" {
			continue
		}
		base := sdkFlowSignature(mf.Parameters, mf.ReturnType)
		sig := &handlerSignature{params: base.Params}
		for _, p := range mf.Parameters {
			if p == nil {
				continue
			}
			name := ""
			if p.Type != nil && sdkDataTypeEntity(p.Type) == "" {
				name = p.Type.GetTypeName()
			}
			sig.primitive = append(sig.primitive, name)
		}
		if mf.ReturnType != nil {
			sig.returnsSet = true
			switch n := mf.ReturnType.GetTypeName(); n {
			case "", "Void":
			default:
				sig.returns = n
			}
		}
		out[strings.ToLower(qn)] = sig
	}
	return out
}

// scriptProjectChains answers an entity's generalization chain from the script's
// own declarations first, then the project, opened on first use.
type scriptProjectChains struct {
	gen      map[string]string // lower-cased entity QN -> its generalization, as written
	entities map[string]bool
	open     func() backend.FullBackend
	b        backend.FullBackend
	opened   bool
}

func newScriptProjectChains(prog *ast.Program, open func() backend.FullBackend) *scriptProjectChains {
	c := &scriptProjectChains{gen: map[string]string{}, entities: map[string]bool{}, open: open}
	for _, stmt := range prog.Statements {
		if e, ok := stmt.(*ast.CreateEntityStmt); ok {
			key := strings.ToLower(e.Name.String())
			c.entities[key] = true
			if e.Generalization != nil {
				c.gen[key] = qualifyIn(e.Name.Module, e.Generalization.String())
			}
		}
	}
	return c
}

func (c *scriptProjectChains) project() backend.FullBackend {
	if !c.opened {
		c.opened = true
		if c.open != nil {
			c.b = c.open()
		}
	}
	return c.b
}

// chain is entity followed by its generalizations, nearest first, and whether the
// walk reached the root.
func (c *scriptProjectChains) chain(entity string) ([]string, bool) {
	var out []string
	seen := map[string]bool{}
	for cur := entity; cur != ""; {
		key := strings.ToLower(cur)
		if seen[key] {
			return out, false
		}
		seen[key] = true
		out = append(out, cur)
		if c.entities[key] {
			cur = c.gen[key]
			continue
		}
		lb, _ := c.project().(entityLookupBackend)
		if lb == nil {
			return out, false
		}
		rest, complete := generalizationChainFor(lb, cur)
		if len(rest) > 1 {
			out = append(out, rest[1:]...)
		}
		return out, complete
	}
	return out, true
}

// ---------------------------------------------------------------------------
// MDL121 — an attribute default the build rejects.
//
// Measured on MxBuild 11.16.1, one project per value (stricter than a constant's
// default, MDL113):
//
//	Integer   clean: 5 -5 '+3' ' 12'     CE7247 "Value must be empty or a whole number.":
//	            'abc' 1.5;  3000000000: "Value is out of range -2147483648 to 2147483647."
//	Long      clean: 3000000000           CE7247: 1.5, 99999999999999999999
//	Decimal   clean: 1.5 -2               CE7247: 'abc' '.5' '1,5' '1e3'
//	Boolean   clean: true / false (also the bare `True`, stored as "true")
//	            CE7247 "Value must be either 'true' or 'false'.": 'maybe' 'True'
//	DateTime  clean: '2025-01-01' '2025-01-01 10:00' '2025-01-01 10:00:00' '[%CurrentDateTime%]'
//	            CE7247 "Value should be empty, '[%CurrentDateTime%]' or a valid date …":
//	            'yesterday' '2025-01-01T00:00:00' '2025-13-45' '[%BeginOfCurrentDay%]'
//	String(n) CE7247 "Value is longer than maximum length." past n characters
//	Enum      CE1613 "The selected enumeration value 'Sp.Color.Green' no longer exists."
//	            for a value the enumeration does not have; matched case-sensitively
//
// The value judged is the one exec stores: the literal printed with %v, an
// enumeration default stripped of its `Module.Enum.` prefix. An empty default is
// clean for every type. An enumeration neither the script nor the project
// declares, or one the script alters, is not judged.

var (
	defaultWholeRE    = regexp.MustCompile(`^\s*[+-]?[0-9]+$`)
	defaultDecimalRE  = regexp.MustCompile(`^\s*[+-]?[0-9]+(\.[0-9]*)?$`)
	defaultDateTimeRE = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})( ([0-9]{2}):([0-9]{2})(:([0-9]{2}))?)?$`)
)

// attributeDefaultProblem is why value is not a default the build accepts for
// typ, or "" when it is (or the type is not judged here).
func attributeDefaultProblem(typ ast.DataType, value string) string {
	if value == "" {
		return ""
	}
	whole := func(bits uint) string {
		if !defaultWholeRE.MatchString(value) {
			return "is not a whole number"
		}
		n, ok := new(big.Int).SetString(strings.TrimPrefix(strings.TrimSpace(value), "+"), 10)
		if !ok {
			return "is not a whole number"
		}
		lim := new(big.Int).Lsh(big.NewInt(1), bits-1)
		if n.Cmp(new(big.Int).Neg(lim)) < 0 || n.Cmp(new(big.Int).Sub(lim, big.NewInt(1))) > 0 {
			return fmt.Sprintf("is out of range for a %d-bit whole number", bits)
		}
		return ""
	}
	switch typ.Kind {
	case ast.TypeInteger:
		return whole(32)
	case ast.TypeLong:
		return whole(64)
	case ast.TypeDecimal:
		if !defaultDecimalRE.MatchString(value) {
			return "is not a number (write digits with an optional dot, such as 1.5 or 0.5)"
		}
	case ast.TypeBoolean:
		if value != "true" && value != "false" {
			return "is not true or false (lower case)"
		}
	case ast.TypeDateTime:
		if value == "[%CurrentDateTime%]" {
			return ""
		}
		m := defaultDateTimeRE.FindStringSubmatch(value)
		if m == nil {
			return "is not a date written 'yyyy-mm-dd', 'yyyy-mm-dd hh:mm' or 'yyyy-mm-dd hh:mm:ss', nor '[%CurrentDateTime%]'"
		}
		layout := "2006-01-02"
		switch {
		case m[7] != "":
			layout = "2006-01-02 15:04:05"
		case m[4] != "":
			layout = "2006-01-02 15:04"
		}
		if _, err := time.Parse(layout, value); err != nil {
			return "is not a valid date"
		}
	case ast.TypeString:
		if typ.Length > 0 && utf8.RuneCountInString(value) > typ.Length {
			return fmt.Sprintf("is longer than the attribute's maximum length of %d", typ.Length)
		}
	}
	return ""
}

// ValidateAttributeDefaults reports MDL121 for every attribute default the build
// will refuse.
func ValidateAttributeDefaults(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	scriptEnums := map[string]map[string]bool{}
	altered := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEnumerationStmt:
			vals := map[string]bool{}
			for _, v := range s.Values {
				vals[v.Name] = true
			}
			scriptEnums[strings.ToLower(s.Name.String())] = vals
		case *ast.AlterEnumerationStmt:
			altered[strings.ToLower(s.Name.String())] = true
		}
	}
	var projectEnums map[string]map[string]bool
	enumValues := func(qn string) map[string]bool {
		key := strings.ToLower(qn)
		if altered[key] {
			return nil
		}
		if vals, ok := scriptEnums[key]; ok {
			return vals
		}
		if projectEnums == nil {
			projectEnums = loadProjectEnumValues(open)
		}
		return projectEnums[key]
	}

	var out []linter.Violation
	judge := func(entity ast.QualifiedName, attr string, typ ast.DataType, raw any) {
		value := fmt.Sprintf("%v", raw)
		code, problem := "CE7247", ""
		if typ.Kind == ast.TypeEnumeration && typ.EnumRef != nil {
			enum := qualifyIn(entity.Module, typ.EnumRef.String())
			name := strings.TrimPrefix(value, typ.EnumRef.String()+".")
			name = strings.TrimPrefix(name, enum+".")
			vals := enumValues(enum)
			if name == "" || vals == nil || vals[name] {
				return
			}
			code, problem = "CE1613", fmt.Sprintf("names %s.%s, a value %s does not have", enum, name, enum)
		} else {
			problem = attributeDefaultProblem(typ, value)
		}
		if problem == "" {
			return
		}
		out = append(out, linter.Violation{
			RuleID: attributeDefaultRule, Severity: linter.SeverityError,
			Location: linter.Location{Module: entity.Module, DocumentType: "entity", DocumentName: entity.Name},
			Message: fmt.Sprintf("attribute %s.%s: the default %q %s — mxbuild reports %s",
				entity, attr, value, problem, code),
			Suggestion: "Write a default the attribute's type accepts, or leave the default out.",
		})
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			for _, a := range s.Attributes {
				if a.HasDefault && !a.Calculated {
					judge(s.Name, a.Name, a.Type, a.DefaultValue)
				}
			}
		case *ast.AlterEntityStmt:
			if s.Operation == ast.AlterEntityAddAttribute && s.Attribute != nil && s.Attribute.HasDefault && !s.Attribute.Calculated {
				judge(s.Name, s.Attribute.Name, s.Attribute.Type, s.Attribute.DefaultValue)
			}
		}
	}
	return out
}

// loadProjectEnumValues reads every project enumeration's value names, keyed by
// lower-cased qualified name.
func loadProjectEnumValues(open func() backend.FullBackend) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	if open == nil {
		return out
	}
	b := open()
	if b == nil {
		return out
	}
	h, err := NewContainerHierarchyFromBackend(b)
	if err != nil || h == nil {
		return out
	}
	enums, err := b.ListEnumerations()
	if err != nil {
		return out
	}
	for _, e := range enums {
		if e == nil {
			continue
		}
		qn := h.GetQualifiedName(e.ContainerID, e.Name)
		if qn == "" {
			continue
		}
		vals := map[string]bool{}
		for _, v := range e.Values {
			vals[v.Name] = true
		}
		out[strings.ToLower(qn)] = vals
	}
	return out
}

// ---------------------------------------------------------------------------
// MDL124 — a scheduled event whose microflow takes a parameter (check-gap f58).
//
// Measured on MxBuild 11.16.1: a microflow with a String parameter, or an
// object parameter, is CE7247 "Microflow should not have parameters"; one that
// returns String or Boolean builds. The microflow's signature comes from the
// script, then the project; one neither declares is not judged.
const scheduledEventMicroflowRule = "MDL124"

func ValidateScheduledEventMicroflows(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	var events []*ast.CreateScheduledEventStmt
	scriptSigs := map[string]*handlerSignature{}
	scriptNanoflows := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateScheduledEventStmt:
			if s.Microflow != "" {
				events = append(events, s)
			}
		case *ast.CreateMicroflowStmt:
			scriptSigs[strings.ToLower(s.Name.String())] = astHandlerSignature(s.Parameters, s.ReturnType)
		case *ast.CreateNanoflowStmt:
			scriptNanoflows[strings.ToLower(s.Name.String())] = true
		}
	}
	if len(events) == 0 {
		return nil
	}
	var projectSigs map[string]*handlerSignature
	var out []linter.Violation
	for _, ev := range events {
		mf := qualifyIn(ev.Name.Module, ev.Microflow)
		if scriptNanoflows[strings.ToLower(mf)] && scriptSigs[strings.ToLower(mf)] == nil {
			// check-gap f276, measured on MxBuild 11.18.0: a scheduled event
			// naming a nanoflow is CE1613 "The selected microflow 'Sp.NJ' no
			// longer exists."; naming a microflow it builds. A scheduled event
			// runs on the server, and a nanoflow runs in the client.
			out = append(out, linter.Violation{
				RuleID: scheduledEventMicroflowRule, Severity: linter.SeverityError,
				Location: linter.Location{Module: ev.Name.Module, DocumentType: "scheduled event", DocumentName: ev.Name.Name},
				Message: fmt.Sprintf("scheduled event %s runs %s, which is a nanoflow — a scheduled event runs a "+
					"microflow on the server; mxbuild reports CE1613 \"The selected microflow '%s' no longer exists.\"",
					ev.Name, mf, mf),
				Suggestion: fmt.Sprintf("Point the scheduled event at a microflow; to reuse %s's logic, move it into one.", mf),
			})
			continue
		}
		sig := scriptSigs[strings.ToLower(mf)]
		if sig == nil && open != nil {
			if projectSigs == nil {
				projectSigs = loadProjectHandlerSignatures(open())
			}
			sig = projectSigs[strings.ToLower(mf)]
		}
		if sig == nil || len(sig.params) == 0 {
			continue
		}
		names := make([]string, 0, len(sig.params))
		for _, p := range sig.params {
			names = append(names, "$"+p.Name)
		}
		out = append(out, linter.Violation{
			RuleID: scheduledEventMicroflowRule, Severity: linter.SeverityError,
			Location: linter.Location{Module: ev.Name.Module, DocumentType: "scheduled event", DocumentName: ev.Name.Name},
			Message: fmt.Sprintf("scheduled event %s runs %s, which takes %s — a scheduled event passes nothing; "+
				"mxbuild reports CE7247 \"Microflow should not have parameters\"", ev.Name, mf, strings.Join(names, ", ")),
			Suggestion: fmt.Sprintf("Give %s no parameters: retrieve what it works on inside it.", mf),
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// MDL125 — a constant of a type the build rejects (check-gap f72).
//
// Measured on MxBuild 11.16.1: `Type: binary` is CE0046 "Invalid data type
// 'Binary'."; long builds. The parser refuses the other non-constant types
// (date, hashedstring) itself.
const constantTypeRule = "MDL125"

func ValidateConstantTypes(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateConstantStmt)
		if !ok || s.DataType.Kind != ast.TypeBinary {
			continue
		}
		out = append(out, linter.Violation{
			RuleID: constantTypeRule, Severity: linter.SeverityError,
			Location: linter.Location{Module: s.Name.Module, DocumentType: "constant", DocumentName: s.Name.Name},
			Message: fmt.Sprintf("constant %s is of type Binary, which a constant cannot have — mxbuild reports CE0046 "+
				"\"Invalid data type 'Binary'.\"", s.Name),
			Suggestion: "A constant is a String, Integer, Long, Decimal, Boolean or DateTime; keep binary content in a file document.",
		})
	}
	return out
}
