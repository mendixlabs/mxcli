// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3055 (mendixlabs/mxcli#2126): an expression passed to a Java
// action's entity-type parameter — `EntityType = if $UseLog then 'M.Log' else
// 'M.Note'` — passed check and exec and was stored as the parameter value's
// Entity. That property is an EntityIdentifier, so mx check and Studio Pro
// could no longer LOAD the project (StorageLoadException "… is not a valid
// EntityIdentifier"). Only a qualified entity name, or a variable whose
// entity it stands for, can be stored there.
package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

const ja3055Prelude = `mdl 1;
create persistent entity MyFirstModule.Log3055 (Value: String(200));
create persistent entity MyFirstModule.Note3055 (Value: String(200));
create java action MyFirstModule.JA_Count3055 (EntityType: entity <pEntity> not null) returns Integer as $$
return 0L;
$$;
`

func ja3055Flow(name, arg string) string {
	return "create or modify microflow MyFirstModule." + name +
		" ($UseLog: Boolean, $Log: MyFirstModule.Log3055) returns Integer as $N\nbegin\n" +
		"  $N = call java action MyFirstModule.JA_Count3055(EntityType = " + arg + ");\n  return $N;\nend;\n"
}

func TestJavaActionEntityTypeExpressionRefused(t *testing.T) {
	exec, _ := openPedAppFixture(t)
	if err := agreeExec(t, exec, ja3055Prelude); err != nil {
		t.Fatal(err)
	}
	for name, arg := range map[string]string{
		"if expression":  "if $UseLog then 'MyFirstModule.Log3055' else 'MyFirstModule.Note3055'",
		"concatenation":  "'MyFirstModule.' + 'Log3055'",
		"attribute path": "$Log/Value",
	} {
		err := agreeExec(t, exec, "mdl 1;\n"+ja3055Flow("MF_Bad", arg))
		if err == nil || !strings.Contains(err.Error(), "EntityType") || !strings.Contains(err.Error(), "entity") {
			t.Errorf("%s: err = %v, want a refusal naming the entity-type parameter", name, err)
		}
	}
}

// Control: the spellings that name one entity are stored as that name.
func TestJavaActionEntityTypeNameAccepted(t *testing.T) {
	exec, _ := openPedAppFixture(t)
	if err := agreeExec(t, exec, ja3055Prelude); err != nil {
		t.Fatal(err)
	}
	for name, arg := range map[string]string{
		"quoted name": "'MyFirstModule.Log3055'",
		"bare name":   "MyFirstModule.Log3055",
		"variable":    "$Log",
	} {
		if err := agreeExec(t, exec, "mdl 1;\n"+ja3055Flow("MF_Good", arg)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// check, for an action the script itself creates (the reporter's script):
// the flow builder cannot see the action's parameters before exec, so the
// program rule refuses the call (MDL-JA04).
func TestEntityTypeArgumentRule(t *testing.T) {
	for name, tc := range map[string]struct {
		arg  string
		want int
	}{
		"if expression": {"if $UseLog then 'MyFirstModule.Log3055' else 'MyFirstModule.Note3055'", 1},
		"concatenation": {"'MyFirstModule.' + 'Log3055'", 1},
		"quoted name":   {"'MyFirstModule.Log3055'", 0},
		"bare name":     {"MyFirstModule.Log3055", 0},
		"variable":      {"$Log", 0},
		"empty":         {"empty", 0},
	} {
		prog, errs := visitor.Build(ja3055Prelude + ja3055Flow("MF_X", tc.arg))
		if len(errs) > 0 {
			t.Fatalf("%s: %v", name, errs)
		}
		got := ValidateEntityTypeArguments(prog)
		if len(got) != tc.want {
			t.Errorf("%s: %d violations, want %d: %v", name, len(got), tc.want, got)
		}
	}
}
