// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ARCH005 (ako/mxcli#2954 part 3) on the real catalog schema.

func (f *mktFixture) folder(module, path string) {
	name := path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		name = path[i+1:]
	}
	f.exec(`INSERT INTO folders_data (Id, Name, ModuleName, Path) VALUES (?, ?, ?, ?)`, f.id(), name, module, path)
}

func (f *mktFixture) foldered(module, folder, mf string) {
	f.exec(`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, Folder, MicroflowType) VALUES (?, ?, ?, ?, ?, 'MICROFLOW')`,
		f.id(), mf, module+"."+mf, module, folder)
}

func (f *mktFixture) internalUses() []string {
	ctx := linter.NewLintContextFromDB(f.cat.CatalogDB())
	var out []string
	for _, v := range NewMarketplaceInternalUseRule().Check(ctx) {
		out = append(out, v.Location.Module+"."+v.Location.DocumentName+" -> "+strings.SplitN(strings.SplitN(v.Message, " uses ", 2)[1], ",", 2)[0])
	}
	return out
}

// marketplaceWithConvention is a module laid out the way FeedbackModule and
// BusinessEvents are: USE_ME next to Private, plus a document in neither.
func marketplaceWithConvention(f *mktFixture) {
	f.module("App", "")
	f.module("Feedback", "Marketplace v4.0.2")
	f.folder("Feedback", "_USE_ME")
	f.folder("Feedback", "_USE_ME/Microflows")
	f.folder("Feedback", "Private")
	f.folder("Feedback", "Private/Microflows")
	f.folder("Feedback", "Helpers")
	f.foldered("Feedback", "_USE_ME/Microflows", "ACT_Open")
	f.foldered("Feedback", "Private/Microflows", "SUB_Send")
	f.foldered("Feedback", "Helpers", "Convert")
	f.foldered("Feedback", "", "AtRoot")
}

func TestMarketplaceInternalUse_PublicFolderIsFine(t *testing.T) {
	f := newMktFixture(t)
	marketplaceWithConvention(f)
	f.ref("App.ACT_Feedback", "Feedback.ACT_Open", "call")
	if got := f.internalUses(); len(got) != 0 {
		t.Errorf("a call into _USE_ME reported: %v", got)
	}
}

func TestMarketplaceInternalUse_PrivateFolderIsReported(t *testing.T) {
	f := newMktFixture(t)
	marketplaceWithConvention(f)
	f.ref("App.ACT_Feedback", "Feedback.SUB_Send", "call")
	f.ref("App.ACT_Feedback", "Feedback.SUB_Send", "call") // twice: one finding
	want := []string{"App.ACT_Feedback -> Feedback.SUB_Send"}
	if got := f.internalUses(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// A module that marks a public folder makes everything else internal.
func TestMarketplaceInternalUse_OutsidePublicFolderIsReported(t *testing.T) {
	f := newMktFixture(t)
	marketplaceWithConvention(f)
	f.ref("App.A", "Feedback.Convert", "call")
	f.ref("App.B", "Feedback.AtRoot", "call")
	want := []string{"App.A -> Feedback.Convert", "App.B -> Feedback.AtRoot"}
	if got := f.internalUses(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Without a public folder only a private one says anything.
func TestMarketplaceInternalUse_PrivateOnlyModule(t *testing.T) {
	f := newMktFixture(t)
	f.module("App", "")
	f.module("Tools", "Marketplace v1.0.0")
	f.folder("Tools", "Internal")
	f.folder("Tools", "Helpers")
	f.foldered("Tools", "Internal", "Hidden")
	f.foldered("Tools", "Helpers", "Visible")
	f.ref("App.A", "Tools.Hidden", "call")
	f.ref("App.A", "Tools.Visible", "call")
	want := []string{"App.A -> Tools.Hidden"}
	if got := f.internalUses(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// NanoflowCommons and Atlas_Core: folders named for what they hold, no
// convention, nothing to judge.
func TestMarketplaceInternalUse_NoConventionIsSilent(t *testing.T) {
	f := newMktFixture(t)
	f.module("App", "")
	f.module("Commons", "Marketplace v6.0.0")
	f.folder("Commons", "ClientActivities")
	f.foldered("Commons", "ClientActivities", "RefreshEntity")
	f.ref("App.A", "Commons.RefreshEntity", "call")
	if got := f.internalUses(); len(got) != 0 {
		t.Errorf("a module with no convention reported: %v", got)
	}
}

// A Marketplace module calling another Marketplace module's internals is the
// author's business, as is a module calling its own.
func TestMarketplaceInternalUse_MarketplaceSourcesAreNotJudged(t *testing.T) {
	f := newMktFixture(t)
	marketplaceWithConvention(f)
	f.module("Workflow", "Marketplace v4.11.0")
	f.ref("Workflow.X", "Feedback.SUB_Send", "call")
	f.ref("Feedback.ACT_Open", "Feedback.SUB_Send", "call")
	if got := f.internalUses(); len(got) != 0 {
		t.Errorf("a Marketplace source reported: %v", got)
	}
}

// Entities sit in the domain model, never in a folder, so "outside the public
// folder" would flag every one of them.
func TestMarketplaceInternalUse_EntitiesAreNotJudged(t *testing.T) {
	f := newMktFixture(t)
	marketplaceWithConvention(f)
	f.exec(`INSERT INTO entities_data (Id, Name, QualifiedName, ModuleName, Folder) VALUES ('e1', 'Feedback', 'Feedback.Feedback', 'Feedback', '')`)
	f.ref("App.A", "Feedback.Feedback", "retrieve")
	if got := f.internalUses(); len(got) != 0 {
		t.Errorf("an entity reported: %v", got)
	}
}

func TestClassifyFolderName(t *testing.T) {
	for name, want := range map[string]folderVisibility{
		"USE_ME": folderPublic, "_USE_ME": folderPublic, "UseMe": folderPublic, "_USE ME": folderPublic,
		"Public": folderPublic, "API": folderPublic, "Examples": folderPublic,
		"Private": folderPrivate, "_Private": folderPrivate, "Internal": folderPrivate,
		"_Docs": folderNeutral, "ClientActivities": folderNeutral, "Microflows": folderNeutral,
	} {
		if got := classifyFolderName(name); got != want {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
}
