package plan

import (
	"strings"
	"testing"
)

// TestPlanSecurity covers grants and revokes of entities, pages and
// microflows. Two grants compose; a grant and a revoke of one role conflict;
// a grant applied before the document is rewritten as a whole is an ORDER finding.
func TestPlanSecurity(t *testing.T) {
	const (
		pageGrantR1  = `grant view on page M.P to M.R1;`
		pageGrantR2  = `grant view on page M.P to M.R2;`
		pageRevokeR1 = `revoke view on page M.P from M.R1;`
		pageRevokeR2 = `revoke view on page M.P from M.R2;`
		pageGrantR12 = `grant view on page M.P to M.R1, M.R2;`
		pageGrantQ   = `grant view on page M.Q to M.R1;`
		pageModify   = `create or modify page M.P (Title: 'T', Layout: Atlas_Core.Atlas_Default) { };`
		pageDrop     = `drop page M.P;`
		mfGrantR1    = `grant execute on microflow M.F to M.R1;`
		mfRevokeR1   = `revoke execute on microflow M.F from M.R1;`
		mfRevokeR2   = `revoke execute on microflow M.F from M.R2;`
		mfDrop       = `drop microflow M.F;`
		entGrantR1   = `grant create, read * on entity M.A to M.R1;`
		entGrantR1b  = `grant delete on entity M.A to M.R1;`
		entGrantR2   = `grant read * on entity M.A to M.R2;`
		entRevokeR1  = `revoke all on entity M.A from M.R1;`
		entGrantB    = `grant read * on entity M.B to M.R1;`
		entCreateA   = `create persistent entity M.A ("X": String(10));`
		entCreateB   = `create persistent entity M.B ("X": String(10));`
		entDropA     = `drop entity M.A;`
	)
	runPlanCases(t, []planCase{
		// pages
		{"page access: different roles", []string{pageGrantR1, pageGrantR2}, nil, ""},
		{"page access: the same grant twice", []string{pageGrantR1, pageGrantR1}, nil, ""},
		{"page access: grant then revoke of one role", []string{pageGrantR1, pageRevokeR1}, []string{"CONFLICT"}, "grants and the other revokes"},
		{"page access: revoke then grant of one role", []string{pageRevokeR1, pageGrantR1}, []string{"CONFLICT"}, "grants and the other revokes"},
		{"page access: grant then revoke of different roles", []string{pageGrantR1, pageRevokeR2}, nil, ""},
		{"page access: a grant of two roles against a revoke of one", []string{pageGrantR12, pageRevokeR2}, []string{"CONFLICT"}, "grants and the other revokes"},
		{"page access: two revokes of one role", []string{pageRevokeR1, pageRevokeR1}, nil, ""},
		{"page access: grants of different pages", []string{pageGrantR1, pageGrantQ}, nil, ""},
		{"page access: grant before the page is rewritten", []string{pageGrantR1, pageModify}, []string{"ORDER"}, "apply it after"},
		{"page access: grant after the page is rewritten", []string{pageModify, pageGrantR1}, nil, ""},
		{"page access: grant before the page is dropped", []string{pageGrantR1, pageDrop}, nil, ""},
		// microflows
		{"microflow access: revoke of different roles", []string{mfRevokeR1, mfRevokeR2}, nil, ""},
		{"microflow access: revoke then grant of one role", []string{mfRevokeR1, mfGrantR1}, []string{"CONFLICT"}, "grants and the other revokes"},
		{"microflow access: grant before the microflow is dropped", []string{mfGrantR1, mfDrop}, nil, ""},
		// entities: the unit is the domain model of the module, the element is the entity
		{"entity access: different roles on one entity", []string{entGrantR1, entGrantR2}, nil, ""},
		{"entity access: different rights, same role", []string{entGrantR1, entGrantR1b}, nil, ""},
		{"entity access: grant then revoke all of one role", []string{entGrantR1, entRevokeR1}, []string{"CONFLICT"}, "grants and the other revokes"},
		{"entity access: grants on different entities", []string{entGrantR1, entGrantB}, nil, ""},
		{"entity access: grant before the entity is created", []string{entGrantR1, entCreateA}, []string{"CONFLICT", "ORDER"}, "apply it after"},
		{"entity access: grant after the entity is created", []string{entCreateA, entGrantR1}, []string{"DEPENDS"}, "needs M.A created by s1"},
		{"entity access: grant on an entity, the other creates another in the same module", []string{entGrantR1, entCreateB}, []string{"ORDER"}, "apply it after"},
		{"entity access: grant before the entity is dropped", []string{entGrantR1, entDropA}, nil, ""},
	})

	t.Run("a grant touch names the access element and the sorted roles", func(t *testing.T) {
		_, res := run(t, `grant view on page M.P to M.R2, M.R1;`)
		if len(res.Touches) != 1 {
			t.Fatalf("touches = %v, want 1", res.Touches)
		}
		g := res.Touches[0]
		if g.Op != "grant" || g.Unit != "page:M.P" || g.Elem != "access:M.P" || strings.Join(g.Props, ",") != "m.r1,m.r2" {
			t.Fatalf("touch = %+v, want grant on page:M.P with roles m.r1,m.r2", g)
		}
	})
	t.Run("an entity grant lands on the domain model of its module", func(t *testing.T) {
		_, res := run(t, entGrantR1)
		if len(res.Touches) != 1 || res.Touches[0].Unit != "domainmodel:M" {
			t.Fatalf("touches = %+v, want one on domainmodel:M", res.Touches)
		}
	})
}

// TestPlanDomainModel covers associations and renames inside one domain model.
// Entities and associations are elements of one document: two scripts conflict
// only when they name the same element.
func TestPlanDomainModel(t *testing.T) {
	const (
		entA       = `create persistent entity M.A ("X": String(10));`
		entB       = `create persistent entity M.B ("X": String(10));`
		assocAB    = `create association M.A_B from M.A to M.B;`
		assocAB2   = `create association M.A_B from M.A to M.B type ReferenceSet;`
		assocAC    = `create association M.A_C from M.A to M.C;`
		assocModAB = `create or modify association M.A_B from M.A to M.B;`
		dropAssoc  = `drop association M.A_B;`
		renAssoc   = `rename association M.A_B to A_B_New;`
		renAssoc2  = `rename association M.A_B to A_B_Other;`
		renEntity  = `rename entity M.A to Z;`
		renEntityB = `rename entity M.B to Y;`
		renEntDry  = `rename entity M.A to Z dry run;`
		useAssoc   = `create persistent entity M.U ("N": String(10));` + "\n" + `create association M.U_B from M.U to M.B;`
		sameName   = `create persistent entity M.A_B ("X": String(10));`
	)
	runPlanCases(t, []planCase{
		{"associations: different names", []string{assocAB, assocAC}, nil, ""},
		{"associations: the same association twice", []string{assocAB, assocAB2}, []string{"CONFLICT"}, "both create the same element"},
		{"associations: create and drop", []string{assocAB, dropAssoc}, []string{"CONFLICT"}, "same element"},
		{"associations: drop and create", []string{dropAssoc, assocAB}, []string{"CONFLICT"}, "same element"},
		{"associations: create or modify is read as a plain create", []string{assocAB, assocModAB}, []string{"CONFLICT"}, "both create the same element"},
		// SUSPECT, current behaviour: only entities count as "created" in the name-based
		// check, so an association is a use of its own name, and an entity of that name
		// in a later script reads as the document it was waiting for.
		{"an association and an entity of one name: the association is read as a use", []string{assocAB, sameName}, []string{"CONFLICT"}, "applied AFTER"},
		{"an entity and the association that uses it", []string{entA, assocAB}, []string{"DEPENDS"}, "needs M.A created by s1"},
		{"associations: rename and drop of one association", []string{renAssoc, dropAssoc}, []string{"CONFLICT"}, "same element"},
		{"associations: two renames of one association", []string{renAssoc, renAssoc2}, []string{"CONFLICT"}, "same element"},
		{"associations: rename of different elements", []string{renAssoc, renEntity}, nil, ""},
		{"entities: rename of different entities", []string{renEntity, renEntityB}, nil, ""},
		{"entities: rename and create of the same entity", []string{renEntity, entA}, []string{"CONFLICT", "CONFLICT", "CONFLICT"}, "same element"},
		// SUSPECT, current behaviour: a dry run has no touches, but its statement still counts
		// as a use of M.A in the name-based check, so it is a wrong-order CONFLICT.
		{"a rename dry run before the create of the entity is read as a use", []string{renEntDry, entA}, []string{"CONFLICT"}, "applied AFTER"},
		// name-based: an association mentions its end entities
		{"entity created, then an association that ends on it", []string{entB, useAssoc}, []string{"DEPENDS"}, "needs M.B created by s1"},
		{"association that ends on an entity created later", []string{useAssoc, entB}, []string{"CONFLICT"}, "applied AFTER"},
		{"entity renamed away, then an association that ends on it", []string{renEntityB, useAssoc}, []string{"CONFLICT"}, "drops or renames before it runs"},
		{"association that ends on an entity renamed later", []string{useAssoc, renEntityB}, nil, ""},
		{"entity dropped, then an association that ends on it", []string{`drop entity M.B;`, useAssoc}, []string{"CONFLICT"}, "drops or renames before it runs"},
	})

	t.Run("a rename of an association is an element-level touch of the domain model", func(t *testing.T) {
		_, res := run(t, renAssoc)
		if len(res.Touches) != 1 {
			t.Fatalf("touches = %v, want 1", res.Touches)
		}
		x := res.Touches[0]
		if x.Op != "rename" || x.Unit != "domainmodel:M" || x.Elem != "assoc:A_B" || strings.Join(x.Props, ",") != "A_B_New" {
			t.Fatalf("touch = %+v, want rename of assoc:A_B to A_B_New in domainmodel:M", x)
		}
	})
}

func TestPlanRenameDryRunHasNoTouches(t *testing.T) {
	_, res := run(t, `rename entity M.A to Z dry run;`)
	if len(res.Touches) != 0 {
		t.Fatalf("touches = %v, want none for a dry run", res.Touches)
	}
}
