// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// A test's @verify query is resolved as a view entity's is, plus the bare
// names a single-source query reads (follow-up to ako/mxcli#3088). The project
// here has MyModule.Customer (Name).

// oqlQueryCtx is viewSourceCtx with the domain model readable by module, which
// the member verdict reads.
func oqlQueryCtx(t *testing.T) *ExecContext {
	t.Helper()
	mod := mkModule("MyModule")
	cust := mkEntity(mod.ID, "Customer")
	cust.Attributes = []*domainmodel.Attribute{{Name: "Name"}}
	dm := mkDomainModel(mod.ID, cust)
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListFoldersFunc: func() ([]*types.FolderInfo, error) { return nil, nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) {
			return []*domainmodel.DomainModel{dm}, nil
		},
		GetModuleByNameFunc: func(name string) (*model.Module, error) {
			if name == mod.Name {
				return mod, nil
			}
			return nil, fmt.Errorf("module %s not found", name)
		},
		GetDomainModelFunc: func(id model.ID) (*domainmodel.DomainModel, error) {
			if id == mod.ID {
				return dm, nil
			}
			return nil, fmt.Errorf("no domain model")
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	return ctx
}

func oqlQueryRefs(t *testing.T, script, oql string) string {
	t.Helper()
	sc := newScriptContext()
	if script != "" {
		sc.collectDefinitions(parseMDL(t, script))
	}
	return strings.Join(oqlQueryReferenceErrors(oqlQueryCtx(t), oql, sc), "\n")
}

func TestOQLQueryRefs_Reported(t *testing.T) {
	cases := map[string]struct{ oql, want string }{
		"unaliased unknown entity":   {"select count(*) as n from MyModule.Nope", "MyModule.Nope"},
		"unknown System entity":      {"select count(*) as n from System.Userz where Name = 'x'", "System.Userz"},
		"bare unknown attribute":     {"select count(*) as n from MyModule.Customer where Nmae = 'x'", "Nmae"},
		"aliased unknown attribute":  {"select count(*) as n from MyModule.Customer as c where c.Nmae = 'x'", "c.Nmae"},
		"selected unknown attribute": {"select Nmae from MyModule.Customer", "Nmae"},
		"System bare attribute":      {"select count(*) as n from System.User where Nmae = 'x'", "Nmae"},
		"script entity's attribute":  {"select count(*) as n from MyModule.Order where Reff = 'x'", "Reff"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := oqlQueryRefs(t, "create persistent entity MyModule.Order (Ref: String(20));", c.oql)
			if !strings.Contains(got, c.want) {
				t.Errorf("%s: got %q, want a finding naming %q", c.oql, got, c.want)
			}
		})
	}
}

// A module the script creates holds only what the script declares in it (and
// the project's, if it existed), so an undeclared entity there is missing —
// check-gap sweep 10 f213, CE0174 on MxBuild 11.16.1 and 11.18.0. Before, any
// script-created module was silence.
func TestOQLQueryRefs_ScriptModuleEntityMissing(t *testing.T) {
	got := oqlQueryRefs(t, "create module Fresh; create persistent entity Fresh.Thing (Whatever: Integer);",
		"select count(*) as n from Fresh.Other")
	if !strings.Contains(got, "Fresh.Other") || !strings.Contains(got, "does not exist") {
		t.Errorf("got %q, want a finding that Fresh.Other does not exist", got)
	}
}

func TestOQLQueryRefs_Controls(t *testing.T) {
	cases := map[string]string{
		"stored entity and attribute":           "select count(*) as n from MyModule.Customer where Name = 'x'",
		"entity the script creates":             "select count(*) as n from MyModule.Order where Ref = 'x'",
		"entity in a module the script creates": "select count(*) as n from Fresh.Thing where Whatever = 1",
		"System entity":                         "select count(*) as n from System.User where Name = 'x' and Blocked = false",
		"ID and system dates":                   "select count(*) as n from MyModule.Customer where ID != empty and createdDate > '[%BeginOfCurrentDay%]'",
		"association path":                      "select count(*) as n from MyModule.Customer as c where c/MyModule.Customer_X/MyModule.Other/Code = 1",
		"bare association path":                 "select count(*) as n from MyModule.Customer where MyModule.Customer_X/MyModule.Other/Code = 1",
		"a join leaves bare names":              "select count(*) as n from MyModule.Customer as c join MyModule.Order as o on o.Ref = c.Name where Ref = 'x'",
		"a subquery's own names":                "select count(*) as n from MyModule.Customer where Name in (select o.Ref from MyModule.Order as o where Ref = 'x')",
		"function, cast, datepart":              "select count(*) as n from MyModule.Customer where length(Name) > 0 and datepart(YEAR, createdDate) = 2026 and cast(Name as string) = 'x'",
		"select alias in order by":              "select Name as N from MyModule.Customer order by N",
		"string literal":                        "select count(*) as n from MyModule.Customer where Name = 'Nmae and Other'",
		"parameter-like token":                  "select count(*) as n from MyModule.Customer where Name = $Name",
	}
	for name, oql := range cases {
		t.Run(name, func(t *testing.T) {
			if got := oqlQueryRefs(t, "create module Fresh; create persistent entity Fresh.Thing (Whatever: Integer); create persistent entity MyModule.Order (Ref: String(20));", oql); got != "" {
				t.Errorf("%s: got %q, want no finding", oql, got)
			}
		})
	}
}

// A backend that lists no entities cannot say one is missing.
func TestOQLQueryRefs_UnlistedBackendIsSilent(t *testing.T) {
	got := oqlQueryReferenceErrors(viewSourceCtx(t, false), "select count(*) as n from MyModule.Nope", newScriptContext())
	if len(got) != 0 {
		t.Errorf("got %q, want silence", got)
	}
}
