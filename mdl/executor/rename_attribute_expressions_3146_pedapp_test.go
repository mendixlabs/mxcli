// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3146 (mendixlabs/mxcli#2181): `alter entity … rename attribute`
// rewrote XPath and every fully-qualified reference, but left the attribute's
// uses in flow expressions (`if $Note/Sticky`, `return $Note/Sticky`) and the
// message definition's OriginalName — CE0117 and CE6524 at build, after a check
// that passed. An expression names the attribute as the last step of a member
// path, so a step is rewritten only where the path provably reaches the
// renamed entity: a typed variable, a loop iterator, `$currentObject` in a
// list operation over a typed list, a hop through an association or an entity
// named in the path, a specialization. The same name on another entity, a
// string literal and an unresolvable root are left as they are.
const rename3146 = `mdl 1;
create module R3146;
create persistent entity R3146.Note (Title: String(200), Sticky: Boolean default false);
create persistent entity R3146.SpecialNote extends R3146.Note (Extra: String(20));
create persistent entity R3146.Tag (Label: String(100), Sticky: Boolean default false);
create association R3146.Tag_Note from R3146.Tag to R3146.Note type Reference;
create microflow R3146.DS_Notes ($Note: R3146.Note, $Tag: R3146.Tag, $Special: R3146.SpecialNote) returns Boolean as $R
begin
  retrieve $Notes from R3146.Note where [Sticky = true()];
  $Big = filter $Notes where $currentObject/Sticky;
  declare $Literal String = 'Sticky';
  declare $Any Boolean = $Tag/Sticky;
  loop $N in $Notes begin
    if $N/Sticky then
      set $Any = true;
    end if;
  end loop;
  if $Tag/R3146.Tag_Note/Sticky or $Special/Sticky then
    return true;
  end if;
  return $Note/Sticky and $Any;
end;
create message definition collection R3146.MD_Note
{
  definition NoteMessage for R3146.Note as 'Notes' { Title, Sticky }
};
`

func TestRenameAttributeRewritesFlowExpressions_3146(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := afRun(t, exec, rename3146); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := afRun(t, exec, "alter entity R3146.Note rename attribute Sticky to Pinned;"); err != nil {
		t.Fatalf("rename: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "were not rewritten") || !strings.Contains(out.String(), "expression(s)") {
		t.Errorf("the rename does not report the expressions it rewrote:\n%s", out.String())
	}

	flow := describeOut(t, exec, "describe microflow R3146.DS_Notes")
	for _, want := range []string{
		"$currentObject/Pinned",                 // list operation over a typed list
		"if $N/Pinned then",                     // loop iterator
		"$Tag/R3146.Tag_Note/R3146.Note/Pinned", // association hop
		"$Special/Pinned",                       // specialization
		"return $Note/Pinned and $Any",          // parameter
		"declare $Literal String = 'Sticky'",    // string literal untouched
		"declare $Any Boolean = $Tag/Sticky",    // another entity's own Sticky
	} {
		if !strings.Contains(flow, want) {
			t.Errorf("want %q in:\n%s", want, flow)
		}
	}
	if strings.Contains(flow, "@caption") {
		t.Errorf("a caption derived from its expression did not follow it:\n%s", flow)
	}

	// CE6524: the message member's OriginalName follows the attribute; its
	// exposed name, the message's own field, stays.
	units, err := exec.newExecContext(context.Background()).Backend.ListRawUnitsByType("MessageDefinitions$MessageDefinitionCollection")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range units {
		var doc bson.D
		if bson.Unmarshal(u.Contents, &doc) != nil {
			continue
		}
		walkBSONDocs(doc, func(d bson.D) {
			m := map[string]any{}
			for _, e := range d {
				m[e.Key] = e.Value
			}
			if m["Attribute"] == "R3146.Note.Pinned" {
				found = true
				if m["OriginalName"] != "Pinned" || m["ExposedName"] != "Sticky" {
					t.Errorf("message member: OriginalName %v, ExposedName %v; want Pinned, Sticky", m["OriginalName"], m["ExposedName"])
				}
			}
		})
	}
	if !found {
		t.Error("no message member exposes R3146.Note.Pinned")
	}
}

func walkBSONDocs(d bson.D, fn func(bson.D)) {
	fn(d)
	for _, e := range d {
		switch v := e.Value.(type) {
		case bson.D:
			walkBSONDocs(v, fn)
		case bson.A:
			for _, el := range v {
				if c, ok := el.(bson.D); ok {
					walkBSONDocs(c, fn)
				}
			}
		}
	}
}
