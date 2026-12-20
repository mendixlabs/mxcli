// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
	"github.com/mendixlabs/mxcli/sdk/security"
)

// userRoleCascadeBackend is a project whose two user roles each hold a System
// role and M.User — the shape of ako/mxcli#3211. RemoveModuleRoleFromAllUserRoles
// and RemoveUserRole act on the shared ProjectSecurity, so the cascade sees its
// own writes; removed collects every user role the statement deleted.
func userRoleCascadeBackend(mod *model.Module) (*mock.MockBackend, *security.ProjectSecurity, *[]string) {
	ps := &security.ProjectSecurity{
		SecurityLevel: security.SecurityLevelProduction,
		AdminUserRole: "Administrator",
		UserRoles: []*security.UserRole{
			{Name: "Administrator", ModuleRoles: []string{"System.Administrator", "M.User"}},
			{Name: "User", ModuleRoles: []string{"System.User", "M.User"}},
		},
	}
	var removed []string
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		GetModuleSecurityFunc: func(model.ID) (*security.ModuleSecurity, error) {
			return &security.ModuleSecurity{ModuleRoles: []*security.ModuleRole{{Name: "User"}}}, nil
		},
		GetDomainModelFunc:     func(model.ID) (*domainmodel.DomainModel, error) { return nil, errors.New("no domain model") },
		GetProjectSecurityFunc: func() (*security.ProjectSecurity, error) { return ps, nil },
		RemoveModuleRoleFromAllUserRolesFunc: func(_ model.ID, qualifiedRole string) (int, error) {
			n := 0
			for _, ur := range ps.UserRoles {
				if i := slices.Index(ur.ModuleRoles, qualifiedRole); i >= 0 {
					ur.ModuleRoles = slices.Delete(ur.ModuleRoles, i, i+1)
					n++
				}
			}
			return n, nil
		},
		RemoveUserRoleFunc: func(_ model.ID, name string) error {
			removed = append(removed, name)
			return nil
		},
	}
	return mb, ps, &removed
}

// `drop module` must not delete a user role because the dropped module's roles
// were its only non-System ones (ako/mxcli#3211). That took the administrator's
// user role with it, leaving App Security naming a role that does not exist:
// mx check reports nothing and every local build crashes. A System-only user
// role is CE0157 under Prototype/Production security — a visible error the
// author can fix — so the roles stay, unmapped, and the statement says which
// ones now need a module role.
func TestDropModule_KeepsUserRolesLeftWithOnlySystemRoles(t *testing.T) {
	mod := mkModule("M")
	mb, _, removed := userRoleCascadeBackend(mod)
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))

	assertNoError(t, execDropModule(ctx, &ast.DropModuleStmt{Name: "M"}))

	if len(*removed) != 0 {
		t.Fatalf("drop module deleted user roles %v; it should only unmap M.User from them", *removed)
	}
	out := buf.String()
	assertContainsStr(t, out, "Removed M.User from 2 user role(s)")
	assertContainsStr(t, out, "CE0157")
	assertContainsStr(t, out, "Administrator")
	if strings.Contains(out, "Dropped invalid user role") {
		t.Fatalf("output still reports a dropped user role:\n%s", out)
	}
}

// The same cascade through `drop module role`.
func TestDropModuleRole_KeepsUserRolesLeftWithOnlySystemRoles(t *testing.T) {
	mod := mkModule("M")
	mb, _, removed := userRoleCascadeBackend(mod)
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))

	assertNoError(t, execDropModuleRole(ctx, &ast.DropModuleRoleStmt{Name: ast.QualifiedName{Module: "M", Name: "User"}}))

	if len(*removed) != 0 {
		t.Fatalf("drop module role deleted user roles %v; it should only unmap M.User from them", *removed)
	}
	assertContainsStr(t, buf.String(), "CE0157")
}

// Under security level Off, Mendix does not report CE0157 (measured on 11.18.0),
// so the roles are kept without a warning about it.
func TestDropModule_SecurityOffKeepsRolesWithoutCE0157Warning(t *testing.T) {
	mod := mkModule("M")
	mb, ps, removed := userRoleCascadeBackend(mod)
	ps.SecurityLevel = security.SecurityLevelOff
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))

	assertNoError(t, execDropModule(ctx, &ast.DropModuleStmt{Name: "M"}))

	if len(*removed) != 0 {
		t.Fatalf("drop module deleted user roles %v", *removed)
	}
	if strings.Contains(buf.String(), "CE0157") {
		t.Fatalf("CE0157 warning under security Off:\n%s", buf.String())
	}
}
