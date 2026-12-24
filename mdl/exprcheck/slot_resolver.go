// SPDX-License-Identifier: Apache-2.0

package exprcheck

// staticExpectations maps MDL slot paths to their expected expression type.
// Add a new entry whenever a new MDL statement slot is added to the executor.
// Slot paths mirror the AST node + field name, e.g. "IfStmt.Condition".
var staticExpectations = map[string]SlotConstraint{
	"IfStmt.Condition":    {Kind: KindBoolean},
	"WhileStmt.Condition": {Kind: KindBoolean},
	// A testflow assert passes or fails on a Boolean; a String or an Integer
	// there is CE0117 (check-gap sweep 11 f234 f235, MxBuild 11.18.0).
	"AssertStmt.Expression": {Kind: KindBoolean},
	// A FIND/FILTER predicate is a Boolean expression over the item under test,
	// the same shape as a WHILE condition. Mendix reports a non-Boolean one as
	// CE0117 on the list-operation activity.
	"ListOperation.Condition": {Kind: KindBoolean},
	"RetrieveStmt.LimitExpr":  {Kind: KindInteger},
	"RetrieveStmt.OffsetExpr": {Kind: KindInteger},
	"ChangeItem.Value":        {Kind: KindUnknown, ResolveBy: "AttributeOf:Parent"},
	"CreateItem.Value":        {Kind: KindUnknown, ResolveBy: "AttributeOf:Parent"},
	"ReturnStmt.Value":        {Kind: KindUnknown, ResolveBy: "MicroflowReturn"},
	// Resolved per call site: the adapter qualifies the slot with the called
	// flow and parameter (CallArgumentSlot) and checkCallArgumentKind looks up
	// the parameter's type (ako/mxcli#2096). Nothing resolved it before.
	"CallArgument.Value": {Kind: KindUnknown, ResolveBy: "TargetParameter"},
	"LogStmt.Message":    {Kind: KindString},
	// A log message's template parameter must be a String — Mendix does not
	// coerce here, and a non-String one is CE0117 "Error(s) in expression" on
	// the activity. Measured on 11.13.0: an Integer attribute, an integer
	// literal and an object each fail; a String attribute is clean; and
	// toString(...) around any of them is clean (mendixlabs/mxcli#1043).
	"LogStmt.TemplateParam": {Kind: KindString},
	// The same holds for show message and validation feedback: an Integer or a
	// Decimal attribute there is CE0117, a String attribute is clean (check-gap
	// sweep 12 f236 f237, MxBuild 11.18.0). A variable was refused before, by
	// MDL-TEMPLATE03, which cannot type an attribute path.
	"ShowMessage.TemplateParam":        {Kind: KindString},
	"ValidationFeedback.TemplateParam": {Kind: KindString},
	// The show-message text and the validation-feedback message themselves:
	// an Integer is CE0117, a String clean (check-gap sweep 13 f252 f253).
	"ShowMessage.Text":           {Kind: KindString},
	"ValidationFeedback.Message": {Kind: KindString},
	// The predicate of `all` / `any`, like a find/filter predicate (f246).
	"Aggregate.Predicate": {Kind: KindBoolean},
	// A reduce's initial value has the reduce's declared type, which the
	// adapter hands over as Context.Target (f247).
	"Aggregate.ReduceInitial": {Kind: KindUnknown, ResolveBy: "ReduceType"},
	// A range's offset and amount (check-gap sweep 12 f242-f244).
	"ListOperation.RangeOffset": {Kind: KindInteger},
	"ListOperation.RangeLimit":  {Kind: KindInteger},
	// Send Email (11.13+). Measured on mxbuild 11.15.0-rc.4: an Integer for
	// From, Server Host or Username is CE9528 "The expression for '…' should
	// be of type String."; a String port is CE9528 "should be of type
	// Integer/Long"; an Integer template parameter is CE0117, as for LOG.
	"SendEmailStmt.Address":       {Kind: KindString, Mxbuild: "CE9528 \"The expression for '…' should be of type String\""},
	"SendEmailStmt.Host":          {Kind: KindString, Mxbuild: "CE9528 \"The expression for '…' should be of type String\""},
	"SendEmailStmt.Port":          {Kind: KindInteger, AlsoAccepts: []TypeKind{KindLong}, Mxbuild: "CE9528 \"The expression for 'Server Port' should be of type Integer/Long\""},
	"SendEmailStmt.Credential":    {Kind: KindString, Mxbuild: "CE9528 \"The expression for '…' should be of type String\""},
	"SendEmailStmt.TemplateParam": {Kind: KindString},
	// Metrics activities, measured on mxbuild 11.16.1 (ako/TestApp): a name of
	// 42, a counter value of 1.5, a gauge value of 'abc' and a tag key 1 or
	// value 2 are each CE0117 "Error(s) in expression."; a gauge value of 2
	// (Integer) builds.
	"MeterStmt.Name":         {Kind: KindString, Mxbuild: "CE0117 \"Error(s) in expression.\""},
	"MeterStmt.CounterValue": {Kind: KindInteger, AlsoAccepts: []TypeKind{KindLong}, Mxbuild: "CE0117 \"Error(s) in expression.\""},
	"MeterStmt.GaugeValue":   {Kind: KindDecimal, AlsoAccepts: []TypeKind{KindInteger, KindLong}, Mxbuild: "CE0117 \"Error(s) in expression.\""},
	"MeterStmt.Tag":          {Kind: KindString, Mxbuild: "CE0117 \"Error(s) in expression.\""},
	// Resolved by the adapter, which hands the declared primitive type to the
	// checker as Context.Target (checkTargetKind), not by a slot-path qualifier:
	// DECLARE, SET and RETURN are typed by their own declaration.
	"MfSetStmt.Value":          {Kind: KindUnknown, ResolveBy: "TargetVariable"},
	"DeclareStmt.InitialValue": {Kind: KindUnknown, ResolveBy: "DeclareType"},
}

type defaultSlotResolver struct{}

func DefaultSlotResolver() SlotResolver { return &defaultSlotResolver{} }

func (r *defaultSlotResolver) Expect(path string) (SlotConstraint, bool) {
	sc, ok := staticExpectations[path]
	return sc, ok
}
