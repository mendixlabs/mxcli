// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	mpinstall "github.com/mendixlabs/mxcli/cmd/mxcli/marketplace"
	mp "github.com/mendixlabs/mxcli/internal/marketplace"
)

// Installing a module whose dependencies are absent used to report success and
// leave ~50 CE1613 / CE0462 errors for the next build to discover, one missing
// layer per build cycle (ako/mxcli#1409, upstream mendixlabs/mxcli#1527). The
// install now names each missing module and widget with the command that
// installs it.

func stubMissingDeps(t *testing.T, md mpinstall.MissingDependencies, err error) *int {
	t.Helper()
	calls := 0
	orig := findMissingDependencies
	findMissingDependencies = func(string, string) (mpinstall.MissingDependencies, error) {
		calls++
		return md, err
	}
	t.Cleanup(func() { findMissingDependencies = orig })
	return &calls
}

func depTestCatalog() []mp.Content {
	return []mp.Content{
		{ContentID: 2888, Type: "Module", LatestVersion: &mp.Version{Name: "Database Connector"}},
		{ContentID: 230248, Type: "Widget", LatestVersion: &mp.Version{Name: "Markdown Viewer"}},
		{ContentID: 1, Type: "Module", LatestVersion: &mp.Version{Name: "Encryption"}},
		{ContentID: 2, Type: "Module", LatestVersion: &mp.Version{Name: "Encryption"}},
	}
}

func TestReportMissingDependencies_NamesInstallCommands(t *testing.T) {
	stubMissingDeps(t, mpinstall.MissingDependencies{
		Modules: []mpinstall.MissingModule{
			{Name: "DatabaseConnector", Count: 4, Examples: []string{"DatabaseConnector.ExecuteQuery", "DatabaseConnector.ExecuteStatement", "DatabaseConnector.JdbcConnection"}},
			{Name: "Encryption", Count: 1, Examples: []string{"Encryption.Decrypt"}},
		},
		Widgets: []string{"com.mendix.widget.web.markdownviewer.MarkdownViewer"},
	}, nil)

	var out bytes.Buffer
	reportMissingDependencies(&out, "app.mpr", "PgVectorKnowledgeBase", func() []mp.Content { return depTestCatalog() })
	s := out.String()

	for _, want := range []string{
		`"PgVectorKnowledgeBase" refers to 2 modules and 1 widget this project does not have`,
		"module DatabaseConnector (4 referenced: DatabaseConnector.ExecuteQuery, DatabaseConnector.ExecuteStatement, DatabaseConnector.JdbcConnection, ...)",
		"mxcli marketplace install 2888 -p app.mpr   # Database Connector",
		"widget com.mendix.widget.web.markdownviewer.MarkdownViewer",
		"mxcli marketplace install 230248 -p app.mpr   # Markdown Viewer",
		// Two catalog items with the module's name: not guessed between.
		`mxcli marketplace search "Encryption"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
}

// Without a catalog (--file with no fresh cache) every dependency gets a
// search command.
func TestReportMissingDependencies_NoCatalogPrintsSearch(t *testing.T) {
	stubMissingDeps(t, mpinstall.MissingDependencies{
		Modules: []mpinstall.MissingModule{{Name: "DatabaseConnector", Count: 1, Examples: []string{"DatabaseConnector.ExecuteQuery"}}},
	}, nil)
	var out bytes.Buffer
	reportMissingDependencies(&out, "app.mpr", "M", nil)
	if !strings.Contains(out.String(), `mxcli marketplace search "DatabaseConnector"`) {
		t.Errorf("want a search command, got:\n%s", out.String())
	}
}

func TestReportMissingDependencies_SilentWhenComplete(t *testing.T) {
	stubMissingDeps(t, mpinstall.MissingDependencies{}, nil)
	var out bytes.Buffer
	reportMissingDependencies(&out, "app.mpr", "M", func() []mp.Content {
		t.Fatal("the catalog must not be fetched when nothing is missing")
		return nil
	})
	if out.Len() != 0 {
		t.Errorf("want no output, got:\n%s", out.String())
	}
}

// A failed check warns and never fails the install, which has already landed.
func TestReportMissingDependencies_CheckFailureWarns(t *testing.T) {
	stubMissingDeps(t, mpinstall.MissingDependencies{}, errors.New("boom"))
	var out bytes.Buffer
	reportMissingDependencies(&out, "app.mpr", "M", nil)
	if !strings.Contains(out.String(), "Warning: could not check") || !strings.Contains(out.String(), "boom") {
		t.Errorf("got:\n%s", out.String())
	}
}

// The transplant install — the default module path — runs the check.
func TestReportTransplantInstall_ReportsMissingDependencies(t *testing.T) {
	stubPostInstall(t, nil, nil)
	calls := stubMissingDeps(t, mpinstall.MissingDependencies{
		Modules: []mpinstall.MissingModule{{Name: "DatabaseConnector", Count: 1, Examples: []string{"DatabaseConnector.ExecuteQuery"}}},
	}, nil)
	var out bytes.Buffer
	reportTransplantInstall(&out, "/p/app.mpr", "11.15.0", "PgVectorKnowledgeBase", "version 7.1.0",
		&mpinstall.UpdateResult{UnitsCopied: 7}, func() []mp.Content { return depTestCatalog() })
	if *calls != 1 {
		t.Fatalf("dependency check ran %d times, want 1", *calls)
	}
	if !strings.Contains(out.String(), "mxcli marketplace install 2888 -p /p/app.mpr") {
		t.Errorf("install output does not name the missing dependency:\n%s", out.String())
	}
}
