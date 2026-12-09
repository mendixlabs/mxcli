// SPDX-License-Identifier: Apache-2.0

package modulecontext

import (
	"fmt"
	"reflect"
	"testing"
)

// members makes n documents of module in community.
func members(module, community string, n int) []Member {
	out := make([]Member, n)
	for i := range out {
		out[i] = Member{Asset: fmt.Sprintf("%s.%s_%d", module, community, i), Module: module, Community: community}
	}
	return out
}

func join(parts ...[]Member) []Member {
	var out []Member
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestMultiContext_ModuleSpanningTwoClusters(t *testing.T) {
	// Sales has 6 documents in an ordering cluster and 4 in an invoicing
	// cluster: 60% and 40%, both at least a fifth.
	clusters, small := Build(join(members("Sales", "1", 6), members("Sales", "2", 4)), nil)
	if small != 0 || len(clusters) != 2 {
		t.Fatalf("clusters = %d, small = %d; want 2, 0", len(clusters), small)
	}
	if got, want := MultiContext(clusters), []Split{{Module: "Sales", Clusters: 2}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("MultiContext = %v, want %v", got, want)
	}
}

func TestMultiContext_SingleContextModuleIsSilent(t *testing.T) {
	// One cluster per module, even with a cluster spanning both modules.
	clusters, _ := Build(join(members("Sales", "1", 8), members("Stock", "2", 8), members("Stock", "1", 1)), nil)
	if got := MultiContext(clusters); len(got) != 0 {
		t.Fatalf("MultiContext = %v, want none", got)
	}
}

func TestMultiContext_UnderAFifthDoesNotCount(t *testing.T) {
	// 17 + 4 documents: the second cluster holds 4/21 = 19% of the module.
	clusters, _ := Build(join(members("Sales", "1", 17), members("Sales", "2", 4)), nil)
	if got := MultiContext(clusters); len(got) != 0 {
		t.Fatalf("MultiContext = %v, want none (19%% is under a fifth)", got)
	}
	// 16 + 4: exactly a fifth counts.
	clusters, _ = Build(join(members("Sales", "1", 16), members("Sales", "2", 4)), nil)
	if got := MultiContext(clusters); len(got) != 1 {
		t.Fatalf("MultiContext = %v, want Sales (20%% is a fifth)", got)
	}
}

func TestBuild_SmallClustersAreCountedNotKept(t *testing.T) {
	clusters, small := Build(join(members("Sales", "1", 5), members("Sales", "2", 2), members("Sales", "3", 1)), nil)
	if len(clusters) != 1 || small != 2 {
		t.Fatalf("clusters = %d, small = %d; want 1, 2", len(clusters), small)
	}
	// A small cluster is not one of the module's contexts, however large a
	// share of the module it is.
	if got := MultiContext(clusters); len(got) != 0 {
		t.Fatalf("MultiContext = %v, want none", got)
	}
}

func TestBuild_KeepFiltersBeforeSizing(t *testing.T) {
	// Marketplace documents filtered out leave a cluster of two app documents,
	// which is then small.
	all := join(members("Sales", "1", 2), members("Marketplace", "1", 5))
	clusters, small := Build(all, func(m Member) bool { return m.Module == "Sales" })
	if len(clusters) != 0 || small != 1 {
		t.Fatalf("clusters = %d, small = %d; want 0, 1", len(clusters), small)
	}
}

func TestIsAppModule(t *testing.T) {
	for _, c := range []struct {
		name, source string
		market, want bool
	}{
		{"Sales", "", false, true},
		{"System", "", false, false},
		{"MxTest", "", true, false},
		{"Atlas_Core", "Marketplace v4.1.3", false, false},
		{"Atlas_Core", "Marketplace v4.1.3", true, true},
	} {
		if got := IsAppModule(c.name, c.source, c.market); got != c.want {
			t.Errorf("IsAppModule(%q, %q, %v) = %v, want %v", c.name, c.source, c.market, got, c.want)
		}
	}
}
