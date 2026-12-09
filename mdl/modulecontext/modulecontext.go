// SPDX-License-Identifier: Apache-2.0

// Package modulecontext decides which modules may hold more than one bounded
// context, from the Leiden clusters the catalog's communities pass computes.
//
// It is the one place that decision is made. The architecture report lists
// "Modules that may hold more than one context" from it, and lint rule ARCH004
// reports the same modules, so the per-change gate and the report agree
// (ako/mxcli#2953). The test is deliberately not a size or a document count:
// one module is right for an app that is one context and wrong when it holds
// several, and the clusters are what tell those apart.
package modulecontext

import "sort"

// MinClusterSize is the smallest cluster that counts. Smaller ones are
// counted only, so a small or early app may give no signal at all.
const MinClusterSize = 3

// MinShare is the share of a module's clustered documents a cluster must hold
// to count as one of the module's contexts: at least a fifth.
const MinShare = 0.2

// Member is one document's cluster membership, as the catalog stores it.
type Member struct {
	Asset     string
	Module    string
	Community string
}

// Cluster is one Leiden community restricted to the modules being assessed.
type Cluster struct {
	ID string
	// KeyMember is the cluster's first member in the order given — the most
	// central one when the caller orders by PageRank, as the report does.
	KeyMember string
	Size      int
	Members   []string
	ByModule  map[string]int
}

// Build groups members into clusters, in order of each cluster's first member,
// keeping only those keep accepts (nil keeps all). Clusters under
// MinClusterSize documents are dropped and counted in small.
func Build(members []Member, keep func(Member) bool) (clusters []Cluster, small int) {
	byID := map[string]*Cluster{}
	var order []string
	for _, m := range members {
		if keep != nil && !keep(m) {
			continue
		}
		c := byID[m.Community]
		if c == nil {
			c = &Cluster{ID: m.Community, KeyMember: m.Asset, ByModule: map[string]int{}}
			byID[m.Community] = c
			order = append(order, m.Community)
		}
		c.Size++
		c.ByModule[m.Module]++
		c.Members = append(c.Members, m.Asset)
	}
	for _, id := range order {
		c := byID[id]
		if c.Size < MinClusterSize {
			small++
			continue
		}
		clusters = append(clusters, *c)
	}
	return clusters, small
}

// Spread returns, per module, how many clusters hold at least MinShare of the
// module's documents across all the clusters given. Each element of byModule
// is one cluster's document count per module.
func Spread(byModule []map[string]int) map[string]int {
	totals := map[string]int{}
	for _, c := range byModule {
		for m, n := range c {
			totals[m] += n
		}
	}
	spread := map[string]int{}
	for _, c := range byModule {
		for m, n := range c {
			if n > 0 && totals[m] > 0 && float64(n)/float64(totals[m]) >= MinShare {
				spread[m]++
			}
		}
	}
	return spread
}

// Split is a module that may hold more than one context.
type Split struct {
	Module   string
	Clusters int // clusters holding at least MinShare of its documents
}

// MultiContext returns the modules spread over more than one cluster, by name.
func MultiContext(clusters []Cluster) []Split {
	byModule := make([]map[string]int, len(clusters))
	for i, c := range clusters {
		byModule[i] = c.ByModule
	}
	var out []Split
	for m, n := range Spread(byModule) {
		if n > 1 {
			out = append(out, Split{Module: m, Clusters: n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Module < out[j].Module })
	return out
}

// alwaysOutside are modules that are never the app's own, even with no
// Marketplace source: the platform module and the test runner's injected one.
var alwaysOutside = map[string]bool{"System": true, "MxTest": true}

// IsAppModule reports whether a module is the app's own by default: not the
// platform or test-runner module and not from the Marketplace (no source).
// Marketplace and platform modules are infrastructure nobody on the team
// wrote, and would dominate the clusters (ako/mxcli#2222).
func IsAppModule(name, source string, includeMarketplace bool) bool {
	return !alwaysOutside[name] && (includeMarketplace || source == "")
}
