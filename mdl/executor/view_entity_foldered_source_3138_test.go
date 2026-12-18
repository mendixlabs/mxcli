// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	modelsdkbackend "github.com/mendixlabs/mxcli/mdl/backend/modelsdk"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// ako/mxcli#3138 (mendixlabs/mxcli#2174): a view entity whose OQL document
// Studio Pro keeps in a module FOLDER could not be edited. The source
// document was looked up among the module's direct children only, so
// `describe` printed no `as` query, and `create or modify view entity` wrote a
// second ViewEntitySourceDocument beside the foldered one (CE1613).

const foldered3138Setup = `mdl 1;
create module VF;
create persistent entity VF.Party (Code: String(200));
create persistent entity VF.Certificate (Status: String(200));
create association VF.Certificate_Party from VF.Certificate to VF.Party;
create view entity VF.vPartySummary (
  PartyCode: String(200),
  CertCount: Integer
) as (
  select p.ID as PartyId,
         p.Code as PartyCode,
         count(c.ID) as CertCount
  from VF.Party as p
  left join p/VF.Certificate_Party/VF.Certificate as c
  group by p.ID, p.Code
);`

const foldered3138Modify = `mdl 1;
create or modify view entity VF.vPartySummary (
  PartyCode: String(200),
  CertCount: Integer,
  ValidCount: Integer
) as (
  select p.ID as PartyId,
         p.Code as PartyCode,
         count(c.ID) as CertCount,
         sum(case when c.Status = 'VALID' then 1 else 0 end) as ValidCount
  from VF.Party as p
  left join p/VF.Certificate_Party/VF.Certificate as c
  group by p.ID, p.Code
);`

// moveViewSourceIntoFolder puts the view's OQL document in folder Views, as
// Studio Pro lets a modeller do, and returns the document's id.
func moveViewSourceIntoFolder(t *testing.T, exec *Executor, module, name string) model.ID {
	t.Helper()
	b, ok := exec.Backend().(*modelsdkbackend.Backend)
	if !ok {
		t.Fatalf("backend is %T, want the modelsdk backend", exec.Backend())
	}
	docID, err := b.FindViewEntitySourceDocumentID(module, name)
	if err != nil || docID == "" {
		t.Fatalf("source document of %s.%s before the move: id=%q err=%v", module, name, docID, err)
	}
	mod, err := b.GetModuleByName(module)
	if err != nil || mod == nil {
		t.Fatalf("module %s: %v", module, err)
	}
	folder := &model.Folder{ContainerID: mod.ID, Name: "Views"}
	folder.ID = model.ID(mpr.GenerateID())
	if err := b.CreateFolder(folder); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if err := b.MoveDocument(docID, folder.ID); err != nil {
		t.Fatalf("move source document into the folder: %v", err)
	}
	return docID
}

// viewSourceDocumentFiles counts the unit files on disk that are a
// ViewEntitySourceDocument named name — independent of the lookup under test.
func viewSourceDocumentFiles(t *testing.T, dir, name string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(filepath.Join(dir, "mprcontents"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".mxunit") {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.Contains(raw, []byte("DomainModels$ViewEntitySourceDocument")) &&
			bytes.Contains(raw, append([]byte(name), 0)) {
			n++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestViewEntity_FolderedSourceDocument_DescribeCarriesTheQuery(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := agreeExec(t, exec, foldered3138Setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	describe := func() string {
		out.Reset()
		if err := exec.Execute(&ast.DescribeStmt{ObjectType: ast.DescribeEntity, Name: ast.QualifiedName{Module: "VF", Name: "vPartySummary"}}); err != nil {
			t.Fatalf("describe: %v", err)
		}
		return out.String()
	}
	// Control: at the module root the query is described.
	if d := describe(); !strings.Contains(d, "p.ID as PartyId") {
		t.Fatalf("control: describe of a root-level view lost its query:\n%s", d)
	}
	moveViewSourceIntoFolder(t, exec, "VF", "vPartySummary")
	if d := describe(); !strings.Contains(d, "p.ID as PartyId") || !strings.Contains(d, ") as") {
		t.Errorf("describe of a view whose OQL document is in a folder has no query:\n%s", d)
	}
}

func TestViewEntity_FolderedSourceDocument_ModifyUpdatesItInPlace(t *testing.T) {
	exec, out, dir := openPedAppCopy(t)
	if err := agreeExec(t, exec, foldered3138Setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	docID := moveViewSourceIntoFolder(t, exec, "VF", "vPartySummary")
	if n := viewSourceDocumentFiles(t, dir, "vPartySummary"); n != 1 {
		t.Fatalf("control: %d source documents before the modify, want 1", n)
	}

	if err := agreeExec(t, exec, foldered3138Modify); err != nil {
		t.Fatalf("modify: %v\n%s", err, out.String())
	}

	if n := viewSourceDocumentFiles(t, dir, "vPartySummary"); n != 1 {
		t.Errorf("after create or modify: %d ViewEntitySourceDocuments named vPartySummary, want 1 (CE1613)", n)
	}
	b := exec.Backend().(*modelsdkbackend.Backend)
	ids, err := b.FindAllViewEntitySourceDocumentIDs("VF", "vPartySummary")
	if err != nil || len(ids) != 1 || ids[0] != docID {
		t.Errorf("the foldered document was not the one updated: ids=%v err=%v, want [%s]", ids, err, docID)
	}

	// The view keeps its association to Party, under the same name.
	mod, _ := b.GetModuleByName("VF")
	dm, err := b.GetDomainModel(mod.ID)
	if err != nil {
		t.Fatal(err)
	}
	view := dm.FindEntityByName("vPartySummary")
	found := false
	for _, a := range dm.Associations {
		if a.Name == "PartyId" && view != nil && a.ParentID == view.ID {
			found = true
		}
	}
	if !found {
		t.Errorf("the view's association PartyId is gone after create or modify")
	}
	// And the stored query is the new one.
	if view == nil || !strings.Contains(view.OqlQuery, "ValidCount") {
		t.Errorf("the view's query was not updated: %+v", view)
	}
}

// The view's association is matched to its OQL column by the Reference
// Studio Pro stores, not by its name. A view association renamed in Studio
// Pro keeps its Reference; matching on the name deleted it on the next
// `create or modify view entity` and made a new one named after the alias,
// so whatever used the association broke.
func TestViewEntity_RenamedViewAssociationSurvivesModify(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := agreeExec(t, exec, foldered3138Setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	b := exec.Backend().(*modelsdkbackend.Backend)
	mod, _ := b.GetModuleByName("VF")
	dm, err := b.GetDomainModel(mod.ID)
	if err != nil {
		t.Fatal(err)
	}
	var assocID model.ID
	for _, a := range dm.Associations {
		if a.Name == "PartyId" {
			if a.ViewSourceReference != "PartyId" {
				t.Fatalf("control: the view association's Reference is %q, want PartyId", a.ViewSourceReference)
			}
			a.Name = "vPartySummary_Party"
			assocID = a.ID
		}
	}
	if assocID == "" {
		t.Fatal("control: setup made no PartyId association")
	}
	if err := b.UpdateDomainModel(dm); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := agreeExec(t, exec, foldered3138Modify); err != nil {
		t.Fatalf("modify: %v\n%s", err, out.String())
	}

	dm, err = b.GetDomainModel(mod.ID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	kept := false
	for _, a := range dm.Associations {
		if a.Source == "DomainModels$OqlViewAssociationSource" {
			names = append(names, a.Name)
		}
		if a.ID == assocID && a.Name == "vPartySummary_Party" && a.ViewSourceReference == "PartyId" {
			kept = true
		}
	}
	if !kept || len(names) != 1 {
		t.Errorf("the renamed view association was not kept as it was: view associations now %v\n%s", names, out.String())
	}
}
