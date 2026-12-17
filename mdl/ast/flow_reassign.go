// SPDX-License-Identifier: Apache-2.0

package ast

import (
	"reflect"
	"strconv"
)

// LowerCallReassignments rewrites `$X = call microflow …` and
// `$X = call nanoflow …` whose $X already exists in scope into a call that
// declares a fresh variable followed by a Change variable onto $X
// (ako/mxcli#1257, mendixlabs/mxcli#622). It returns the rewritten body; the
// input slices are not modified.
//
// Mendix has no way to make a call activity write into an existing variable:
// its OutputVariableName always declares a new one, and a second activity
// declaring the same name is CE0111 "Duplicate variable name" (measured,
// mxbuild 11.17.0). Re-assignment is therefore spelled the way Studio Pro
// users spell it by hand — a call into a new variable and a Change variable —
// and the script keeps the form its author wrote.
//
// The rewrite is purely syntactic and deliberately narrow. It applies only when
//
//   - the earlier definition is visible at the call: in the same block before
//     it, or in an enclosing block (a branch or loop body does not leak its
//     variables, so a definition there is left to MDL063/CE0111 as before);
//   - the earlier definition is not a loop iterator (Change variable cannot
//     target one) and not a Java/JavaScript action's output (which declares
//     nothing when the action is void, so it is not known to exist);
//   - the call has no `on error` clause (the Change variable would sit on the
//     success path only, and an error path that rejoins after the call would
//     see the old value — a meaning the author did not write) and does not run
//     in a task queue (a queued call returns nothing).
//
// What the Change variable accepts is judged later, on the rewritten body, by
// the checks every `set` already goes through: Change variable takes only a
// primitive or enumeration (an object is CE7247), a list is a Change list
// Replace, and a parameter cannot be changed (CE7247). Those checks read
// MfSetStmt.ReassignedBy to say which call they are refusing.
func LowerCallReassignments(params []MicroflowParam, body []MicroflowStatement) []MicroflowStatement {
	l := &reassignLowering{taken: map[string]bool{}}
	for _, p := range params {
		l.taken[p.Name] = true
	}
	l.collectNames(body)
	root := &reassignScope{vars: map[string]reassignDef{}}
	for _, p := range params {
		if p.Name != "" {
			root.vars[p.Name] = reassignDefOther
		}
	}
	return l.block(body, root)
}

type reassignDef int

const (
	reassignDefOther    reassignDef = iota // assignable by a Change variable, as far as syntax can tell
	reassignDefIterator                    // a loop iterator
	reassignDefCodeCall                    // a Java/JavaScript action's output; may declare nothing
)

type reassignScope struct {
	parent *reassignScope
	vars   map[string]reassignDef
}

func (s *reassignScope) lookup(name string) (reassignDef, bool) {
	for sc := s; sc != nil; sc = sc.parent {
		if d, ok := sc.vars[name]; ok {
			return d, true
		}
	}
	return 0, false
}

type reassignLowering struct {
	taken map[string]bool // every name the flow defines, plus the ones generated so far
}

// collectNames records every variable name the body defines anywhere, so a
// generated name never collides with one a later statement declares.
func (l *reassignLowering) collectNames(stmts []MicroflowStatement) {
	for _, s := range stmts {
		for _, d := range reassignDefinitions(s) {
			l.taken[d.name] = true
		}
		for _, nested := range StatementBodies(s) {
			l.collectNames(nested)
		}
	}
}

// fresh returns the first of name2, name3, … that the flow does not use.
func (l *reassignLowering) fresh(name string) string {
	for i := 2; ; i++ {
		candidate := name + strconv.Itoa(i)
		if !l.taken[candidate] {
			l.taken[candidate] = true
			return candidate
		}
	}
}

func (l *reassignLowering) block(stmts []MicroflowStatement, scope *reassignScope) []MicroflowStatement {
	var out []MicroflowStatement
	for _, s := range stmts {
		if lowered, set := l.lowerOne(s, scope); set != nil {
			out = append(out, lowered, set)
			continue
		}
		s = l.nested(s, scope)
		out = append(out, s)
		for _, d := range reassignDefinitions(s) {
			scope.vars[d.name] = d.kind
		}
	}
	return out
}

// lowerOne returns the rewritten call and its Change variable when s is a call
// re-assigning a variable in scope; set is nil otherwise.
func (l *reassignLowering) lowerOne(s MicroflowStatement, scope *reassignScope) (MicroflowStatement, *MfSetStmt) {
	var target, label string
	switch st := s.(type) {
	case *CallMicroflowStmt:
		if st.ErrorHandling != nil || st.Queue != nil {
			return nil, nil
		}
		target, label = st.OutputVariable, "call microflow "+st.MicroflowName.String()
	case *CallNanoflowStmt:
		if st.ErrorHandling != nil {
			return nil, nil
		}
		target, label = st.OutputVariable, "call nanoflow "+st.NanoflowName.String()
	default:
		return nil, nil
	}
	if target == "" {
		return nil, nil
	}
	if def, ok := scope.lookup(target); !ok || def != reassignDefOther {
		return nil, nil
	}
	tmp := l.fresh(target)
	var call MicroflowStatement
	switch st := s.(type) {
	case *CallMicroflowStmt:
		c := *st
		c.OutputVariable = tmp
		call = &c
	case *CallNanoflowStmt:
		c := *st
		c.OutputVariable = tmp
		call = &c
	}
	return call, &MfSetStmt{Target: target, Value: &VariableExpr{Name: tmp}, ReassignedBy: label}
}

// nested lowers the bodies a statement contains, each in its own scope.
func (l *reassignLowering) nested(s MicroflowStatement, scope *reassignScope) MicroflowStatement {
	return rewriteBodies(s, func(body []MicroflowStatement, loopVar string) []MicroflowStatement {
		inner := &reassignScope{parent: scope, vars: map[string]reassignDef{}}
		if loopVar != "" {
			inner.vars[loopVar] = reassignDefIterator
		}
		return l.block(body, inner)
	})
}

// rewriteBodies returns s with each statement body it contains — branches,
// case arms, a loop body (with its iterator's name), an error-handler body —
// replaced by fn's result. A statement with a body is copied first; one
// without is returned as is.
func rewriteBodies(s MicroflowStatement, fn func(body []MicroflowStatement, loopVar string) []MicroflowStatement) MicroflowStatement {
	switch st := s.(type) {
	case *IfStmt:
		c := *st
		c.ThenBody = fn(st.ThenBody, "")
		c.ElseBody = fn(st.ElseBody, "")
		return &c
	case *LoopStmt:
		c := *st
		c.Body = fn(st.Body, st.LoopVariable)
		return &c
	case *WhileStmt:
		c := *st
		c.Body = fn(st.Body, "")
		return &c
	case *EnumSplitStmt:
		c := *st
		c.Cases = make([]EnumSplitCase, len(st.Cases))
		for i, cs := range st.Cases {
			cs.Body = fn(cs.Body, "")
			c.Cases[i] = cs
		}
		c.ElseBody = fn(st.ElseBody, "")
		return &c
	case *InheritanceSplitStmt:
		c := *st
		c.Cases = make([]InheritanceSplitCase, len(st.Cases))
		for i, cs := range st.Cases {
			cs.Body = fn(cs.Body, "")
			c.Cases[i] = cs
		}
		c.ElseBody = fn(st.ElseBody, "")
		return &c
	}
	// Any other statement with an error-handler body (a call, a retrieve, …):
	// the handler is a block of its own.
	return withLoweredErrorHandling(s, func(eh *ErrorHandlingClause) *ErrorHandlingClause {
		c := *eh
		c.Body = fn(eh.Body, "")
		return &c
	})
}

// withLoweredErrorHandling replaces a statement's ErrorHandling field, when it
// has one with a body, by fn's result on a copy of the statement.
func withLoweredErrorHandling(s MicroflowStatement, fn func(*ErrorHandlingClause) *ErrorHandlingClause) MicroflowStatement {
	v := reflect.ValueOf(s)
	if v.Kind() != reflect.Ptr || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return s
	}
	f := v.Elem().FieldByName("ErrorHandling")
	if !f.IsValid() || f.Type() != reflect.TypeOf((*ErrorHandlingClause)(nil)) || f.IsNil() {
		return s
	}
	eh := f.Interface().(*ErrorHandlingClause)
	if len(eh.Body) == 0 {
		return s
	}
	cp := reflect.New(v.Elem().Type())
	cp.Elem().Set(v.Elem())
	cp.Elem().FieldByName("ErrorHandling").Set(reflect.ValueOf(fn(eh)))
	out, ok := cp.Interface().(MicroflowStatement)
	if !ok {
		return s
	}
	return out
}

type reassignDefinition struct {
	name string
	kind reassignDef
}

// reassignDefinitions returns the variables a statement creates (a loop's
// iterator belongs to its body and is added there).
func reassignDefinitions(s MicroflowStatement) []reassignDefinition {
	var out []reassignDefinition
	add := func(name string, kind reassignDef) {
		if name != "" {
			out = append(out, reassignDefinition{name, kind})
		}
	}
	switch st := s.(type) {
	case *DeclareStmt:
		add(st.Variable, reassignDefOther)
	case *CreateObjectStmt:
		add(st.Variable, reassignDefOther)
	case *CreateListStmt:
		add(st.Variable, reassignDefOther)
	case *RetrieveStmt:
		add(st.Variable, reassignDefOther)
	case *CallJavaActionStmt:
		add(st.OutputVariable, reassignDefCodeCall)
		return out
	case *CallJavaScriptActionStmt:
		add(st.OutputVariable, reassignDefCodeCall)
		return out
	}
	// Every other producer carries its output in a field named OutputVariable.
	v := reflect.ValueOf(s)
	if v.Kind() == reflect.Ptr && !v.IsNil() && v.Elem().Kind() == reflect.Struct {
		if f := v.Elem().FieldByName("OutputVariable"); f.IsValid() && f.Kind() == reflect.String {
			add(f.String(), reassignDefOther)
		}
	}
	return out
}

// RestoreVoidCallReassignments undoes LowerCallReassignments where a callee
// returns nothing, which only a reader with the project or the script's flows
// can tell. A call to a void microflow or nanoflow keeps its output name in
// the model and declares nothing (ako/mxcli#953), so two `$N = call …` to void
// flows build clean (mxbuild 11.13.0) and must stay two calls named $N: the
// lowering would read the inert name in a Change variable (CE0109).
//
// A lowered pair is restored when the call is void (isVoid), or when its
// target has no definition that declares a variable — every other statement
// naming it is itself a void call — and predeclared does not know it either.
// isVoid answers for a microflow or nanoflow call statement; nil means none is
// known to be void. The input is not modified.
func RestoreVoidCallReassignments(body []MicroflowStatement, predeclared func(string) bool, isVoid func(MicroflowStatement) bool) []MicroflowStatement {
	if isVoid == nil {
		isVoid = func(MicroflowStatement) bool { return false }
	}
	if predeclared == nil {
		predeclared = func(string) bool { return false }
	}
	defined := map[string]bool{}
	found := false
	var collect func([]MicroflowStatement)
	collect = func(stmts []MicroflowStatement) {
		for _, s := range stmts {
			if set, ok := s.(*MfSetStmt); ok && set.ReassignedBy != "" {
				found = true
			}
			if !isVoid(s) {
				for _, d := range reassignDefinitions(s) {
					defined[d.name] = true
				}
			}
			for _, nested := range StatementBodies(s) {
				collect(nested)
			}
		}
	}
	collect(body)
	if !found {
		return body
	}
	var restore func([]MicroflowStatement, string) []MicroflowStatement
	restore = func(stmts []MicroflowStatement, _ string) []MicroflowStatement {
		if len(stmts) == 0 {
			return stmts
		}
		out := make([]MicroflowStatement, 0, len(stmts))
		for i := 0; i < len(stmts); i++ {
			s := stmts[i]
			if i+1 < len(stmts) {
				if set, ok := stmts[i+1].(*MfSetStmt); ok && set.ReassignedBy != "" {
					if call := loweredCallFor(s, set); call != nil &&
						(isVoid(s) || !(defined[set.Target] || predeclared(set.Target))) {
						out = append(out, call)
						i++
						continue
					}
				}
			}
			out = append(out, rewriteBodies(s, restore))
		}
		return out
	}
	return restore(body, "")
}

// loweredCallFor returns a copy of call with its output renamed back to set's
// target when set is the Change variable LowerCallReassignments paired with
// it, and nil otherwise.
func loweredCallFor(call MicroflowStatement, set *MfSetStmt) MicroflowStatement {
	v, ok := set.Value.(*VariableExpr)
	if !ok {
		return nil
	}
	switch st := call.(type) {
	case *CallMicroflowStmt:
		if st.OutputVariable == v.Name {
			c := *st
			c.OutputVariable = set.Target
			return &c
		}
	case *CallNanoflowStmt:
		if st.OutputVariable == v.Name {
			c := *st
			c.OutputVariable = set.Target
			return &c
		}
	}
	return nil
}
