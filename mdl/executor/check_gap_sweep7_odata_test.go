// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 7, f151 f152 f153: each passed check -p, and MxBuild 11.16.1
// rejected the project. Every case was measured there, one project per case.

const odHead = `mdl 1;
create module OD;
create persistent entity OD.Base ( Inh: String(20) );
create persistent entity OD.K extends OD.Base ( Code: String(20) unique, Label: String(50) );
create persistent entity OD.K2 ( Code: String(20) unique );
create association OD.K_K2 from OD.K to OD.K2;
create non-persistent entity OD.Draft ( T: String(10) );
create microflow OD.ReadDrafts () returns List of OD.Draft as $R begin $R = create list of OD.Draft; return $R; end;
`

func odService(body string) string {
	return odHead + "create published odata service OD.Api ( path: 'odata/od/', version: '1.0.0', ODataVersion: OData4, namespace: 'OD.A' ) {\n" +
		body + "\n};\n"
}

func TestPublishedODataGaps(t *testing.T) {
	reported := []struct{ name, body, want string }{
		{"non-persistent, read mode source", "publish entity OD.Draft as 'Drafts' ( ReadMode: source ) expose ( T (KEY) );", "CE6603"},
		{"non-persistent, read mode left out", "publish entity OD.Draft as 'Drafts' expose ( T (KEY) );", "CE6603"},
		{"non-persistent, insert source", "publish entity OD.Draft as 'Drafts' ( ReadMode: microflow OD.ReadDrafts, Countable: No, InsertMode: source ) expose ( T (KEY) );", "CE6589"},
		{"non-persistent, delete source", "publish entity OD.Draft as 'Drafts' ( ReadMode: microflow OD.ReadDrafts, Countable: No, DeleteMode: source ) expose ( T (KEY) );", "CE6589"},
		{"entity published twice", "publish entity OD.K as 'Ks' ( ReadMode: source ) expose ( Code (KEY) );\npublish entity OD.K as 'Ks2' ( ReadMode: source ) expose ( Code (KEY) );", "CE0304"},
		{"one set name twice", "publish entity OD.K as 'Items' ( ReadMode: source ) expose ( Code (KEY) );\npublish entity OD.K2 as 'Items' ( ReadMode: source ) expose ( Code (KEY) );", "CE7036"},
		{"unknown exposed member", "publish entity OD.K as 'Ks' ( ReadMode: source ) expose ( Code (KEY), Nope );", "CE1613"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, odService(c.body)); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %s, reported:\n%s", c.want, got)
			}
		})
	}
	for _, body := range []string{
		"publish entity OD.Draft as 'Drafts' ( ReadMode: microflow OD.ReadDrafts, Countable: No ) expose ( T (KEY) );",
		"publish entity OD.K as 'Ks' ( ReadMode: source ) expose ( Code (KEY), K_K2 );\npublish entity OD.K2 as 'K2s' ( ReadMode: source ) expose ( Code (KEY) );",
		"publish entity OD.K as 'Ks' ( ReadMode: source ) expose ( Code (KEY), Inh );",
		"publish entity OD.K as 'Ks' ( ReadMode: source ) expose ( Code (KEY), Label );",
		// An association exposed from its other end, in another module
		// (bug-tests/1335 builds clean).
		"publish entity OD.K2 as 'K2s' ( ReadMode: source ) expose ( Code (KEY), K_K2 );\npublish entity OD.K as 'Ks' ( ReadMode: source ) expose ( Code (KEY) );",
	} {
		t.Run(body, func(t *testing.T) {
			if got := wfgCheck(t, odService(body)); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
