// SPDX-License-Identifier: Apache-2.0

package versions

import "testing"

// Load parses the embedded registry once per process. The executor's version
// gates call it for every gated statement, and parsing the three YAML files each
// time was 1.55 s of a 22 s run that creates 600 pages (ako/mxcli#2160's
// re-profile). The data is embedded, so the answer cannot change, and nothing
// mutates a loaded Registry: its methods build new result slices.
//
// The control is the code before the fix, which parsed on every call: 5 parses
// here.
func TestLoadParsesTheEmbeddedRegistryOnce(t *testing.T) {
	before := registryParses.Load()
	var first *Registry
	for i := 0; i < 5; i++ {
		r, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = r
		} else if r != first {
			t.Fatalf("call %d returned a different registry", i+1)
		}
	}
	// At most one: an earlier test in this process may already have parsed it.
	if n := registryParses.Load() - before; n > 1 {
		t.Fatalf("Load parsed the embedded registry %d times for 5 calls, want at most 1", n)
	}
	if _, ok := first.Lookup("pages", "page_parameters"); !ok && len(first.Keys()) == 0 {
		t.Fatal("the shared registry is empty")
	}
}
