// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#2620 (upstream mendixlabs/mxcli#1961): `alter navigation … { set
// sync …; drop sync …; }` edits a profile's offline sync list in place. Every
// entry the statement does not name is written back as stored, and no other
// clause of the profile is stated, so the writer leaves them alone.

func execAlterNavScript(t *testing.T, ctx *ExecContext, script string) error {
	t.Helper()
	prog, errs := visitor.Build(script)
	if len(errs) > 0 {
		t.Fatalf("%q: %v", script, errs[0])
	}
	return execAlterNavigation(ctx, prog.Statements[0].(*ast.AlterNavigationStmt))
}

func syncCtx(t *testing.T, got *types.NavigationProfileSpec, calls *int) *ExecContext {
	t.Helper()
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		GetNavigationFunc: func() (*types.NavigationDocument, error) {
			return &types.NavigationDocument{Profiles: []*types.NavigationProfile{
				{Name: "Responsive", Kind: "Responsive"},
				{Name: "NativePhone", IsNative: true, OfflineEntities: []*types.NavOfflineEntity{
					{Entity: "MyModule.OrderTransaction", SyncMode: "Never"},
					{Entity: "MyModule.Order", SyncMode: "Constrained", Constraint: "[Status = 'Open'\n]"},
					{Entity: "MyModule.OldEntity", SyncMode: "All"},
				}},
			}}, nil
		},
		UpdateNavigationProfileFunc: func(_ model.ID, profile string, spec types.NavigationProfileSpec) error {
			if profile != "NativePhone" {
				t.Errorf("wrote profile %q, want NativePhone", profile)
			}
			*got = spec
			*calls++
			return nil
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb))
	return ctx
}

func TestAlterNavigation_SyncOnNativeProfile_2620(t *testing.T) {
	var spec types.NavigationProfileSpec
	calls := 0
	ctx := syncCtx(t, &spec, &calls)
	if err := execAlterNavScript(t, ctx, `alter navigation NativePhone {
  set sync MyModule.NewTransaction never;
  set sync MyModule.OrderTransaction all;
  drop sync MyModule.OldEntity;
};`); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("UpdateNavigationProfile called %d times, want 1", calls)
	}
	if !spec.HasSync {
		t.Fatal("HasSync false: the sync list would not be written")
	}
	// Only the sync list is stated: every other clause is left as stored.
	if spec.HasMenu || len(spec.HomePages) > 0 || spec.LoginPage != "" || spec.NotFoundPage != "" ||
		spec.ThrowSyncError != nil || spec.ProgressiveWebApp != nil || spec.AppTitle != nil || spec.AppIcon != nil {
		t.Errorf("spec states more than the sync list: %+v", spec)
	}
	var got []string
	for _, e := range spec.OfflineEntities {
		got = append(got, e.Entity+" "+e.SyncMode+" "+e.Constraint)
	}
	want := []string{
		"MyModule.OrderTransaction All ",                 // changed in place, keeps its position
		"MyModule.Order Constrained [Status = 'Open'\n]", // untouched: stored constraint verbatim
		"MyModule.NewTransaction Never ",                 // appended
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("sync list:\n got %q\nwant %q", got, want)
	}
}

func TestAlterNavigation_DropSyncNotStored_2620(t *testing.T) {
	var spec types.NavigationProfileSpec
	calls := 0
	ctx := syncCtx(t, &spec, &calls)
	err := execAlterNavScript(t, ctx, `alter navigation NativePhone {
  set sync MyModule.NewTransaction never;
  drop sync MyModule.Missing;
};`)
	if err == nil {
		t.Fatal("drop of an entity with no sync setting was accepted")
	}
	if !strings.Contains(err.Error(), "MyModule.Missing") {
		t.Errorf("error does not name the entity: %v", err)
	}
	if calls != 0 {
		t.Error("the profile was written although the statement was refused")
	}
}

// A native profile's menu is still refused; only its sync list is in reach.
func TestAlterNavigation_NativeMenuStillRefused_2620(t *testing.T) {
	var spec types.NavigationProfileSpec
	calls := 0
	ctx := syncCtx(t, &spec, &calls)
	err := execAlterNavScript(t, ctx, `alter navigation NativePhone {
  set sync MyModule.NewTransaction never;
  drop 'Home';
};`)
	if err == nil || !strings.Contains(err.Error(), "native profile") {
		t.Fatalf("want the native-profile refusal, got %v", err)
	}
	if calls != 0 {
		t.Error("the profile was written although the statement was refused")
	}
}

// `check -p` runs the same resolution: a drop of an entity the profile does not
// list is reported, and a drop of one an earlier statement of the script set is
// not, since the check carries the list from statement to statement.
func TestAlterNavigation_SyncCheck_2620(t *testing.T) {
	var spec types.NavigationProfileSpec
	calls := 0
	ctx := syncCtx(t, &spec, &calls)
	prog, errs := visitor.Build(`
alter navigation NativePhone { set sync MyModule.NewTransaction never; };
alter navigation NativePhone { drop sync MyModule.NewTransaction; };
alter navigation NativePhone { drop sync MyModule.Missing; };`)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	got := validateAlterNavigationReferences(ctx, prog)
	if len(got) != 1 || !strings.Contains(got[0].Error(), "statement 3") || !strings.Contains(got[0].Error(), "MyModule.Missing") {
		t.Fatalf("want one error for statement 3's MyModule.Missing, got %v", got)
	}
	if calls != 0 {
		t.Error("check wrote the profile")
	}
}
