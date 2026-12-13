// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// headerListingBackend is a MockBackend with the header listing the modelsdk
// backend has, counting the full microflow listings it serves.
type headerListingBackend struct {
	*mock.MockBackend
	mfs      []*microflows.Microflow
	listings int
	decodes  int
}

func (b *headerListingBackend) ListMicroflowHeadersWhere(keep func(string) bool) ([]types.DocumentHeader, error) {
	var out []types.DocumentHeader
	for _, mf := range b.mfs {
		if keep(mf.Name) {
			out = append(out, types.DocumentHeader{ID: mf.ID, ContainerID: mf.ContainerID, Name: mf.Name})
		}
	}
	return out, nil
}

func newHeaderListingBackend(mod *model.Module, mfs ...*microflows.Microflow) *headerListingBackend {
	b := &headerListingBackend{mfs: mfs}
	b.MockBackend = &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListMicroflowsFunc: func() ([]*microflows.Microflow, error) {
			b.listings++
			return b.mfs, nil
		},
		GetMicroflowFunc: func(id model.ID) (*microflows.Microflow, error) {
			b.decodes++
			for _, mf := range b.mfs {
				if mf.ID == id {
					return mf, nil
				}
			}
			return nil, nil
		},
	}
	return b
}

// A page build resolving a button's microflow listed — and so decoded —
// every microflow of the project, once per page statement (#2160). With a
// header listing it finds the one it names without the full list.
func TestPageBuilderResolvesMicroflowFromHeaders(t *testing.T) {
	mod := &model.Module{BaseElement: model.BaseElement{ID: nextID("mod")}, Name: "M"}
	target := &microflows.Microflow{
		BaseElement: model.BaseElement{ID: nextID("mf")},
		ContainerID: mod.ID,
		Name:        "ACT_Save",
		ReturnType:  &microflows.ObjectType{EntityQualifiedName: "M.Order"},
	}
	other := &microflows.Microflow{BaseElement: model.BaseElement{ID: nextID("mf")}, ContainerID: mod.ID, Name: "ACT_Other"}
	b := newHeaderListingBackend(mod, other, target)
	pb := &pageBuilder{backend: b}

	id, err := pb.resolveMicroflow("M.ACT_Save")
	if err != nil || id != target.ID {
		t.Fatalf("resolveMicroflow = %q, %v; want %q", id, err, target.ID)
	}
	if got := pb.getMicroflowReturnEntityName("M.ACT_Save"); got != "M.Order" {
		t.Fatalf("return entity = %q, want M.Order", got)
	}
	if _, err := pb.resolveMicroflow("M.Missing"); err == nil {
		t.Fatal("resolveMicroflow of a missing microflow succeeded")
	}
	if b.listings != 0 {
		t.Errorf("listed every microflow %d time(s); the header listing names the one wanted", b.listings)
	}
	if b.decodes != 1 {
		t.Errorf("decoded %d microflow(s), want 1 (the return entity's)", b.decodes)
	}
}

// Control: a name two microflows of the module share keeps the full list's
// first-match answer, since the header listing's order is not the list's.
func TestPageBuilderResolvesAmbiguousMicroflowFromTheList(t *testing.T) {
	mod := &model.Module{BaseElement: model.BaseElement{ID: nextID("mod")}, Name: "M"}
	first := &microflows.Microflow{BaseElement: model.BaseElement{ID: nextID("mf")}, ContainerID: mod.ID, Name: "Dup"}
	second := &microflows.Microflow{BaseElement: model.BaseElement{ID: nextID("mf")}, ContainerID: mod.ID, Name: "Dup"}
	b := newHeaderListingBackend(mod, first, second)
	pb := &pageBuilder{backend: b}

	id, err := pb.resolveMicroflow("M.Dup")
	if err != nil || id != first.ID {
		t.Fatalf("resolveMicroflow = %q, %v; want the list's first, %q", id, err, first.ID)
	}
	if b.listings != 1 {
		t.Errorf("listed %d time(s), want 1: an ambiguous name falls back to the list", b.listings)
	}
}
