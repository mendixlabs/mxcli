// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Flow expressions (ako/mxcli#1432): every expression, XPath constraint and
// variable reference of every object in a microflow, nanoflow or rule, with the
// variables it reads. It is what an unused-variable rule (Studio Pro's CW0094)
// and any "which flows use formatDateTime" rule needs, and the activities table
// cannot hold it: one activity has many expressions (a change action's member
// values, a call's arguments, a log message's template parameters).
//
// The sites are found by walking each object's RAW document, as the member
// refs are, not by a typed case per action: the metamodel marks no property as
// an expression, and a typed walk reaches only the actions someone wrote a case
// for. Which keys are which was measured on 3,092 Studio Pro-authored flows
// (TestApp and PedApp):
//
//   - an expression sits under Expression, Argument, Value, InitialValue or
//     ReturnValue, or a key ending in Expression (LimitExpression,
//     TimeOutExpression); an XPath constraint under XpathConstraint. Any other
//     string with a `$Var` token outside a string literal is recorded as an
//     expression too, so a site this list has not met still counts as a read —
//     except Caption and Documentation: a split's caption often reads
//     "$Order/Total > 10" and is not evaluated.
//   - a variable is named bare under a key ending in VariableName or Variable,
//     or ListName (a list operation's input), except the keys that DEFINE one:
//     VariableName, ResultVariableName, OutputVariableName, ReturnVariableName.
//     Matching every string against the declared names instead would also hit
//     an aggregate's function "Count" and an external action's ParameterName.

// flowExpressionKeys are the keys that hold an expression, measured.
var flowExpressionKeys = map[string]bool{
	"Expression": true, "Argument": true, "Value": true, "InitialValue": true, "ReturnValue": true,
}

// flowDefiningKeys name the variable an object defines, not one it reads.
var flowDefiningKeys = map[string]bool{
	"VariableName": true, "ResultVariableName": true, "OutputVariableName": true, "ReturnVariableName": true,
}

// flowProseKeys are text for people, never evaluated.
var flowProseKeys = map[string]bool{"Caption": true, "Documentation": true}

// flowExpression is one row of flow_expressions.
type flowExpression struct {
	ActivityID string
	OwnerType  string // $Type holding the string, e.g. Microflows$ChangeActionItem
	Property   string // its key, e.g. Value
	Kind       string // expression, xpath or variable
	Text       string
	Variables  []string // variables read, without $, sorted and unique
}

// flowExpressionsInDoc walks every object of a flow, a loop's body included.
// It reads the raw document rather than decoding it: decoding every flow into
// a bson.D tree was most of the pass's cost.
func flowExpressionsInDoc(doc bson.Raw) []flowExpression {
	var out []flowExpression
	var objects func(collection bson.RawValue)
	objects = func(collection bson.RawValue) {
		oc, ok := collection.DocumentOK()
		if !ok {
			return
		}
		list, ok := oc.Lookup("Objects").ArrayOK()
		if !ok {
			return
		}
		values, _ := list.Values()
		for _, o := range values {
			obj, ok := o.DocumentOK() // skips the list-kind marker
			if !ok {
				continue
			}
			id := rawBsonID(obj.Lookup("$ID"))
			if id == "" {
				continue
			}
			// A loop's body is its own objects, each with its own rows.
			objects(obj.Lookup("ObjectCollection"))
			walkObjectStrings(o, "", "", func(owner, key, v string) {
				if row, ok := classifyFlowString(owner, key, v); ok {
					row.ActivityID = id
					out = append(out, row)
				}
			})
		}
	}
	objects(doc.Lookup("ObjectCollection"))
	return out
}

// rawBsonID formats a stored $ID (a binary GUID, or a string).
func rawBsonID(v bson.RawValue) string {
	if _, data, ok := v.BinaryOK(); ok {
		return formatGUID(data)
	}
	s, _ := v.StringValueOK()
	return s
}

// walkObjectStrings calls fn for every string in v with the $Type that holds
// it and its key, without entering a nested ObjectCollection (a loop's body).
func walkObjectStrings(v bson.RawValue, owner, key string, fn func(owner, key, value string)) {
	switch v.Type {
	case bson.TypeString:
		fn(owner, key, v.StringValue())
	case bson.TypeEmbeddedDocument:
		d := v.Document()
		typ := owner
		if s, ok := d.Lookup("$Type").StringValueOK(); ok {
			typ = s
		}
		elems, _ := d.Elements()
		for _, e := range elems {
			k := e.Key()
			if k == "$Type" || k == "$ID" || k == "ObjectCollection" {
				continue
			}
			walkObjectStrings(e.Value(), typ, k, fn)
		}
	case bson.TypeArray:
		values, _ := v.Array().Values()
		for _, x := range values {
			walkObjectStrings(x, owner, key, fn)
		}
	}
}

// classifyFlowString decides whether a string of a flow object is a read, and
// of which kind.
func classifyFlowString(owner, key, v string) (flowExpression, bool) {
	if v == "" || flowProseKeys[key] {
		return flowExpression{}, false
	}
	row := flowExpression{OwnerType: owner, Property: key, Text: v}
	switch {
	case key == "XpathConstraint":
		row.Kind = "xpath"
		row.Variables = expressionVariables(v)
	case flowExpressionKeys[key] || strings.HasSuffix(key, "Expression"):
		row.Kind = "expression"
		row.Variables = expressionVariables(v)
	case flowDefiningKeys[key]:
		return flowExpression{}, false
	case strings.HasSuffix(key, "VariableName") || strings.HasSuffix(key, "Variable") || key == "ListName":
		row.Kind = "variable"
		row.Variables = []string{v}
	default:
		vars := expressionVariables(v)
		if len(vars) == 0 {
			return flowExpression{}, false
		}
		row.Kind = "expression"
		row.Variables = vars
	}
	return row, true
}

// expressionVariables returns the `$Name` tokens of a Mendix expression or
// XPath, without `$`, sorted and unique. Text inside a string literal ('…',
// with ” as an escaped quote) is skipped: '$5 off' reads no variable.
func expressionVariables(s string) []string {
	seen := map[string]bool{}
	var out []string
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' {
			if inString && i+1 < len(s) && s[i+1] == '\'' {
				i++ // '' inside a literal
				continue
			}
			inString = !inString
			continue
		}
		if inString || c != '$' {
			continue
		}
		j := i + 1
		for j < len(s) && isIdentByte(s[j], j == i+1) {
			j++
		}
		if j > i+1 {
			name := s[i+1 : j]
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
		i = j - 1
	}
	sort.Strings(out)
	return out
}

func isIdentByte(c byte, first bool) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (!first && c >= '0' && c <= '9')
}

// flowUnitTypes are the documents whose objects are walked.
var flowUnitTypes = []string{"Microflows$Microflow", "Microflows$Nanoflow", "Microflows$Rule", "Microflows$Testflow"}

// flowExprColumns is the column list of one flow_expressions_data row.
const flowExprColumns = `(Id, ActivityId, MicroflowId, MicroflowQualifiedName, ModuleName,
	Ordinal, OwnerType, Property, Kind, Text, Variables, ProjectId, SnapshotId)`

// flowExprBatch is the most rows one INSERT writes: one statement per flow
// instead of one per row.
const flowExprBatch = 32

// buildFlowExpressions fills flow_expressions (full catalog only).
func (b *Builder) buildFlowExpressions() error {
	if !b.fullMode {
		return nil
	}
	stmts := map[int]*Stmt{}
	defer func() {
		for _, st := range stmts {
			st.Close()
		}
	}()
	insert := func(args []any) error {
		n := len(args) / 13
		st := stmts[n]
		if st == nil {
			var sb strings.Builder
			sb.WriteString("INSERT INTO flow_expressions_data " + flowExprColumns + " VALUES ")
			for i := 0; i < n; i++ {
				if i > 0 {
					sb.WriteString(", ")
				}
				sb.WriteString("(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
			}
			var err error
			if st, err = b.tx.Prepare(sb.String()); err != nil {
				return err
			}
			stmts[n] = st
		}
		_, err := st.Exec(args...)
		return err
	}
	projectID, snapshotID := b.snapshotMeta()

	count := 0
	args := make([]any, 0, 13*flowExprBatch)
	for _, unitType := range flowUnitTypes {
		units, err := b.lister().ListRawUnitsByType(unitType)
		if err != nil {
			continue
		}
		for _, u := range units {
			if u.Type != unitType || len(u.Contents) == 0 || !b.ownRows(string(u.ID)) {
				continue
			}
			doc := bson.Raw(u.Contents)
			name, _ := doc.Lookup("Name").StringValueOK()
			if name == "" {
				continue
			}
			moduleName := b.hierarchy.getModuleName(b.hierarchy.findModuleID(u.ContainerID))
			qn := moduleName + "." + name
			for i, e := range flowExpressionsInDoc(doc) {
				vars := e.Variables
				if vars == nil {
					vars = []string{}
				}
				varsJSON, _ := json.Marshal(vars)
				args = append(args, string(u.ID)+"#"+strconv.Itoa(i), e.ActivityID, string(u.ID), qn, moduleName,
					i, e.OwnerType, e.Property, e.Kind, e.Text, string(varsJSON), projectID, snapshotID)
				count++
				if len(args) == cap(args) {
					if err := insert(args); err != nil {
						return err
					}
					args = args[:0]
				}
			}
			// A flow's rows are written while it owns them.
			if len(args) > 0 {
				if err := insert(args); err != nil {
					return err
				}
				args = args[:0]
			}
		}
		b.disown()
	}
	b.report("Flow expressions", count)
	return nil
}
