// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3002 (mendixlabs/mxcli#2102): Studio Pro stores "bind one object
// of a list-rooted mapping" as ForceSingleOccurrence=true with Range All
// (ConstantRange{SingleObject:false}) and an ObjectType variable. DESCRIBE
// printed that as a bare import, and a bare import against a list-rooted
// mapping is written as a list — so drop + create from DESCRIBE's own text
// turned the variable into a list and every `$Var/Attr` became CE0117.
//
// The form now has its own range keyword, `single`, which DESCRIBE prints and
// create writes back to exactly the stored flags.
const importSingle3002 = `mdl 1;
create module Sync3002;
create non-persistent entity Sync3002.WebhookEvent (ObjectID: String(100), Event: String(100));
create message definition collection Sync3002.MD_Webhook {
  definition WebhookEventMsg for Sync3002.WebhookEvent { ObjectID, Event }
};
create import mapping Sync3002.IMM_WebhookEvent with message definition Sync3002.MD_Webhook.WebhookEventMsg {
  create Sync3002.WebhookEvent { ObjectID = ObjectID, Event = Event }
};
`

func importCallOf(t *testing.T, exec *Executor, name string) (force, rangeSingle any, varType string) {
	t.Helper()
	_, raw := mfUnitByName(t, exec, "Sync3002", name)
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	found := false
	walkStoredDocs(doc, func(d bson.D) {
		if afGet(d, "$Type") != "Microflows$ResultHandling" {
			return
		}
		imc, ok := afGet(d, "ImportMappingCall").(bson.D)
		if !ok {
			return
		}
		found = true
		force = afGet(imc, "ForceSingleOccurrence")
		if rng, ok := afGet(imc, "Range").(bson.D); ok {
			rangeSingle = afGet(rng, "SingleObject")
		}
		if vt, ok := afGet(d, "VariableType").(bson.D); ok {
			varType, _ = afGet(vt, "$Type").(string)
		}
	})
	if !found {
		t.Fatalf("%s: no import mapping call stored", name)
	}
	return force, rangeSingle, varType
}

func import3002Flow(name, rng string) string {
		return "create microflow Sync3002." + name + ` ($Json: String)
begin
  $WebhookEvent = import from mapping Sync3002.IMM_WebhookEvent($Json)` + rng + `;
  if $WebhookEvent/Event = 'created' then
    log info node 'Sync' 'created: ' + $WebhookEvent/ObjectID;
  end if;
end;
`
}

func TestImportForceSingleOccurrenceRoundTrips(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	flow := import3002Flow
	if err := afRun(t, exec, importSingle3002+flow("IVK_Single", " single")); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	force, rangeSingle, vt := importCallOf(t, exec, "IVK_Single")
	if force != true || rangeSingle != false || vt != "DataTypes$ObjectType" {
		t.Fatalf("`single` stored ForceSingleOccurrence=%v Range.SingleObject=%v VariableType=%s, "+
			"want true / false / DataTypes$ObjectType (Studio Pro's form)", force, rangeSingle, vt)
	}

	// DESCRIBE prints it, and drop + create from that text stores the same.
	desc := describeOut(t, exec, "describe microflow Sync3002.IVK_Single")
	if !strings.Contains(desc, "import from mapping Sync3002.IMM_WebhookEvent($Json) single;") {
		t.Fatalf("describe does not print `single`:\n%s", desc)
	}
	body := desc[strings.Index(desc, "create or modify microflow"):]
	body = strings.Replace(body, "create or modify microflow", "create microflow", 1)
	if err := afRun(t, exec, "mdl 1;\ndrop microflow Sync3002.IVK_Single;\n"+body); err != nil {
		t.Fatalf("drop + create from describe: %v\n%s", err, out.String())
	}
	force, rangeSingle, vt = importCallOf(t, exec, "IVK_Single")
	if force != true || rangeSingle != false || vt != "DataTypes$ObjectType" {
		t.Errorf("after drop + create: ForceSingleOccurrence=%v Range.SingleObject=%v VariableType=%s — "+
			"the rebuilt import binds a list (the reported symptom)", force, rangeSingle, vt)
	}

	// Control: `all` stays a list, and describes as `all`.
	if err := afRun(t, exec, "mdl 1;\ncreate microflow Sync3002.IVK_All ($Json: String)\nbegin\n"+
		"  $Events = import from mapping Sync3002.IMM_WebhookEvent($Json) all;\nend;\n"); err != nil {
		t.Fatalf("control: %v\n%s", err, out.String())
	}
	if force, _, vt := importCallOf(t, exec, "IVK_All"); force != false || vt != "DataTypes$ListType" {
		t.Errorf("control `all`: ForceSingleOccurrence=%v VariableType=%s, want false / ListType", force, vt)
	}
}

// The issue's "at least" half: a bare import of a list-rooted mapping, read as
// one object, is reported by check -p (CE0117 in mx check otherwise).
func TestImportListUsedAsObjectReported(t *testing.T) {
	exec, out, dir := openPedAppCopy(t)
	if err := afRun(t, exec, importSingle3002); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	const want = "binds a list"
	got := strings.Join(agreeCheck(t, exec, dir, "mdl 1;\n"+import3002Flow("IVK_Bare", "")), "\n")
	if !strings.Contains(got, want) {
		t.Errorf("bare import read as an object: check -p must report %q, got:\n%s", want, got)
	}
	for _, rng := range []string{" single", " first"} {
		if got := agreeCheck(t, exec, dir, "mdl 1;\n"+import3002Flow("IVK_Ok", rng)); len(got) != 0 {
			t.Errorf("control %q: check -p reported %v", rng, got)
		}
	}
}
