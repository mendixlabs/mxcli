// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"reflect"
	"testing"
)

func TestParseModuleNames(t *testing.T) {
	cases := []struct {
		name, in string
		want     []string
		ok       bool
	}{
		{"array", `[{"moduleName":"A","writable":true},{"moduleName":"B"}]`, []string{"A", "B"}, true},
		{"wrapped", `{"modules":[{"moduleName":"A"}]}`, []string{"A"}, true},
		{"empty list is not understood", `[]`, nil, false},
		{"text", `not json`, nil, false},
		{"unnamed entries", `[{"x":1}]`, nil, false},
	}
	for _, c := range cases {
		got, ok := parseModuleNames(c.in)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, %v; want %v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestRouteProbeWhy(t *testing.T) {
	p := &RouteProbe{Features: []Capability{
		{Key: "a", Available: true},
		{Key: "b", Note: "note"},
		{Key: "c", Note: "note", Blocker: "tool missing"},
	}}
	if p.Why("a") != "" || p.Why("b") != "note" || p.Why("c") != "tool missing" || p.Why("zz") == "" {
		t.Errorf("Why: %q %q %q %q", p.Why("a"), p.Why("b"), p.Why("c"), p.Why("zz"))
	}
}
