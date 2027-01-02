// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	exprhints "github.com/mendixlabs/mxcli/mdl/exprcheck/hints"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

type CheckAdapter struct {
	parser  exprcheck.Parser
	slots   exprcheck.SlotResolver
	catalog exprcheck.CatalogReader
	source  func(ast.Expression) string
	// assoc is the catalog when it can also answer association questions; the
	// interface does not require it, so this is nil for a reader that cannot.
	assoc associationResolver
	// entities and kinds are set for the duration of one flow's walk.
	entities exprcheck.EntityScope
	kinds    exprcheck.Scope
	// returnKind is the primitive type the flow under walk returns, or
	// KindUnknown; a RETURN is checked against it.
	returnKind exprcheck.TypeKind
	// returnRef names the enumeration when returnKind is KindEnumeration.
	returnRef string
	// client is set for the duration of a nanoflow's walk: its built-ins are
	// typed by the client signatures (ako/mxcli#3219).
	client bool
	// callResult types the output variable of a call statement (a microflow,
	// nanoflow or Java action call), or KindUnknown (ako/mxcli#2464).
	callResult func(ast.MicroflowStatement) exprcheck.TypeKind
}

// Option configures a CheckAdapter.
type Option func(*CheckAdapter)

// WithSourceFunc supplies the function that recovers an expression's source
// text.
//
// The default reads only ast.SourceExpr, which the visitor produces for some
// slots and not others: measured on a create-and-change microflow, the CREATE's
// value arrived as a SourceExpr and the CHANGE's as a bare LiteralExpr, so half
// the enum-literal mistakes in one flow were invisible. Callers that can render
// an expression back to text — mdl/executor has expressionToString — should pass
// it in so coverage does not depend on which slot the visitor happened to wrap.
func WithSourceFunc(f func(ast.Expression) string) Option {
	return func(c *CheckAdapter) {
		if f != nil {
			c.source = f
		}
	}
}

// WithCallResultKinds types the output variable of a call statement, so a
// called flow's or Java action's result is checked where it is used: `$Guid =
// call java action …getGUID(…)` (Integer) assigned to a String attribute was
// unchecked because $Guid was Unknown (ako/mxcli#2464).
func WithCallResultKinds(f func(ast.MicroflowStatement) exprcheck.TypeKind) Option {
	return func(c *CheckAdapter) { c.callResult = f }
}

func NewCheckAdapter(cat exprcheck.CatalogReader, opts ...Option) *CheckAdapter {
	c := &CheckAdapter{
		parser:  exprcheck.NewParser(),
		slots:   exprcheck.DefaultSlotResolver(),
		catalog: cat,
		source:  exprSource,
	}
	// Association traversal is optional: CatalogReader does not require it, so a
	// reader that cannot answer it simply leaves multi-hop paths unresolved.
	if ar, ok := cat.(associationResolver); ok {
		c.assoc = ar
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type Result struct {
	Hints []exprcheck.Hint
}

func (c *CheckAdapter) CheckMicroflow(stmt *ast.CreateMicroflowStmt) *Result {
	r := &Result{}
	if stmt == nil {
		return r
	}
	c.returnKind, c.returnRef = c.declaredTarget(returnDataType(stmt.ReturnType))
	c.walkFlow(stmt.Body, stmt.Parameters, stmt.Name.String(), r)
	return r
}

// CheckNanoflow checks a nanoflow's expressions.
//
// A nanoflow's body is the same []ast.MicroflowStatement, and every rule here
// is about expressions rather than about which activities are legal, so the two
// share one walk. Giving nanoflows their own entry point rather than leaving
// callers to reach for CheckMicroflow keeps the asymmetry from looking
// deliberate.
func (c *CheckAdapter) CheckNanoflow(stmt *ast.CreateNanoflowStmt) *Result {
	r := &Result{}
	if stmt == nil {
		return r
	}
	c.returnKind, c.returnRef = c.declaredTarget(returnDataType(stmt.ReturnType))
	c.client = true
	defer func() { c.client = false }()
	c.walkFlow(stmt.Body, stmt.Parameters, stmt.Name.String(), r)
	return r
}

// CheckTestflow checks a testflow's expressions. A testflow takes no
// parameters and returns nothing; its own activity, assert, decides on a
// Boolean (check-gap sweep 11 f234 f235: a String or an Integer there is
// CE0117 on MxBuild 11.18.0, and a comparison is clean).
func (c *CheckAdapter) CheckTestflow(stmt *ast.CreateTestflowStmt) *Result {
	r := &Result{}
	if stmt == nil {
		return r
	}
	c.returnKind, c.returnRef = exprcheck.KindUnknown, ""
	c.walkFlow(stmt.Body, nil, stmt.Name.String(), r)
	return r
}

// walkFlow checks one flow's expressions with its variables typed.
//
// The variable→entity map used to be built here and used only to label a
// CHANGE's slot path; it was never handed to the checker, so `$obj/Attr` had
// nothing to resolve against and every rule that depends on an attribute path
// stayed quiet. It is now the EntityScope for the whole walk, and the primitive
// half is the Scope beside it — a locally declared String was Unknown until
// then, and a rule that needs both operands typed (E004) stayed quiet on the
// most ordinary shape in the language (mendixlabs/mxcli#1100).
func (c *CheckAdapter) walkFlow(body []ast.MicroflowStatement, params []ast.MicroflowParam, mf string, r *Result) {
	scope := buildFlowScope(body, params, c.assoc)
	if c.callResult != nil {
		scope.recordCallResults(body, c.callResult)
	}
	var attrKind func(entity, attr string) (exprcheck.TypeKind, bool)
	if c.catalog != nil {
		attrKind = c.catalog.AttributeKind
	}
	scope.recordAggregates(body, attrKind)
	c.entities = entityScope{vars: scope.entities, assoc: c.assoc}
	c.kinds = kindScope(scope.kinds)
	defer func() { c.entities, c.kinds, c.returnKind, c.returnRef = nil, nil, exprcheck.KindUnknown, "" }()
	c.walkBodyWithScope(body, mf, scope.entities, r)
}

func (c *CheckAdapter) walkBodyWithScope(body []ast.MicroflowStatement, mf string, scope map[string]string, r *Result) {
	for _, s := range body {
		switch n := s.(type) {
		case *ast.IfStmt:
			c.checkExpr(n.Condition, "IfStmt.Condition", mf, r)
			c.walkBodyWithScope(n.ThenBody, mf, scope, r)
			c.walkBodyWithScope(n.ElseBody, mf, scope, r)
		case *ast.WhileStmt:
			c.checkExpr(n.Condition, "WhileStmt.Condition", mf, r)
			c.walkBodyWithScope(n.Body, mf, scope, r)
		case *ast.AssertStmt:
			c.checkExpr(n.Expression, "AssertStmt.Expression", mf, r)
		case *ast.LoopStmt:
			c.walkBodyWithScope(n.Body, mf, scope, r)
		case *ast.RetrieveStmt:
			// A Custom range's limit and offset are Integers: a String there is
			// CE0117, and an Integer variable is clean (check-gap f205, measured
			// on MxBuild 11.16.1). They are kept as text, not an Expression.
			c.checkSourceAs(n.Limit, "RetrieveStmt.Limit", mf, exprcheck.KindInteger, r)
			c.checkSourceAs(n.Offset, "RetrieveStmt.Offset", mf, exprcheck.KindInteger, r)
		case *ast.ListOperationStmt:
			c.checkListOperationCondition(n, mf, scope, r)
			if n.Operation == ast.ListOpRange {
				// A range's offset and amount are Integers: a String or a
				// Decimal is CE0117 (check-gap sweep 12 f242-f244, MxBuild 11.18.0).
				c.checkExpr(n.OffsetExpr, "ListOperation.RangeOffset", mf, r)
				c.checkExpr(n.LimitExpr, "ListOperation.RangeLimit", mf, r)
			}
		case *ast.AggregateListStmt:
			c.checkAggregate(n, mf, scope, r)
		case *ast.ShowMessageStmt:
			// The text itself must be a String, as its arguments must: an
			// Integer is CE0117 (check-gap sweep 13 f252, MxBuild 11.18.0).
			c.checkExpr(n.Message, "ShowMessage.Text", mf, r)
			for _, a := range n.TemplateArgs {
				c.checkExpr(a, "ShowMessage.TemplateParam", mf, r)
			}
		case *ast.ValidationFeedbackStmt:
			// check-gap sweep 13 f253: an Integer attribute as the message is CE0117.
			c.checkExpr(n.Message, "ValidationFeedback.Message", mf, r)
			for _, a := range n.TemplateArgs {
				c.checkExpr(a, "ValidationFeedback.TemplateParam", mf, r)
			}
		case *ast.ReturnStmt:
			c.checkExprAsRef(n.Value, "ReturnStmt.Value", mf, c.returnKind, c.returnRef, r)
		case *ast.DeclareStmt:
			k, ref := c.declaredTarget(&n.Type)
			c.checkExprAsRef(n.InitialValue, "DeclareStmt.InitialValue", mf, k, ref, r)
		case *ast.MfSetStmt:
			c.checkExprAs(n.Value, "MfSetStmt.Value", mf, c.setTargetKind(n.Target), r)
		case *ast.LogStmt:
			c.checkExpr(n.Message, "LogStmt.Message", mf, r)
			// The template parameters were not walked at all, so a non-String
			// one reached mxbuild as CE0117 (mendixlabs/mxcli#1043).
			for _, tp := range n.Template {
				c.checkExpr(tp.Value, "LogStmt.TemplateParam", mf, r)
			}
		case *ast.CreateObjectStmt:
			entityQN := n.EntityType.String()
			for _, ci := range n.Changes {
				slot := "CreateItem.Value:" + entityQN + "." + ci.Attribute
				c.checkExpr(ci.Value, slot, mf, r)
			}
		case *ast.ChangeObjectStmt:
			entityQN := scope[n.Variable]
			for _, ci := range n.Changes {
				slot := "ChangeItem.Value"
				if entityQN != "" {
					slot = "ChangeItem.Value:" + entityQN + "." + ci.Attribute
				}
				c.checkExpr(ci.Value, slot, mf, r)
			}
		case *ast.CallMicroflowStmt:
			// The slot names the parameter the argument is passed to, so the
			// checker can resolve its type ("TargetParameter") the way a
			// CHANGE member names its attribute (ako/mxcli#2096).
			for _, a := range n.Arguments {
				c.checkExpr(a.Value, exprcheck.CallArgumentSlot(n.MicroflowName.String(), a.Name), mf, r)
			}
		case *ast.ShowPageStmt:
			// A page's primitive and enumeration parameters are declared under
			// ShowPageArgumentFlow, so its arguments meet the call-argument
			// rule (ako/mxcli#3399); an undeclared page leaves them unchecked.
			if n.PageName.Module != "" {
				for _, a := range n.Arguments {
					c.checkExpr(a.Value, exprcheck.CallArgumentSlot(ShowPageArgumentFlow(n.PageName.String()), a.ParamName), mf, r)
				}
			}
		case *ast.CallNanoflowStmt:
			for _, a := range n.Arguments {
				c.checkExpr(a.Value, exprcheck.CallArgumentSlot(n.NanoflowName.String(), a.Name), mf, r)
			}
		case *ast.CallJavaScriptActionStmt:
			// Declared the same way as a Java action's (check-gap f84).
			for _, a := range n.Arguments {
				c.checkExpr(a.Value, exprcheck.CallArgumentSlot(n.ActionName.String(), a.Name), mf, r)
			}
		case *ast.CallJavaActionStmt:
			// The executor declares a Java action's primitive parameters as a
			// flow's (declareJavaActionParams), so the call-argument matrix
			// applies here too (check-gap f62). A text-template argument is
			// not an expression of the parameter's type.
			for _, a := range n.Arguments {
				if len(a.TemplateParams) > 0 {
					continue
				}
				c.checkExpr(a.Value, exprcheck.CallArgumentSlot(n.ActionName.String(), a.Name), mf, r)
			}
		case *ast.SendEmailStmt:
			c.checkSendEmail(n, mf, r)
		case *ast.IncrementCounterStmt:
			c.checkMeter(n.Name, n.By, "MeterStmt.CounterValue", n.Tags, mf, r)
		case *ast.SetGaugeStmt:
			c.checkMeter(n.Name, n.Value, "MeterStmt.GaugeValue", n.Tags, mf, r)
		case *ast.RestCallStmt:
			// A binary body sends the bytes of a Binary expression: Studio Pro
			// stores a FileDocument's Contents there. The object itself
			// passed check and exec and failed the build with CE0117
			// (mendixlabs/mxcli#1897).
			if n.Body != nil && n.Body.Type == ast.RestBodyBinary && n.Body.Template != nil {
				c.checkExprAs(n.Body.Template, exprcheck.BinaryBodySlot, mf, exprcheck.KindBinary, r)
			}
			// The timeout is a whole number of seconds: a Decimal or a String
			// passed check and exec and failed the build with CE0233
			// (ako/mxcli#3093).
			if n.Timeout != nil {
				c.checkExprAs(n.Timeout, exprcheck.RestCallTimeoutSlot, mf, exprcheck.KindInteger, r)
			}
		}
		// A custom ON ERROR body is a block of ordinary statements and its
		// expressions are as checkable as any other. It was not walked at all,
		// so moving a statement into a handler exempted it from every rule. It
		// is walked after the statement that carries it, which is when it runs.
		if eb := errorHandlerBody(s); eb != nil {
			c.walkBodyWithScope(eb, mf, scope, r)
		}
	}
}

// checkListOperationCondition checks a FIND/FILTER predicate with
// $currentObject bound to the element type of the list under test.
//
// The predicate is block-scoped in the same way a loop body is: $currentObject
// exists only inside it, and it is named per statement rather than once per
// flow — two FILTERs over different lists in one microflow mean two different
// entities — so the binding is made for the duration of this one expression
// rather than folded into the flow scope.
//
// A BARE attribute name in the predicate (`FILTER($L, Status = 'Open')`, the
// spelling the skills recommend) still resolves to nothing: the parser reads it
// as a variable, not as an attribute of the item. That gap is deliberate here —
// binding bare names to the element entity would change what a bare identifier
// means everywhere in an expression, which is a larger decision than this one.
//
// A KNOWN element entity is the condition for checking at all, not just for
// binding $currentObject. `set $At = find($Hay, $Needle)` is Mendix's STRING
// find, and the visitor still builds it as a ListOperationStmt — the ambiguity
// is resolved later, in the flow builder, by looking at whether the input is a
// declared String (mdl-examples/bug-tests/ledger-63-string-find.mdl). Checking
// its second argument as a predicate reported the needle as a non-Boolean, on a
// script that builds at 0 errors. Requiring the entity applies the same
// disambiguation the builder already makes.
func (c *CheckAdapter) checkListOperationCondition(n *ast.ListOperationStmt, mf string, scope map[string]string, r *Result) {
	if n.Condition == nil {
		return
	}
	if n.Operation != ast.ListOpFind && n.Operation != ast.ListOpFilter {
		return
	}
	elem := scope[strings.TrimPrefix(n.InputVariable, "$")]
	if elem == "" {
		return
	}
	vars := make(map[string]string, len(scope)+1)
	for k, v := range scope {
		vars[k] = v
	}
	vars["currentObject"] = elem
	saved := c.entities
	c.entities = entityScope{vars: vars, assoc: c.assoc}
	c.checkExpr(c.anchorBareAttributes(n.Condition, elem), "ListOperation.Condition", mf, r)
	c.entities = saved
}

// checkAggregate types the two aggregate expressions mxbuild judges by kind
// (check-gap sweep 13, MxBuild 11.18.0): the predicate of `all` / `any`, a
// Boolean over the item under test like a find/filter predicate (an Integer
// attribute there is CE0117, f246), and the initial value of a `reduce`, which
// must be of the type the reduce returns (a String for an Integer is CE0117,
// f247). The other aggregates' expressions are flowMemberRefs'.
func (c *CheckAdapter) checkAggregate(n *ast.AggregateListStmt, mf string, scope map[string]string, r *Result) {
	switch n.Operation {
	case ast.AggregateAll, ast.AggregateAny:
		if !n.IsExpression || n.Expression == nil {
			return
		}
		elem := scope[strings.TrimPrefix(n.InputVariable, "$")]
		if elem == "" {
			return
		}
		vars := make(map[string]string, len(scope)+1)
		for k, v := range scope {
			vars[k] = v
		}
		vars["currentObject"] = elem
		saved := c.entities
		c.entities = entityScope{vars: vars, assoc: c.assoc}
		c.checkExpr(c.anchorBareAttributes(n.Expression, elem), "Aggregate.Predicate", mf, r)
		c.entities = saved
	case ast.AggregateReduce:
		if n.InitialValue == nil || n.ReturnType == nil {
			return
		}
		k, ref := c.declaredTarget(n.ReturnType)
		c.checkExprAsRef(n.InitialValue, "Aggregate.ReduceInitial", mf, k, ref, r)
	}
}

// anchorBareAttributes rewrites a bare attribute name in a FIND/FILTER
// predicate to `$currentObject/<Attr>`, as exec does when it writes the
// activity (qualifyIteratorAttributes). Judged as written, a bare name has no
// kind, so `filter $L where Qty` (an Integer attribute) passed, and MxBuild
// 11.18.0 refused it with CE0117 (check-gap sweep 12 f241); a bare Boolean
// attribute there is clean. Only a name the catalog knows as an attribute of
// the element entity is anchored. The copy is for checking only, so a
// SourceExpr's text is dropped in favour of the rewritten tree.
func (c *CheckAdapter) anchorBareAttributes(cond ast.Expression, elem string) ast.Expression {
	if c.catalog == nil || cond == nil {
		return cond
	}
	var rewrite func(ast.Expression) ast.Expression
	rewrite = func(e ast.Expression) ast.Expression {
		switch n := e.(type) {
		case *ast.IdentifierExpr:
			if _, ok := c.catalog.AttributeKind(elem, n.Name); !ok {
				return n
			}
			return &ast.AttributePathExpr{
				Variable: "currentObject",
				Path:     []string{n.Name},
				Segments: []ast.PathSegment{{Name: n.Name, Separator: "/"}},
			}
		case *ast.BinaryExpr:
			return &ast.BinaryExpr{Left: rewrite(n.Left), Operator: n.Operator, Right: rewrite(n.Right)}
		case *ast.UnaryExpr:
			return &ast.UnaryExpr{Operator: n.Operator, Operand: rewrite(n.Operand)}
		case *ast.ParenExpr:
			return &ast.ParenExpr{Inner: rewrite(n.Inner)}
		case *ast.FunctionCallExpr:
			args := make([]ast.Expression, len(n.Arguments))
			for i, a := range n.Arguments {
				args[i] = rewrite(a)
			}
			return &ast.FunctionCallExpr{Name: n.Name, Arguments: args}
		case *ast.IfThenElseExpr:
			return &ast.IfThenElseExpr{Condition: rewrite(n.Condition), ThenExpr: rewrite(n.ThenExpr), ElseExpr: rewrite(n.ElseExpr)}
		case *ast.SourceExpr:
			inner := rewrite(n.Expression)
			if inner == n.Expression {
				return n
			}
			return inner
		}
		return e
	}
	return rewrite(cond)
}

func (c *CheckAdapter) checkExpr(expr ast.Expression, slot, mf string, r *Result) {
	c.checkExprAs(expr, slot, mf, exprcheck.KindUnknown, r)
}

// checkExprAs is checkExpr for a position whose type is declared elsewhere — a
// DECLARE, a SET, a RETURN. target is the primitive kind the expression must
// have, or KindUnknown when there is none to check against.
func (c *CheckAdapter) checkExprAs(expr ast.Expression, slot, mf string, target exprcheck.TypeKind, r *Result) {
	c.checkExprAsRef(expr, slot, mf, target, "", r)
}

// checkSourceAs is checkExprAs for a position the AST keeps as source text.
func (c *CheckAdapter) checkSourceAs(src, slot, mf string, target exprcheck.TypeKind, r *Result) {
	src = strings.TrimSpace(src)
	if src == "" {
		return
	}
	_, hints := c.parser.Parse(src, exprcheck.Context{
		SlotPath:  slot,
		Microflow: mf,
		Slots:     c.slots,
		Catalog:   c.catalog,
		Entities:  c.entities,
		Scope:     c.kinds,
		Target:    target,
		Client:    c.client,
	})
	r.Hints = append(r.Hints, hints...)
}

// checkExprAsRef is checkExprAs with the enumeration an Enumeration target
// holds, when it is known.
func (c *CheckAdapter) checkExprAsRef(expr ast.Expression, slot, mf string, target exprcheck.TypeKind, targetRef string, r *Result) {
	// The captured source can carry the trailing layout of the statement it was
	// lifted from ("'Open'\n  "), which the lexer would then have to recover
	// from. Trim before parsing rather than teaching every rule about it.
	src := strings.TrimSpace(c.source(expr))
	if src == "" {
		return
	}
	_, hints := c.parser.Parse(src, exprcheck.Context{
		SlotPath:  slot,
		Microflow: mf,
		Slots:     c.slots,
		Catalog:   c.catalog,
		Entities:  c.entities,
		Scope:     c.kinds,
		Target:    target,
		TargetRef: targetRef,
		Client:    c.client,
	})
	r.Hints = append(r.Hints, hints...)
}

func exprSource(expr ast.Expression) string {
	if se, ok := expr.(*ast.SourceExpr); ok {
		return se.Source
	}
	return ""
}

func (r *Result) AsViolations() []linter.Violation {
	out := make([]linter.Violation, 0, len(r.Hints))
	for _, h := range r.Hints {
		out = append(out, linter.Violation{
			RuleID:     h.Code,
			Severity:   mapSeverity(h.Severity),
			Message:    h.Problem,
			Suggestion: h.Fix,
			Location: linter.Location{
				DocumentType: "microflow",
				DocumentName: h.Where.Microflow,
			},
		})
	}
	return out
}

func mapSeverity(s exprhints.Severity) linter.Severity {
	switch s {
	case exprhints.SeverityError:
		return linter.SeverityError
	case exprhints.SeverityWarning:
		return linter.SeverityWarning
	case exprhints.SeverityInfo:
		return linter.SeverityInfo
	}
	return linter.SeverityHint
}

// checkSendEmail checks each SEND EMAIL expression against the type mxbuild
// requires for that field. A non-literal subject or body is stored as the one
// parameter of a `{1}` template, so it is checked as a template parameter.
func (c *CheckAdapter) checkSendEmail(n *ast.SendEmailStmt, mf string, r *Result) {
	for _, e := range []ast.Expression{n.From, n.To, n.Cc, n.Bcc} {
		if e != nil {
			c.checkExpr(e, "SendEmailStmt.Address", mf, r)
		}
	}
	for _, t := range []*ast.EmailTemplateClause{&n.Subject, n.BodyText, n.BodyHTML} {
		if t == nil {
			continue
		}
		if lit, ok := t.Text.(*ast.LiteralExpr); t.Text != nil && (!ok || lit.Kind != ast.LiteralString) && len(t.Params) == 0 {
			c.checkExpr(t.Text, "SendEmailStmt.TemplateParam", mf, r)
		}
		for _, p := range t.Params {
			c.checkExpr(p.Value, "SendEmailStmt.TemplateParam", mf, r)
		}
	}
	if n.Host != nil {
		c.checkExpr(n.Host, "SendEmailStmt.Host", mf, r)
	}
	if n.Port != nil {
		c.checkExpr(n.Port, "SendEmailStmt.Port", mf, r)
	}
	if n.Auth != nil {
		c.checkExpr(n.Auth.Username, "SendEmailStmt.Credential", mf, r)
		c.checkExpr(n.Auth.Password, "SendEmailStmt.Credential", mf, r)
	}
}

// checkMeter checks a metrics activity's name, value and tags against the types
// mxbuild requires (CE0117 otherwise).
func (c *CheckAdapter) checkMeter(name, value ast.Expression, valueSlot string, tags []ast.MeterTag, mf string, r *Result) {
	if name != nil {
		c.checkExpr(name, "MeterStmt.Name", mf, r)
	}
	if value != nil {
		c.checkExpr(value, valueSlot, mf, r)
	}
	for _, t := range tags {
		if t.Key != nil {
			c.checkExpr(t.Key, "MeterStmt.Tag", mf, r)
		}
		if t.Value != nil {
			c.checkExpr(t.Value, "MeterStmt.Tag", mf, r)
		}
	}
}

// primitiveTarget is the kind an expression must have to be stored in, or
// returned as, a value of type t — for the six primitives only. An enumeration,
// an entity, a list or anything unusual is KindUnknown, which checks nothing:
// those need the catalog, and a wrong answer here blocks a script that builds.
// The mapping is exact on purpose (no AutoNumber, no Date): only the six
// spellings measured on MxBuild are checked.
func primitiveTarget(t *ast.DataType) exprcheck.TypeKind {
	if t == nil || t.EntityRef != nil || t.EnumRef != nil {
		return exprcheck.KindUnknown
	}
	switch t.Kind {
	case ast.TypeString:
		return exprcheck.KindString
	case ast.TypeInteger:
		return exprcheck.KindInteger
	case ast.TypeLong:
		return exprcheck.KindLong
	case ast.TypeDecimal:
		return exprcheck.KindDecimal
	case ast.TypeBoolean:
		return exprcheck.KindBoolean
	case ast.TypeDateTime:
		return exprcheck.KindDateTime
	}
	return exprcheck.KindUnknown
}

// declaredTarget is primitiveTarget plus an enumeration (ako/mxcli#3092): the
// kind and enumeration name of a DECLARE or a flow's return type written as an
// enumeration. A bare qualified name parses as TypeEnumeration too and may be
// an entity, so it counts only when written `enum M.E` (ExplicitEnum) or when
// the catalog knows M.E as an enumeration — a microflow signature's `enum`
// does not set ExplicitEnum. The name is returned only when the catalog knows
// it, so a fix never names an enumeration that does not exist yet.
func (c *CheckAdapter) declaredTarget(t *ast.DataType) (exprcheck.TypeKind, string) {
	if t == nil || t.Kind != ast.TypeEnumeration || t.EnumRef == nil || t.EntityRef != nil {
		return primitiveTarget(t), ""
	}
	qn := t.EnumRef.String()
	known := false
	if c.catalog != nil {
		_, known = c.catalog.EnumCases(qn)
	}
	switch {
	case known:
		return exprcheck.KindEnumeration, qn
	case t.ExplicitEnum:
		return exprcheck.KindEnumeration, ""
	}
	return exprcheck.KindUnknown, ""
}

func returnDataType(rt *ast.MicroflowReturnType) *ast.DataType {
	if rt == nil {
		return nil
	}
	return &rt.Type
}

// setTargetKind is the declared primitive kind of the variable a SET assigns.
// An attribute path (`$Order/Status`) is typed by the attribute, which the
// CHANGE slots own, and a variable the scope cannot type is silence.
func (c *CheckAdapter) setTargetKind(target string) exprcheck.TypeKind {
	name := strings.TrimPrefix(target, "$")
	if name == "" || strings.Contains(name, "/") || c.kinds == nil {
		return exprcheck.KindUnknown
	}
	k, ok := c.kinds.Lookup(name)
	if !ok {
		return exprcheck.KindUnknown
	}
	return k
}

// ShowPageArgumentFlow is the name a page's parameters are declared under in
// the catalog reader's flow-parameter table. It cannot collide with a flow's
// qualified name, and it reads as the subject of the call-argument message:
// "Parameter $Tab of page Tx.OrdPage is a String …".
func ShowPageArgumentFlow(pageQN string) string { return "page " + pageQN }
