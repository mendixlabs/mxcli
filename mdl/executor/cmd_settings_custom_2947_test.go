// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
)

// customSettingsBackend serves two configurations and keeps whatever is written,
// so a test can alter, then describe what it altered.
func customSettingsBackend(ps *model.ProjectSettings, writes *int) *mock.MockBackend {
	return &mock.MockBackend{
		IsConnectedFunc:           func() bool { return true },
		GetProjectSettingsFunc:    func() (*model.ProjectSettings, error) { return ps, nil },
		UpdateProjectSettingsFunc: func(*model.ProjectSettings) error { *writes++; return nil },
	}
}

func twoConfigurations() *model.ProjectSettings {
	ps := &model.ProjectSettings{Configuration: &model.ConfigurationSettings{
		Configurations: []*model.ServerConfiguration{{Name: "Default"}, {Name: "Acceptance"}},
	}}
	ps.RawParts = []map[string]any{{"$Type": "Settings$ConfigurationSettings"}}
	return ps
}

// TestAlterSettingsCustom_SetUpdateDropAndDescribe: a configuration's custom
// runtime settings — Kafka.BootstrapServers for entity CDC — could not be
// written from MDL at all; `alter settings configuration` refused the key as
// MDL-SET04 (ako/mxcli#2947). Parsed from MDL so the grammar is covered too.
func TestAlterSettingsCustom_SetUpdateDropAndDescribe(t *testing.T) {
	ps := twoConfigurations()
	writes := 0
	ctx, out := newMockCtx(t, withBackend(customSettingsBackend(ps, &writes)))

	run := func(src string) {
		t.Helper()
		stmt := parseOne[*ast.AlterSettingsStmt](t, src)
		if errs := settingsStatementErrors(stmt); len(errs) > 0 {
			t.Fatalf("check refused %q: %v", src, errs)
		}
		if err := alterSettings(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", src, err)
		}
	}

	// No IN CONFIGURATION: the first configuration, as for a constant override.
	run(`alter settings custom 'Kafka.BootstrapServers' value 'old:9092';`)
	run(`alter settings custom 'Kafka.BootstrapServers' value 'localhost:9092' in configuration 'Default';`)
	run(`alter settings custom 'Kafka.SecurityProtocol' value 'PLAINTEXT' in configuration 'Acceptance';`)
	run(`alter settings custom 'Obsolete.Setting' value 5 in configuration 'Acceptance';`)
	run(`alter settings drop custom 'Obsolete.Setting' in configuration 'Acceptance';`)

	def, acc := ps.Configuration.Configurations[0], ps.Configuration.Configurations[1]
	if len(def.CustomSettings) != 1 || def.CustomSettings[0].Value != "localhost:9092" {
		t.Fatalf("Default custom settings = %+v, want Kafka.BootstrapServers updated in place", def.CustomSettings)
	}
	if len(acc.CustomSettings) != 1 || acc.CustomSettings[0].Name != "Kafka.SecurityProtocol" {
		t.Fatalf("Acceptance custom settings = %+v, want only Kafka.SecurityProtocol", acc.CustomSettings)
	}
	if writes != 5 {
		t.Errorf("wrote settings %d times, want 5", writes)
	}

	out.Reset()
	if err := describeSettings(ctx, ""); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"alter settings custom 'Kafka.BootstrapServers' value 'localhost:9092'\n  in configuration 'Default';",
		"alter settings custom 'Kafka.SecurityProtocol' value 'PLAINTEXT'\n  in configuration 'Acceptance';",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("describe settings lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "Obsolete.Setting") {
		t.Errorf("describe still prints the dropped setting:\n%s", out.String())
	}
}

// TestAlterSettingsCustom_DropMissingIsRefused: dropping a setting the
// configuration does not have is an error, not a silent no-op, and writes nothing.
func TestAlterSettingsCustom_DropMissingIsRefused(t *testing.T) {
	writes := 0
	ctx, _ := newMockCtx(t, withBackend(customSettingsBackend(twoConfigurations(), &writes)))
	err := alterSettings(ctx, parseOne[*ast.AlterSettingsStmt](t, `alter settings drop custom 'Nope' in configuration 'Default';`))
	if err == nil || !strings.Contains(err.Error(), "Nope") {
		t.Fatalf("err = %v, want a not-found naming the setting", err)
	}
	if writes != 0 {
		t.Errorf("a refused drop wrote the settings document")
	}
}

// TestAlterSettingsCustom_EmptyNameRefusedAtCheck: the name is the setting's
// identity; check refuses an empty one before exec can store it.
func TestAlterSettingsCustom_EmptyNameRefusedAtCheck(t *testing.T) {
	stmt := parseOne[*ast.AlterSettingsStmt](t, `alter settings custom '' value 'x';`)
	if errs := settingsStatementErrors(stmt); len(errs) == 0 {
		t.Error("check accepted a custom setting with an empty name")
	}
}

// TestCustomRemainsAName: CUSTOM became a keyword for this statement; it must
// stay usable as an ordinary identifier.
func TestCustomRemainsAName(t *testing.T) {
	parseOne[*ast.CreateEntityStmt](t, `create persistent entity Custom.Custom (Custom: String(50));`)
}

// TestAlterSettingsCustom_DropLastLeavesEmptyNotNil: nil means "not modelled" to
// the overlay, which then keeps the stored list — so dropping the last setting
// must leave an empty, non-nil list or the drop would be undone on write.
func TestAlterSettingsCustom_DropLastLeavesEmptyNotNil(t *testing.T) {
	ps := twoConfigurations()
	ps.Configuration.Configurations[0].CustomSettings = []*model.CustomSetting{{Name: "Only.One", Value: "x"}}
	writes := 0
	ctx, _ := newMockCtx(t, withBackend(customSettingsBackend(ps, &writes)))
	if err := alterSettings(ctx, parseOne[*ast.AlterSettingsStmt](t, `alter settings drop custom 'Only.One';`)); err != nil {
		t.Fatal(err)
	}
	if cs := ps.Configuration.Configurations[0].CustomSettings; cs == nil || len(cs) != 0 {
		t.Errorf("CustomSettings after dropping the last one = %#v, want empty and non-nil", cs)
	}
}

// TestODataAuthenticationCustomStillParses: CUSTOM became a token; the OData
// authentication method spelled Custom must still parse and keep its name.
func TestODataAuthenticationCustomStillParses(t *testing.T) {
	parseOne[*ast.CreateODataServiceStmt](t, "create published odata service M.A ( Path: 'a', Namespace: 'M' ) authentication Custom;")
}
