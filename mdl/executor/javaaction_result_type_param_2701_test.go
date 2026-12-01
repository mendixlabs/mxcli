// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/sdk/javaactions"
)

// ako/mxcli#2701 (mendixlabs/mxcli#1986): a call of
// `RetrieveFor<InputType, ResultType>(ObjectList: List of InputType,
// RetrieveEntity: entity <ResultType>) returns List of ResultType` typed its
// result as the list ARGUMENT's type (List of Sales.Customer), whichever type
// parameter that list binds. `sum $Result by Amount` was then refused, after
// check passed. With only `entity <ResultType>` there was no list argument, the
// result stayed untyped, and the aggregate was written with an empty attribute
// (`sum $Result by ;`, CE0015). mxbuild types it by the type parameter the
// return names: List of Sales.Order.

func typeParamAction(ret javaactions.CodeActionReturnType, params ...*types.JavaActionParameter) *javaactions.JavaAction {
	return &javaactions.JavaAction{Name: "RetrieveFor", ReturnType: ret, Parameters: params}
}

func param(name string, t types.CodeActionParameterType) *types.JavaActionParameter {
	return &types.JavaActionParameter{Name: name, ParameterType: t}
}

func TestJavaActionResultTypeFollowsTheReturnsTypeParameter_2701(t *testing.T) {
	listOfInput := &types.ListType{TypeParameter: "InputType", TypeParameterID: "tp-in"}
	entityOfResult := &types.EntityTypeParameterType{TypeParameterName: "ResultType", TypeParameterID: "tp-res"}
	bound := map[string]string{"ObjectList": "List of Sales.Customer", "RetrieveEntity": "Sales.Order"}

	tests := []struct {
		name  string
		ja    *javaactions.JavaAction
		bound map[string]string
		want  string
	}{
		{"two type parameters, result bound by entity <T> (case A)",
			typeParamAction(&types.ListType{TypeParameter: "ResultType", TypeParameterID: "tp-res"},
				param("ObjectList", listOfInput), param("RetrieveEntity", entityOfResult)),
			bound, "List of Sales.Order"},
		{"only entity <T> (case C)",
			typeParamAction(&types.ListType{TypeParameter: "ResultType", TypeParameterID: "tp-res"},
				param("RetrieveEntity", entityOfResult)),
			map[string]string{"RetrieveEntity": "Sales.Order"}, "List of Sales.Order"},
		{"list argument binds the return's type parameter (control)",
			typeParamAction(&types.ListType{TypeParameter: "InputType", TypeParameterID: "tp-in"},
				param("ObjectList", listOfInput), param("RetrieveEntity", entityOfResult)),
			bound, "List of Sales.Customer"},
		{"object of T returned, bound by entity <T>",
			typeParamAction(&types.TypeParameter{TypeParameter: "ResultType", TypeParameterID: "tp-res"},
				param("ObjectList", listOfInput), param("RetrieveEntity", entityOfResult)),
			bound, "Sales.Order"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := javaActionResultType(tc.ja, tc.bound); got != tc.want {
				t.Errorf("result type = %q, want %q", got, tc.want)
			}
		})
	}
}
