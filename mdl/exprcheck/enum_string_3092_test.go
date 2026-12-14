// SPDX-License-Identifier: Apache-2.0

package exprcheck

import "testing"

// ako/mxcli#3092 (mendixlabs/mxcli#2154): E001 (an enumeration against a
// string literal) fired only when the enumeration side was an attribute path,
// and nothing typed a String moved into or out of an enumeration. Measured with
// mx check on a blank Mendix 11.14.0 app, one microflow each, all CE0117:
//
//	if $St = 'Completed' ...                      ($St: enum System.EventStatus)
//	declare $E enum System.EventStatus = 'Completed'
//	return 'Completed'                            (flow returns enum System.EventStatus)
//	change $SEI (Status = $Str)                   ($Str: String)
//	declare $S String = $SEI/Status
//
// Controls, clean: `$St = System.EventStatus.Completed`, and
// `change $SEI (Status = 'Completed')` — exec rewrites a bare literal member
// value to the qualified value, so that one must stay E009-free here.

func enum3092Ctx(slot string, target TypeKind, targetRef string) Context {
	return Context{
		SlotPath: slot,
		Slots:    DefaultSlotResolver(),
		Catalog: lookupCatalog{
			kinds: map[string]TypeKind{"System.ScheduledEventInformation|Status": KindEnumeration},
			enums: map[string]string{"System.ScheduledEventInformation|Status": "System.EventStatus"},
			cases: map[string][]string{"System.EventStatus": {"Running", "Completed", "Error"}},
		},
		// An enum-typed parameter is recorded in the entity scope by its
		// enumeration's name; the kind scope does not say which (see exprEnumQN).
		Entities:  fakeEntities{"St": "System.EventStatus", "SEI": "System.ScheduledEventInformation"},
		Scope:     mapScope{"Str": KindString},
		Target:    target,
		TargetRef: targetRef,
	}
}

func TestEnumAgainstStringLiteral_Variable_Issue3092(t *testing.T) {
	for src, want := range map[string]bool{
		"$St = 'Completed'":                  true,  // measured CE0117 (the report)
		"'Completed' != $St":                 true,  // either order
		"$SEI/Status = 'Completed'":          true,  // the neighbour that already fired
		"$St = System.EventStatus.Completed": false, // measured clean (control)
		"$Str = 'Completed'":                 false, // a String variable is not an enumeration
	} {
		_, hs := NewParser().Parse(src, enum3092Ctx("IfStmt.Condition", KindUnknown, ""))
		if got := hasCode(hs, "E001"); got != want {
			t.Errorf("%s: E001 = %v, want %v (%+v)", src, got, want, hs)
		}
	}
}

func TestEnumTargetAndValue_Issue3092(t *testing.T) {
	cases := []struct {
		name, src, slot string
		target          TypeKind
		ref             string
		want            bool
	}{
		{"declare enum = literal", "'Completed'", "DeclareStmt.InitialValue", KindEnumeration, "System.EventStatus", true},
		{"return literal from enum flow", "'Completed'", "ReturnStmt.Value", KindEnumeration, "System.EventStatus", true},
		{"declare enum = String variable", "$Str", "DeclareStmt.InitialValue", KindEnumeration, "System.EventStatus", true},
		{"declare enum, enum not resolved", "'Completed'", "DeclareStmt.InitialValue", KindEnumeration, "", true},
		{"declare String = enum attribute", "$SEI/Status", "DeclareStmt.InitialValue", KindString, "", true},
		{"declare String = enum parameter", "$St", "DeclareStmt.InitialValue", KindString, "", true},
		// controls
		{"declare enum = qualified value", "System.EventStatus.Completed", "DeclareStmt.InitialValue", KindEnumeration, "System.EventStatus", false},
		{"declare enum = enum attribute", "$SEI/Status", "DeclareStmt.InitialValue", KindEnumeration, "System.EventStatus", false},
		{"declare enum = empty", "empty", "DeclareStmt.InitialValue", KindEnumeration, "System.EventStatus", false},
		{"declare String = getCaption", "getCaption($SEI/Status)", "DeclareStmt.InitialValue", KindString, "", false},
		{"declare String = getKey", "getKey($St)", "DeclareStmt.InitialValue", KindString, "", false},
	}
	for _, c := range cases {
		_, hs := NewParser().Parse(c.src, enum3092Ctx(c.slot, c.target, c.ref))
		if got := hasCode(hs, "E009"); got != c.want {
			t.Errorf("%s (%s): E009 = %v, want %v (%+v)", c.name, c.src, got, c.want, hs)
		}
	}
}

func TestStringIntoEnumMember_Issue3092(t *testing.T) {
	slot := "ChangeItem.Value:System.ScheduledEventInformation.Status"
	for src, want := range map[string]bool{
		"$Str":                         true,  // measured CE0117 (the report)
		"'Completed'":                  false, // measured clean: exec rewrites it
		"System.EventStatus.Completed": false,
		"empty":                        false,
	} {
		_, hs := NewParser().Parse(src, enum3092Ctx(slot, KindUnknown, ""))
		if got := hasCode(hs, "E009"); got != want {
			t.Errorf("change Status = %s: E009 = %v, want %v (%+v)", src, got, want, hs)
		}
	}
}
