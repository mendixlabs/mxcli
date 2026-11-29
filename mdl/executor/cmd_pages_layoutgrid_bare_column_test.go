// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// A `column { … }` with no DesktopWidth was written at weight 1 — one twelfth
// of the row. Measured: mx 11.6.6 projects refuse the row (CE0535 "must add
// up to 12, but currently they add up to 1"); 11.12.6 accepts it and draws the
// column one twelfth wide. Bare columns now share what the row's stated
// widths leave of 12, as Studio Pro's row presets do; a share that is not a
// whole number is auto-fill.
func TestLayoutGridBareColumnsShareTheRow(t *testing.T) {
	for _, c := range []struct {
		row  string
		want []int
	}{
		{"column { } ", []int{12}},
		{"column { } column { } ", []int{6, 6}},
		{"column { } column { } column { } ", []int{4, 4, 4}},
		{"column (DesktopWidth: 6) { } column { } ", []int{6, 6}},
		{"column (DesktopWidth: 4) { } column { } column { } ", []int{4, 4, 4}},
		// 12 left for five columns is no whole number: auto-fill (written -1).
		{"column { } column { } column { } column { } column { } ", []int{0, 0, 0, 0, 0}},
		// Beside an auto width there is no remainder to share.
		{"column (DesktopWidth: AutoFill) { } column { } ", []int{-1, 0}},
		// Stated widths are kept as stated, a bare one is auto-fill when
		// nothing is left.
		{"column (DesktopWidth: 12) { } column { } ", []int{12, 0}},
		{"column (DesktopWidth: 6) { } column (DesktopWidth: 4) { } ", []int{6, 4}},
	} {
		t.Run(c.row, func(t *testing.T) {
			got := buildRowWeights(t, c.row)
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("weights %v, want %v", got, c.want)
			}
		})
	}
}

func buildRowWeights(t *testing.T, row string) []int {
	t.Helper()
	src := "create page M.P (Title: 'P', Layout: Atlas_Core.Atlas_Default) {\n  layoutgrid g { row { " + row + "} }\n};"
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	grid := prog.Statements[0].(*ast.CreatePageStmtV3).Widgets[0]
	pb := &pageBuilder{}
	lg, err := pb.buildLayoutGridV3(grid)
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, col := range lg.Rows[0].Columns {
		out = append(out, col.Weight)
	}
	return out
}

// MDL-GRID01: below 11.12 a row whose widths do not add up to 12 is a
// warning (CE0535 measured on 11.6.6); at 11.12 and later nothing, since 11.12.6
// and 11.14.0 accept the same rows.
func TestValidateLayoutGridRowWeights(t *testing.T) {
	page := func(row string) string {
		return "create page M.P (Title: 'P', Layout: Atlas_Core.Atlas_Default) {\n  layoutgrid g { row { " + row + "} }\n};"
	}
	at := func(major, minor int) func() backend.FullBackend {
		return func() backend.FullBackend {
			return &mock.MockBackend{
				IsConnectedFunc: func() bool { return true },
				ProjectVersionFunc: func() *types.ProjectVersion {
					return &types.ProjectVersion{MajorVersion: major, MinorVersion: minor, ProductVersion: fmt.Sprintf("%d.%d.0", major, minor)}
				},
			}
		}
	}
	count := func(src string, project func() backend.FullBackend) int {
		prog, errs := visitor.Build(src)
		if len(errs) > 0 {
			t.Fatalf("parse: %v", errs)
		}
		return len(ValidateLayoutGridRowWeights(prog, project))
	}
	for _, c := range []struct {
		row  string
		want int
	}{
		{"column { } ", 0},            // shared: 12
		{"column { } column { } ", 0}, // 6 + 6
		{"column (DesktopWidth: 6) { } column (DesktopWidth: 4) { } ", 1}, // 10
		{"column (DesktopWidth: AutoFill) { } ", 1},                       // -1
		{"column { } column { } column { } column { } column { } ", 1},    // no whole share: auto-fill
	} {
		if got := count(page(c.row), at(11, 6)); got != c.want {
			t.Errorf("11.6 %q: %d warnings, want %d", c.row, got, c.want)
		}
		if got := count(page(c.row), at(11, 12)); got != 0 {
			t.Errorf("11.12 %q: %d warnings, want none", c.row, got)
		}
	}
}
