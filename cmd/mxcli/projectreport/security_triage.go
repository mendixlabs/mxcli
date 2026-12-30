// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// The three triage patterns of ako/mxcli#3370: places a tool can find but only
// a person can judge. Each item is a candidate with a status from the
// annotations, never a finding: "no counter found" is not "no limit", since a
// limit may sit in front of the app.

// GuessableLookup is a microflow the anonymous role may call that retrieves a
// persistent object by equality on a value the caller passes in.
type GuessableLookup struct {
	Flow   string      `json:"flow"`
	Entity string      `json:"entity"`
	Keys   []LookupKey `json:"keys"`
	// Counters are attributes named like an attempt counter that the flow, or
	// a sub-microflow it calls, writes. Empty is "none found", not "no limit".
	Counters []string `json:"counters,omitempty"`
	// CalledFrom are nanoflows that call the flow.
	CalledFrom []string `json:"calledFrom,omitempty"`
}

// LookupKey is one attribute the lookup compares to a parameter.
type LookupKey struct {
	Attribute string `json:"attribute"`
	Param     string `json:"param"`
	Type      string `json:"type"` // the attribute's type, e.g. AutoNumber, String(20)
	// Sequential: an AutoNumber, so the next value is the last plus one.
	Sequential bool `json:"sequential,omitempty"`
}

// SaveSideCandidate is a microflow a client role may call that takes a
// non-persistent object whose members the role may write, and copies some of
// them into a persistent object: a rule checked only on the page is not
// checked here.
type SaveSideCandidate struct {
	Flow   string         `json:"flow"`
	Roles  []string       `json:"roles"`
	Param  string         `json:"param"`
	Entity string         `json:"entity"`
	Stored []StoredMember `json:"stored"`
}

// StoredMember is a client-writable member that a create or change in the flow
// copies into a persistent entity.
type StoredMember struct {
	Member string `json:"member"`
	Into   string `json:"into"`
	// Checked: a decision in the flow reads the member.
	Checked bool `json:"checked,omitempty"`
}

// UnattendedDelete is a flow run by a scheduled event or the after-startup
// microflow that retrieves an entity without a constraint and deletes the
// result.
type UnattendedDelete struct {
	Flow     string `json:"flow"`
	Entity   string `json:"entity"`
	Trigger  string `json:"trigger"`
	Schedule string `json:"schedule"`
}

var (
	// [Attr = $P], [Path/Attr = $P] and the mirror; $P must not be a path
	// itself ($P/Attr is an object the caller did not type).
	eqAttrParam = regexp.MustCompile(`([A-Za-z_][\w.]*(?:/[A-Za-z_][\w.]*)*)\s*=\s*\$([A-Za-z_]\w*)\b(/?)`)
	eqParamAttr = regexp.MustCompile(`\$([A-Za-z_]\w*)\b(/?)\s*=\s*([A-Za-z_][\w.]*(?:/[A-Za-z_][\w.]*)*)`)
	counterName = regexp.MustCompile(`(?i)attempt|tries|retr(y|ies)|fail|count|lock|throttl`)
	primitive   = map[string]bool{"String": true, "Integer": true, "Long": true, "Decimal": true, "AutoNumber": true}
)

// triageInput is what the three patterns share with the rest of the review.
type triageInput struct {
	app          map[string]bool
	userRolesOf  map[string][]string // module role → user roles
	isPersistent func(string) bool
	entityType   map[string]string
	afterStartup string
}

func collectTriage(q Querier, d *SecurityData, in triageInput) error {
	grants, err := rows(q, `SELECT ModuleRoleName, ElementName FROM permissions
		WHERE ElementType = 'MICROFLOW' AND AccessType = 'EXECUTE'`)
	if err != nil {
		return err
	}
	flowRoles := map[string][]string{}
	for _, g := range grants {
		for _, ur := range in.userRolesOf[g["ModuleRoleName"]] {
			flowRoles[g["ElementName"]] = appendUnique(flowRoles[g["ElementName"]], ur)
		}
	}
	params, err := rows(q, `SELECT MicroflowQualifiedName, Name, ParameterType FROM microflow_parameters ORDER BY MicroflowQualifiedName, Ordinal`)
	if err != nil {
		return err
	}
	paramsOf := map[string][]map[string]string{}
	for _, p := range params {
		paramsOf[p["MicroflowQualifiedName"]] = append(paramsOf[p["MicroflowQualifiedName"]], p)
	}
	acts, err := rows(q, `SELECT Id, ActivityType, MicroflowQualifiedName, COALESCE(EntityRef, '') AS EntityRef,
		COALESCE(ActionType, '') AS ActionType, COALESCE(RetrieveSource, '') AS RetrieveSource,
		COALESCE(OutputVariable, '') AS OutputVariable, COALESCE(InputVariable, '') AS InputVariable
		FROM activities ORDER BY MicroflowQualifiedName, Sequence`)
	if err != nil {
		return err
	}
	actsOf := map[string][]map[string]string{}
	actByID := map[string]map[string]string{}
	for _, a := range acts {
		actsOf[a["MicroflowQualifiedName"]] = append(actsOf[a["MicroflowQualifiedName"]], a)
		actByID[a["Id"]] = a
	}
	exprs, err := rows(q, `SELECT ActivityId, MicroflowQualifiedName, OwnerType, Kind, Text FROM flow_expressions ORDER BY MicroflowQualifiedName, Ordinal`)
	if err != nil {
		return err
	}
	exprsOf := map[string][]map[string]string{}
	constrained := map[string]bool{} // retrieve activity id → has an XPath
	for _, e := range exprs {
		exprsOf[e["MicroflowQualifiedName"]] = append(exprsOf[e["MicroflowQualifiedName"]], e)
		if e["Kind"] == "xpath" && strings.TrimSpace(e["Text"]) != "" {
			constrained[e["ActivityId"]] = true
		}
	}
	calls, err := LoadCallGraph(q)
	if err != nil {
		return err
	}

	if err := collectLookups(q, d, in, flowRoles, paramsOf, actByID, exprsOf, calls); err != nil {
		return err
	}
	if err := collectSaveSide(q, d, in, flowRoles, paramsOf, actByID, exprsOf); err != nil {
		return err
	}
	return collectBulkDeletes(q, d, in, actsOf, constrained, calls)
}

func collectLookups(q Querier, d *SecurityData, in triageInput, flowRoles map[string][]string,
	paramsOf map[string][]map[string]string, actByID map[string]map[string]string,
	exprsOf map[string][]map[string]string, calls CallGraph) error {
	s := d.Settings
	if !s.Known || !s.GuestAccess || s.GuestRole == "" {
		return nil
	}
	attrs, err := rows(q, `SELECT EntityQualifiedName, Name, COALESCE(DataType, '') AS DataType, COALESCE(Length, 0) AS Length FROM attributes`)
	if err != nil {
		return err
	}
	attrType := map[string]map[string]string{}
	for _, a := range attrs {
		if attrType[a["EntityQualifiedName"]] == nil {
			attrType[a["EntityQualifiedName"]] = map[string]string{}
		}
		t := a["DataType"]
		if t == "String" && a["Length"] != "" && a["Length"] != "0" {
			t += "(" + a["Length"] + ")"
		}
		attrType[a["EntityQualifiedName"]][a["Name"]] = t
	}
	// What each flow changes or creates, and the attributes it names: a
	// counter is an attribute named like one on an entity the flow writes.
	wr, err := rows(q, `SELECT DISTINCT SourceName, TargetName FROM refs WHERE SourceType = 'MICROFLOW' AND RefKind IN ('change', 'create')`)
	if err != nil {
		return err
	}
	writes := map[string]map[string]bool{}
	for _, w := range wr {
		if writes[w["SourceName"]] == nil {
			writes[w["SourceName"]] = map[string]bool{}
		}
		writes[w["SourceName"]][w["TargetName"]] = true
	}
	mem, err := rows(q, `SELECT DISTINCT SourceName, TargetName FROM refs WHERE SourceType = 'MICROFLOW' AND TargetType = 'ATTRIBUTE'`)
	if err != nil {
		return err
	}
	members := map[string][]string{}
	for _, m := range mem {
		members[m["SourceName"]] = append(members[m["SourceName"]], m["TargetName"])
	}
	nf, err := rows(q, `SELECT DISTINCT SourceName, TargetName FROM refs WHERE SourceType = 'NANOFLOW' AND TargetType = 'MICROFLOW' AND RefKind = 'call'`)
	if err != nil {
		return err
	}
	callers := map[string][]string{}
	for _, r := range nf {
		callers[r["TargetName"]] = appendUnique(callers[r["TargetName"]], r["SourceName"])
	}

	var flows []string
	for f, roles := range flowRoles {
		if in.app[moduleOf(f)] && containsStr(roles, s.GuestRole) {
			flows = append(flows, f)
		}
	}
	sort.Strings(flows)
	for _, flow := range flows {
		prim := map[string]bool{}
		for _, p := range paramsOf[flow] {
			if primitive[p["ParameterType"]] {
				prim[p["Name"]] = true
			}
		}
		if len(prim) == 0 {
			continue
		}
		byEntity := map[string]*GuessableLookup{}
		var order []string
		for _, e := range exprsOf[flow] {
			a := actByID[e["ActivityId"]]
			if e["Kind"] != "xpath" || a == nil || a["RetrieveSource"] != catalog.RetrieveSourceDatabase {
				continue
			}
			ent := a["EntityRef"]
			if !in.isPersistent(ent) {
				continue
			}
			for _, k := range xpathParamEqualities(e["Text"], prim) {
				l := byEntity[ent]
				if l == nil {
					l = &GuessableLookup{Flow: flow, Entity: ent}
					byEntity[ent] = l
					order = append(order, ent)
				}
				k.Type = attrType[ent][k.Attribute]
				k.Sequential = k.Type == "AutoNumber"
				l.Keys = append(l.Keys, k)
			}
		}
		if len(order) == 0 {
			continue
		}
		var counters []string
		for _, f := range calls.Closure([]string{flow}) {
			for _, m := range members[f] {
				i := strings.LastIndexByte(m, '.')
				if i < 0 || !writes[f][m[:i]] || !counterName.MatchString(m[i+1:]) {
					continue
				}
				counters = appendUnique(counters, m)
			}
		}
		sort.Strings(counters)
		sort.Strings(callers[flow])
		for _, ent := range order {
			l := byEntity[ent]
			l.Counters, l.CalledFrom = counters, callers[flow]
			d.Lookups = append(d.Lookups, *l)
		}
	}
	return nil
}

// xpathParamEqualities finds [Attr = $P] (either way round) for a parameter
// in params, in the order written. A path to the attribute keeps only the
// attribute's name.
func xpathParamEqualities(x string, params map[string]bool) []LookupKey {
	type hit struct {
		at int
		k  LookupKey
	}
	var hits []hit
	seen := map[[2]string]bool{}
	add := func(at int, attr, param string) {
		if i := strings.LastIndexByte(attr, '/'); i >= 0 {
			attr = attr[i+1:]
		}
		if !params[param] || strings.HasPrefix(attr, "System.") || seen[[2]string{attr, param}] {
			return
		}
		seen[[2]string{attr, param}] = true
		hits = append(hits, hit{at, LookupKey{Attribute: attr, Param: param}})
	}
	for _, m := range eqAttrParam.FindAllStringSubmatchIndex(x, -1) {
		if x[m[6]:m[7]] == "/" {
			continue
		}
		add(m[0], x[m[2]:m[3]], x[m[4]:m[5]])
	}
	for _, m := range eqParamAttr.FindAllStringSubmatchIndex(x, -1) {
		if x[m[4]:m[5]] == "/" {
			continue
		}
		add(m[0], x[m[6]:m[7]], x[m[2]:m[3]])
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].at < hits[j].at })
	out := make([]LookupKey, len(hits))
	for i, h := range hits {
		out[i] = h.k
	}
	return out
}

func collectSaveSide(q Querier, d *SecurityData, in triageInput, flowRoles map[string][]string,
	paramsOf map[string][]map[string]string, actByID map[string]map[string]string,
	exprsOf map[string][]map[string]string) error {
	mw, err := rows(q, `SELECT ModuleRoleName, ElementName, MemberName FROM permissions
		WHERE ElementType = 'ENTITY' AND AccessType = 'MEMBER_WRITE' AND COALESCE(MemberName, '') != ''`)
	if err != nil {
		return err
	}
	// entity → user role → writable member (short name, or the association's
	// qualified name).
	writable := map[string]map[string]map[string]bool{}
	for _, r := range mw {
		ent, member := r["ElementName"], r["MemberName"]
		if strings.HasPrefix(member, ent+".") {
			member = member[len(ent)+1:]
		}
		for _, ur := range in.userRolesOf[r["ModuleRoleName"]] {
			if writable[ent] == nil {
				writable[ent] = map[string]map[string]bool{}
			}
			if writable[ent][ur] == nil {
				writable[ent][ur] = map[string]bool{}
			}
			writable[ent][ur][member] = true
		}
	}
	var flows []string
	for f := range flowRoles {
		if in.app[moduleOf(f)] {
			flows = append(flows, f)
		}
	}
	sort.Strings(flows)
	for _, flow := range flows {
		for _, p := range paramsOf[flow] {
			t := p["ParameterType"]
			if !strings.HasPrefix(t, "Object:") {
				continue
			}
			ent := strings.TrimPrefix(t, "Object:")
			if in.entityType[ent] != "NON_PERSISTENT" || writable[ent] == nil {
				continue
			}
			can := map[string]bool{}
			var roles []string
			for _, r := range flowRoles[flow] {
				if ms := writable[ent][r]; len(ms) > 0 {
					roles = append(roles, r)
					for m := range ms {
						can[m] = true
					}
				}
			}
			if len(roles) == 0 {
				continue
			}
			sort.Strings(roles)
			read := regexp.MustCompile(`\$` + regexp.QuoteMeta(p["Name"]) + `/([A-Za-z_][\w.]*)`)
			membersIn := func(text string) []string {
				var out []string
				for _, m := range read.FindAllStringSubmatch(text, -1) {
					if can[m[1]] {
						out = appendUnique(out, m[1])
					}
				}
				return out
			}
			checked := map[string]bool{}
			type into struct{ member, entity string }
			var stored []into
			seen := map[into]bool{}
			for _, e := range exprsOf[flow] {
				a := actByID[e["ActivityId"]]
				if a == nil {
					continue
				}
				switch {
				case a["ActivityType"] == "ExclusiveSplit":
					for _, m := range membersIn(e["Text"]) {
						checked[m] = true
					}
				case e["OwnerType"] == "Microflows$ChangeActionItem" && in.isPersistent(a["EntityRef"]):
					for _, m := range membersIn(e["Text"]) {
						k := into{m, a["EntityRef"]}
						if !seen[k] {
							seen[k] = true
							stored = append(stored, k)
						}
					}
				}
			}
			if len(stored) == 0 {
				continue
			}
			c := SaveSideCandidate{Flow: flow, Roles: roles, Param: p["Name"], Entity: ent}
			for _, s := range stored {
				c.Stored = append(c.Stored, StoredMember{Member: s.member, Into: s.entity, Checked: checked[s.member]})
			}
			sort.Slice(c.Stored, func(i, j int) bool {
				if c.Stored[i].Member != c.Stored[j].Member {
					return c.Stored[i].Member < c.Stored[j].Member
				}
				return c.Stored[i].Into < c.Stored[j].Into
			})
			d.SaveSide = append(d.SaveSide, c)
		}
	}
	return nil
}

func collectBulkDeletes(q Querier, d *SecurityData, in triageInput, actsOf map[string][]map[string]string,
	constrained map[string]bool, calls CallGraph) error {
	type trigger struct{ root, label, schedule string }
	var triggers []trigger
	if in.afterStartup != "" {
		triggers = append(triggers, trigger{in.afterStartup, "after startup `" + in.afterStartup + "`", "on every start"})
	}
	ses, err := rows(q, `SELECT QualifiedName, COALESCE(Microflow, '') AS Microflow, COALESCE(RepeatDescription, '') AS RepeatDescription,
		COALESCE(Enabled, 0) AS Enabled FROM scheduled_events ORDER BY QualifiedName`)
	if err != nil {
		return err
	}
	for _, se := range ses {
		if se["Microflow"] == "" || !in.app[moduleOf(se["QualifiedName"])] {
			continue
		}
		state := "disabled"
		if se["Enabled"] == "1" || strings.EqualFold(se["Enabled"], "true") {
			state = "enabled"
		}
		sched := state
		if se["RepeatDescription"] != "" {
			sched = se["RepeatDescription"] + ", " + state
		}
		triggers = append(triggers, trigger{se["Microflow"], "scheduled event `" + se["QualifiedName"] + "`", sched})
	}
	// Per flow, the entities it retrieves without a constraint and deletes.
	cache := map[string][]string{}
	deletesAll := func(flow string) []string {
		if v, ok := cache[flow]; ok {
			return v
		}
		all := map[string]string{}  // variable → entity, retrieved without a constraint
		iter := map[string]string{} // loop iterator → list variable
		for _, a := range actsOf[flow] {
			switch {
			case a["ActionType"] == "RetrieveAction" && a["RetrieveSource"] == catalog.RetrieveSourceDatabase && !constrained[a["Id"]] && a["OutputVariable"] != "":
				all[a["OutputVariable"]] = a["EntityRef"]
			case a["ActivityType"] == "LoopedActivity" && a["OutputVariable"] != "":
				iter[a["OutputVariable"]] = a["InputVariable"]
			}
		}
		var out []string
		for _, a := range actsOf[flow] {
			if a["ActionType"] != "DeleteObjectAction" {
				continue
			}
			v := a["InputVariable"]
			ent, ok := all[v]
			if !ok {
				ent, ok = all[iter[v]]
			}
			if ok && ent != "" && in.isPersistent(ent) {
				out = appendUnique(out, ent)
			}
		}
		sort.Strings(out)
		cache[flow] = out
		return out
	}
	seen := map[[3]string]bool{}
	for _, t := range triggers {
		for _, flow := range calls.Closure([]string{t.root}) {
			for _, ent := range deletesAll(flow) {
				k := [3]string{flow, ent, t.label}
				if seen[k] {
					continue
				}
				seen[k] = true
				d.BulkDeletes = append(d.BulkDeletes, UnattendedDelete{Flow: flow, Entity: ent, Trigger: t.label, Schedule: t.schedule})
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------- render

func triageStatus(ann *Annotations, key string) (string, string) {
	if n, ok := ann.Get(key); ok {
		st := nonEmpty(n.Status, "open")
		cls := statusClass(st)
		if st == "accepted" || st == "intended" {
			cls = "info"
		}
		return joinNote(st, n.Note, ""), cls
	}
	return "open · `" + key + "`", ""
}

// openTriage counts the triage items no annotation has closed.
func openTriage(d SecurityData, ann *Annotations) int {
	n := 0
	for _, k := range triageKeys(d) {
		if note, ok := ann.Peek(k); !ok || note.Status == "" || note.Status == "open" || note.Status == "real" {
			n++
		}
	}
	return n
}

func triageKeys(d SecurityData) []string {
	var ks []string
	for _, l := range d.Lookups {
		ks = append(ks, "lookup:"+l.Flow+":"+l.Entity)
	}
	for _, c := range d.SaveSide {
		ks = append(ks, "save-side:"+c.Flow)
	}
	for _, u := range d.BulkDeletes {
		ks = append(ks, "bulk-delete:"+u.Flow+":"+u.Entity)
	}
	return ks
}

func triageSection(d SecurityData, ann *Annotations) Section {
	var bl []Block

	bl = append(bl, Para{Text: "**Guessable lookups.** Microflows the anonymous role may call that retrieve a persistent object by equality on a value the caller types: an order by number and email, a coupon by code. Question for the reviewer: is there a limit on attempts, and does it survive a new session? A limit kept on the anonymous session starts again at zero in a new browser."})
	switch s := d.Settings; {
	case !s.Known:
		bl = append(bl, Callout{Kind: "warn", Text: "The project security settings could not be read, so the anonymous role is unknown and no lookup is listed."})
	case !s.GuestAccess:
		bl = append(bl, Para{Text: "Guest access is off: no flow is anonymous."})
	case len(d.Lookups) == 0:
		bl = append(bl, Para{Text: "No candidates: no flow the role `" + s.GuestRole + "` may call retrieves by equality on a parameter."})
	default:
		t := Table{Columns: []string{"Microflow", "Retrieves", "Compared to", "Attempt counter", "Status"}}
		for _, l := range d.Lookups {
			var keys []string
			for _, k := range l.Keys {
				desc := "`" + k.Attribute + "` = `$" + k.Param + "`"
				switch {
				case k.Sequential:
					desc += " (AutoNumber: sequential)"
				case k.Type == "Integer" || k.Type == "Long":
					desc += " (" + k.Type + ": numeric, may be sequential)"
				case k.Type != "":
					desc += " (" + k.Type + ")"
				}
				keys = append(keys, desc)
			}
			counter := "No counter found (not the same as no limit)"
			if len(l.Counters) > 0 {
				counter = "writes " + strings.Join(codeList(l.Counters), ", ") + ": does it survive a new session?"
			}
			flow := "`" + l.Flow + "`"
			if len(l.CalledFrom) > 0 {
				flow += " (from nanoflow " + strings.Join(codeList(l.CalledFrom), ", ") + ")"
			}
			st, cls := triageStatus(ann, "lookup:"+l.Flow+":"+l.Entity)
			t.Rows = append(t.Rows, []string{flow, "`" + l.Entity + "`", strings.Join(keys, "; "), counter, st})
			t.Classes = append(t.Classes, []string{"", "", "", "", cls})
		}
		bl = append(bl, t)
	}

	bl = append(bl, Para{Text: "**Rules checked on click, not on save.** Microflows a client role may call that take a non-persistent object whose members the role may write, and copy them into a persistent object. A limit enforced while choosing on the page (at most five extras) is not enforced on a changed request unless the flow repeats it. Question for the reviewer: is every rule repeated on this side? A decision reading the member is shown, not whether it is the right rule."})
	if len(d.SaveSide) == 0 {
		bl = append(bl, Para{Text: "No candidates."})
	} else {
		t := Table{Columns: []string{"Microflow", "Roles", "Takes", "Client-writable members stored", "Status"}}
		for _, c := range d.SaveSide {
			var ms []string
			for _, m := range c.Stored {
				s := "`" + m.Member + "` → `" + m.Into + "`"
				if m.Checked {
					s += " (a decision reads it)"
				} else {
					s += " (no decision reads it)"
				}
				ms = append(ms, s)
			}
			st, cls := triageStatus(ann, "save-side:"+c.Flow)
			t.Rows = append(t.Rows, []string{"`" + c.Flow + "`", strings.Join(c.Roles, ", "), "`$" + c.Param + ": " + c.Entity + "`", strings.Join(ms, "; "), st})
			t.Classes = append(t.Classes, []string{"", "", "", "", cls})
		}
		bl = append(bl, t)
	}

	bl = append(bl, Para{Text: "**Unattended deletes without a condition.** Flows run by a scheduled event or the after-startup microflow (directly or through a sub-microflow) that retrieve an entity without a constraint and delete the result. In a demo app that is a reset; in production it is data loss. Question for the reviewer: should this exist in this environment? `mxcli report configuration` lists which scheduled events each environment switches on."})
	if len(d.BulkDeletes) == 0 {
		bl = append(bl, Para{Text: "No candidates."})
	} else {
		t := Table{Columns: []string{"Deletes every", "Microflow", "Trigger", "Schedule", "Status"}}
		for _, u := range d.BulkDeletes {
			st, cls := triageStatus(ann, "bulk-delete:"+u.Flow+":"+u.Entity)
			t.Rows = append(t.Rows, []string{"`" + u.Entity + "`", "`" + u.Flow + "`", u.Trigger, u.Schedule, st})
			t.Classes = append(t.Classes, []string{"", "", "", "", cls})
		}
		bl = append(bl, t)
	}
	return Section{ID: "triage", Title: "Triage patterns",
		Intro:  "Candidates a tool can find but only a person can judge, each with a status (`open`, `accepted`, `intended`, `real`, `fixed`) under its key in `--annotations`, so a verdict stays on the next run. What the model cannot show is not decided here: a limit may sit in front of the app, a rule may be checked in a Java action.",
		Blocks: bl}
}
