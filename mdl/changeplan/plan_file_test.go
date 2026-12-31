// SPDX-License-Identifier: Apache-2.0

package changeplan

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func h(c string) string { return strings.Repeat(c, 64) }

func samplePlan() *Plan {
	return &Plan{Schema: SchemaV1, Effect: []Effect{
		{ID: "Pages$Page:Sales.Order_Overview", Before: h("a"), After: h("b")},
		{ID: "DomainModels$Entity:Sales.Order", Before: "", After: h("c")},
		{ID: "Microflows$Microflow:Sales.Old", Before: h("d"), After: ""},
	}}
}

func TestMarshalDeterministic(t *testing.T) {
	p := samplePlan()
	a, err := Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Marshal(p)
	if !bytes.Equal(a, b) {
		t.Fatal("two serializations differ")
	}
	rev := &Plan{Schema: SchemaV1, Effect: []Effect{p.Effect[2], p.Effect[1], p.Effect[0]}}
	c, _ := Marshal(rev)
	if !bytes.Equal(a, c) {
		t.Fatal("effect input order changed the bytes")
	}
	if p.Effect[0].ID != "Pages$Page:Sales.Order_Overview" {
		t.Fatal("Marshal mutated its input")
	}
}

func TestRoundTrip(t *testing.T) {
	data, err := Marshal(samplePlan())
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := Marshal(got)
	if !bytes.Equal(data, again) {
		t.Fatal("re-serialization differs")
	}
	if len(got.Effect) != 3 || got.Schema != SchemaV1 {
		t.Fatalf("got %+v", got)
	}
	if !reflect.DeepEqual(got.Effect[0].ID, "DomainModels$Entity:Sales.Order") {
		t.Fatalf("not sorted: %+v", got.Effect)
	}
}

func TestUnmarshalRefusals(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"v2", `{"schema":"mxcli.plan/2","effect":[]}`, "upgrade"},
		{"missing", `{"effect":[]}`, "no \"schema\" field"},
		{"not json", `nope`, "does not parse"},
		{"unknown field", `{"schema":"mxcli.plan/1","effect":[],"x":1}`, "does not parse"},
		{"bad hash", `{"schema":"mxcli.plan/1","effect":[{"id":"a","before":"zz","after":""}]}`, "hex"},
		{"duplicate", `{"schema":"mxcli.plan/1","effect":[{"id":"a","before":"","after":"` + h("a") + `"},{"id":"a","before":"","after":"` + h("b") + `"}]}`, "duplicate"},
		{"empty effect entry", `{"schema":"mxcli.plan/1","effect":[{"id":"a","before":"","after":""}]}`, "neither"},
	}
	for _, c := range cases {
		_, err := Unmarshal([]byte(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want containing %q", c.name, err, c.want)
		}
	}
}

func TestMarshalRefusesWrongSchema(t *testing.T) {
	if _, err := Marshal(&Plan{Schema: "mxcli.plan/2"}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := Marshal(&Plan{}); err == nil {
		t.Fatal("expected error for missing schema")
	}
}
