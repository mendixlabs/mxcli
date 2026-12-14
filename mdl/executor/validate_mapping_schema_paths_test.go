// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// ako/mxcli#3084 / #3085 (mendixlabs/mxcli#2146 / #2147): a JSON member or a
// `root` step the mapping's JSON structure does not have passed check, and
// exec refused the script ("… is not a member of the JSON structure …").
// Check judged only the attribute side of a mapping line.
func TestValidateMappingSchemaPaths_3084_3085(t *testing.T) {
	elems, err := types.BuildJsonElementsFromSnippet(
		`{"content": [{"resourceId": "r", "name": "n"}], "uuid": "u"}`, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	js := &types.JsonStructure{Name: "JS", Elements: elems}
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		GetJsonStructureByQualifiedNameFunc: func(m, n string) (*types.JsonStructure, error) {
			if m == "M" && n == "JS" {
				return js, nil
			}
			return nil, nil
		},
		ListJsonStructuresFunc: func() ([]*types.JsonStructure, error) { return []*types.JsonStructure{js}, nil },
	}
	open := func() backend.FullBackend { return mb }
	check := func(src string) string {
		t.Helper()
		var msgs []string
		for _, v := range ValidateMappingSchemaPaths(mapProgram(t, "mdl 1;\n"+src), open) {
			msgs = append(msgs, v.Message)
		}
		return strings.Join(msgs, "\n")
	}

	cases := []struct {
		name, src, want string
	}{
		{"import: members resolve (control)",
			`create import mapping M.IMM with json structure M.JS root content { create M.C { ResourceId = resourceId, Name = name } };`, ""},
		{"import: misspelt member (#3084)",
			`create import mapping M.IMM with json structure M.JS root content { create M.C { ResourceId = resourceId, Name = namex } };`,
			`"namex" is not a member of the JSON structure`},
		{"import: misspelt root (#3085)",
			`create import mapping M.IMM with json structure M.JS root contentz { create M.C { ResourceId = resourceId, Name = name } };`,
			`root "contentz": "contentz" is not a member of the schema`},
		{"import: top-level misspelt member",
			`create import mapping M.IMM with json structure M.JS { create M.C { URL = uuidx } };`,
			`"uuidx" is not a member`},
		{"export: members resolve (control)",
			`create export mapping M.EMM with json structure M.JS { M.C { uuid = URL } };`, ""},
		{"export: misspelt member",
			`create export mapping M.EMM with json structure M.JS { M.C { uuidx = URL } };`,
			`"uuidx" is not a member`},
		{"export: misspelt root",
			`create export mapping M.EMM with json structure M.JS root contentz { M.C { name = Name } };`,
			`"contentz" is not a member of the schema`},
		// A structure the script creates is exec's to build first; not judged.
		{"script-created structure is not judged",
			"create json structure M.JS snippet '{\"other\": 1}';\n" +
				`create import mapping M.IMM with json structure M.JS { create M.C { URL = uuidx } };`, ""},
	}
	for _, tc := range cases {
		got := check(tc.src)
		if tc.want == "" {
			if got != "" {
				t.Errorf("%s: unexpected violation: %s", tc.name, got)
			}
			continue
		}
		if !strings.Contains(got, tc.want) || !strings.Contains(got, "available:") {
			t.Errorf("%s: want %q naming what is available, got %q", tc.name, tc.want, got)
		}
	}
}
