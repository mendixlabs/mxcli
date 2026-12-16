// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/version"
)

// ako/mxcli#1163 (B): below Mendix 10 a page URL starts with a slash. MxBuild
// 9.24.46 reports CE0560 "The URL of the page must start with a slash." for
// `tasks` and checks `/tasks` clean; 10.x and 11.x report CE0899 for the slash.
// The writers build the 10+ form, so the lowering adds the slash below 10.
func TestLowerToProjectShape_SlashesPageURLBefore10(t *testing.T) {
	page := func(url string) []byte {
		raw, err := bson.Marshal(bson.D{
			{Key: "$ID", Value: "page"},
			{Key: "$Type", Value: "Forms$Page"},
			{Key: "Name", Value: "Task_Overview"},
			{Key: "Url", Value: url},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	urlOf := func(raw []byte) string {
		var d bson.D
		if err := bson.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		s, _ := shapeString(d, "Url")
		return s
	}
	lower := func(url string, pv version.Version) string {
		out, err := LowerToProjectShape(page(url), &pv)
		if err != nil {
			t.Fatalf("%s %q: %v", pv, url, err)
		}
		return urlOf(out)
	}

	v924 := version.Version{Major: 9, Minor: 24, Patch: 46}
	for url, want := range map[string]string{
		"tasks":      "/tasks",
		"/tasks":     "/tasks", // already slashed: unchanged
		"tasks/{Id}": "/tasks/{Id}",
		"":           "", // no URL: nothing to slash
	} {
		if got := lower(url, v924); got != want {
			t.Errorf("9.24 %q: stored %q, want %q", url, got, want)
		}
	}

	// Control: 10.x and later refuse the slash (CE0899), so the URL is kept.
	for _, pv := range []version.Version{{Major: 10, Minor: 0}, {Major: 10, Minor: 24, Patch: 24}, {Major: 11, Minor: 17}} {
		if got := lower("tasks", pv); got != "tasks" {
			t.Errorf("%s 'tasks': stored %q, want it unchanged", pv, got)
		}
	}
}
