// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#2764: `alter entity Shop.Order add attribute Status …` followed in
// the same script by `combobox cbStatus (Attribute: Status)` in a data view
// over Shop.Order was refused by check — "`Status` is not an attribute of
// Shop.Order … CE1613" — so exec refused it too, although the script adds the
// attribute first and mx check is clean on the result. The attribute index
// overlaid the entities the script creates, never the attributes an alter adds.
func TestCheckAttributeIndex_SeesAttributesAnAlterAdds_2764(t *testing.T) {
	mod := mkModule("Shop")
	dm := &domainmodel.DomainModel{
		BaseElement: model.BaseElement{ID: nextID("dm")},
		ContainerID: mod.ID,
		Entities: []*domainmodel.Entity{{BaseElement: model.BaseElement{ID: nextID("e")}, Name: "Order",
			Attributes: []*domainmodel.Attribute{{Name: "Code"}}}},
	}
	mb := &mock.MockBackend{
		IsConnectedFunc:      func() bool { return true },
		ListModulesFunc:      func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) { return []*domainmodel.DomainModel{dm}, nil },
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))

	sc := newScriptContext()
	for _, s := range []ast.Statement{
		&ast.AlterEntityStmt{Name: ast.QualifiedName{Module: "Shop", Name: "Order"}, Operation: ast.AlterEntityAddAttribute,
			Attribute: &ast.Attribute{Name: "Status"}},
		&ast.AlterEntityStmt{Name: ast.QualifiedName{Module: "Shop", Name: "Order"}, Operation: ast.AlterEntityRenameAttribute,
			AttributeName: "Code", NewName: "Reference"},
	} {
		sc.collectSingle(s)
	}
	ix := checkAttributeIndex(ctx, sc)
	for _, attr := range []string{"Status", "Reference", "Code"} {
		if found, known := ix.declares("Shop.Order", attr); !found || !known {
			t.Errorf("%s: found=%v known=%v, want an attribute of Shop.Order", attr, found, known)
		}
	}
	// Control: a name nothing declares is still not an attribute.
	if found, known := ix.declares("Shop.Order", "Statuss"); found || !known {
		t.Errorf("Statuss: found=%v known=%v, want known and not found", found, known)
	}
}
