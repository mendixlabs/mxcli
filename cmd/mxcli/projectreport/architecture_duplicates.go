// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Duplicated microflows (ako/mxcli#2916): flows copied and then left to drift,
// so a fix lands in one copy and not the other. Read from the catalog's source
// table, the MDL of every microflow and nanoflow: the bodies are compared with
// layout and variable names taken out, and nothing else.

// Duplicate is a family of flows that are copies of each other: flows with
// the same body, and flows similar to them or to each other, joined.
type Duplicate struct {
	Members []string `json:"members"` // sorted
	// Same is true when every member has the same body.
	Same bool `json:"same"`
	// MinSimilarity and MaxSimilarity range over the similar pairs found:
	// the share of the larger flow's statements the two have in common.
	MinSimilarity float64 `json:"minSimilarity"`
	MaxSimilarity float64 `json:"maxSimilarity"`
	// Statements is the largest member's.
	Statements int `json:"statements"`
	// Identical lists the sets of members with the same body, in a family
	// that is not all the same.
	Identical [][]string `json:"identical,omitempty"`
}

// Key is the annotation key: duplicate:<first member>.
func (d Duplicate) Key() string { return "duplicate:" + d.Members[0] }

const (
	dupMinStatements = 5    // tiny flows coincide without being copies
	dupMinSimilarity = 0.8  // of the larger flow's statements
	dupCommonShare   = 0.05 // a statement in more flows than this pairs nothing…
	dupCommonMin     = 20   // …unless they are this few
)

var (
	flowVar    = regexp.MustCompile(`\$[A-Za-z_]\w*`)
	flowString = regexp.MustCompile(`'(?:[^']|'')*'`)
)

// normalizeFlowBody is a flow's statements as compared: the lines between
// begin and end, without layout annotations and comments, with variables
// renamed in order of first use. String literals are kept as written.
func normalizeFlowBody(src string) []string {
	var out []string
	vars := map[string]string{}
	in := false
	for _, l := range strings.Split(src, "\n") {
		s := strings.TrimSpace(l)
		switch {
		case !in:
			in = s == "begin"
			continue
		case s == "end;":
			return out
		case s == "" || strings.HasPrefix(s, "@") || strings.HasPrefix(s, "//") || strings.HasPrefix(s, "/*"):
			continue
		}
		// Rename outside string literals only.
		var b strings.Builder
		last := 0
		for _, lit := range flowString.FindAllStringIndex(s, -1) {
			b.WriteString(renameVars(s[last:lit[0]], vars))
			b.WriteString(s[lit[0]:lit[1]])
			last = lit[1]
		}
		b.WriteString(renameVars(s[last:], vars))
		out = append(out, b.String())
	}
	return out
}

func renameVars(s string, vars map[string]string) string {
	return flowVar.ReplaceAllStringFunc(s, func(v string) string {
		n, ok := vars[v]
		if !ok {
			n = fmt.Sprintf("$v%d", len(vars))
			vars[v] = n
		}
		return n
	})
}

// findDuplicates joins flows with the same body, and similar flows, into
// families. Similar is compared once per body, through its first flow.
func findDuplicates(flows map[string][]string) []Duplicate {
	names := make([]string, 0, len(flows))
	for n, b := range flows {
		if len(b) >= dupMinStatements {
			names = append(names, n)
		}
	}
	sort.Strings(names)

	// Same: identical bodies. reps are each body's first flow.
	byBody := map[string][]string{}
	var reps []string
	for _, n := range names {
		k := strings.Join(flows[n], "\n")
		if len(byBody[k]) == 0 {
			reps = append(reps, n)
		}
		byBody[k] = append(byBody[k], n)
	}
	group := func(r string) []string { return byBody[strings.Join(flows[r], "\n")] }

	// Similar: candidates share a statement that is not everywhere.
	counts := make([]map[string]int, len(reps))
	index := map[string][]int{}
	for i, r := range reps {
		counts[i] = map[string]int{}
		for _, s := range flows[r] {
			if counts[i][s] == 0 {
				index[s] = append(index[s], i)
			}
			counts[i][s]++
		}
	}
	parent := make([]int, len(reps))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	type pair struct {
		i, j int
		sim  float64
	}
	var pairs []pair
	common := max(dupCommonMin, int(dupCommonShare*float64(len(reps))))
	for i := range reps {
		seen := map[int]bool{}
		for s := range counts[i] {
			if len(index[s]) > common {
				continue
			}
			for _, j := range index[s] {
				if j <= i || seen[j] {
					continue
				}
				seen[j] = true
				a, b := flows[reps[i]], flows[reps[j]]
				larger := max(len(a), len(b))
				if float64(min(len(a), len(b))) < dupMinSimilarity*float64(larger) {
					continue
				}
				shared := 0
				for t, n := range counts[i] {
					shared += min(n, counts[j][t])
				}
				if sim := float64(shared) / float64(larger); sim >= dupMinSimilarity {
					pairs = append(pairs, pair{i, j, sim})
					parent[find(i)] = find(j)
				}
			}
		}
	}

	fams := map[int]*Duplicate{}
	var roots []int
	for i, r := range reps {
		g := group(r)
		root := find(i)
		f := fams[root]
		if f == nil {
			f = &Duplicate{Same: true, MinSimilarity: 1, MaxSimilarity: 1}
			fams[root] = f
			roots = append(roots, root)
		}
		f.Members = append(f.Members, g...)
		f.Statements = max(f.Statements, len(flows[r]))
		if len(g) > 1 {
			f.Identical = append(f.Identical, g)
		}
	}
	for _, p := range pairs {
		f := fams[find(p.i)]
		if f.Same {
			f.Same, f.MinSimilarity, f.MaxSimilarity = false, p.sim, p.sim
		}
		f.MinSimilarity, f.MaxSimilarity = min(f.MinSimilarity, p.sim), max(f.MaxSimilarity, p.sim)
	}
	var out []Duplicate
	for _, root := range roots {
		f := fams[root]
		if len(f.Members) < 2 {
			continue
		}
		sort.Strings(f.Members)
		if f.Same {
			f.Identical = nil
		}
		out = append(out, *f)
	}
	// Same first, then most alike; larger families and flows before smaller.
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.Same != b.Same:
			return a.Same
		case a.MaxSimilarity != b.MaxSimilarity:
			return a.MaxSimilarity > b.MaxSimilarity
		case len(a.Members) != len(b.Members):
			return len(a.Members) > len(b.Members)
		case a.Statements != b.Statements:
			return a.Statements > b.Statements
		}
		return a.Members[0] < b.Members[0]
	})
	return out
}

// collectDuplicates reads the app's flows from the source table.
func collectDuplicates(q Querier, inApp func(string) bool, excl docFilter) ([]Duplicate, bool, error) {
	rs, err := rows(q, `SELECT QualifiedName, ModuleName, SourceText FROM source WHERE ObjectType IN ('MICROFLOW', 'NANOFLOW')`)
	if err != nil {
		return nil, false, err
	}
	flows := map[string][]string{}
	for _, r := range rs {
		if !inApp(r["ModuleName"]) || excl.out(r["QualifiedName"]) {
			continue
		}
		flows[r["QualifiedName"]] = normalizeFlowBody(r["SourceText"])
	}
	return findDuplicates(flows), len(rs) > 0, nil
}

// duplicatesSection is the page's section on them.
func duplicatesSection(d ArchitectureData, ann *Annotations) Section {
	s := Section{ID: "duplicates", Title: "Duplicated microflows",
		Intro: fmt.Sprintf("Microflows and nanoflows in the app's modules with the same body (*same*) or most of it (*similar*: the share of the larger flow's statements the two have in common, at least %.0f%%), compared with layout and variable names taken out. Flows under %d statements are not compared. A copy drifts: merge it into one flow with a parameter for what differs. A row is a family: flows with the same body and flows similar to them or to each other. Annotate `duplicate:<first flow>` (as listed), e.g. status `intended` for generated code.", 100*dupMinSimilarity, dupMinStatements)}
	if !d.SourceIndexed {
		s.Blocks = []Block{Callout{Kind: "warn", Text: "Not checked: microflow bodies were not indexed (`--no-source`, or `refresh catalog source` was not run)."}}
		return s
	}
	if len(d.Duplicates) == 0 {
		s.Blocks = []Block{Para{Text: "None found."}}
		return s
	}
	t := Table{Columns: []string{"Flows", "How alike", "Statements", "Status", "Key"}}
	for _, g := range d.Duplicates {
		var ms []string
		for _, m := range g.Members {
			ms = append(ms, "`"+m+"`")
		}
		flows := strings.Join(ms, ", ")
		alike, cls := "same", "warn"
		if !g.Same {
			alike, cls = fmt.Sprintf("similar (%.0f%%)", 100*g.MaxSimilarity), "info"
			if lo := fmt.Sprintf("%.0f", 100*g.MinSimilarity); lo != fmt.Sprintf("%.0f", 100*g.MaxSimilarity) {
				alike = fmt.Sprintf("similar (%s–%.0f%%)", lo, 100*g.MaxSimilarity)
			}
			for _, set := range g.Identical {
				var names []string
				for _, m := range set {
					names = append(names, "`"+m+"`")
				}
				alike += "; the same: " + strings.Join(names, " = ")
			}
		}
		status := "open"
		if n, ok := ann.Get(g.Key()); ok {
			status = joinNote(nonEmpty(n.Status, "open"), n.Note, "")
			cls = "ok"
		}
		t.Rows = append(t.Rows, []string{flows, alike, fmt.Sprint(g.Statements), status, "`" + g.Key() + "`"})
		t.Classes = append(t.Classes, []string{"", "", "num", cls, ""})
	}
	s.Blocks = []Block{t}
	return s
}

// duplicatedFlows is how many flows are in a group or pair.
func duplicatedFlows(ds []Duplicate) int {
	seen := map[string]bool{}
	for _, d := range ds {
		for _, m := range d.Members {
			seen[m] = true
		}
	}
	return len(seen)
}
