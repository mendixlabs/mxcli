// SPDX-License-Identifier: Apache-2.0

//go:build integration

package roundtrip

// knownFailures is the allowlist of documents in testdata/pedapp that break a
// round-trip law today. It may only SHRINK.
//
// The test fails in both directions:
//   - a document that breaks a law it is not listed for is a regression;
//   - a document that no longer breaks a law it IS listed for must have that
//     law struck from its entry, and the entry deleted when none is left. A fix
//     that lands without shrinking this list fails the build, so whichever of a
//     fix and this harness merges second has to update it.
//
// Keys are the describe target: "<describe keyword> <qualified name>". Every
// entry names the issue that tracks it. Documents missing from this list
// round-trip today (enumerations, constants, JSON structures, mappings, image
// collections) or are refused as a whole with nothing written (layouts in a
// marketplace module, see refusals).
//
// The initial list was measured on 2026-09-26: 42 of 223 documents keep both
// laws. #704 and #705 were being fixed in parallel; their entries are here
// so that whoever merges second strikes them. #721 L2 (client-action settings)
// struck the two password pages. #721 L4 (a pluggable widget rebuilt from its
// template instead of kept as stored) struck six pages and a snippet whose data
// grids, images and language selector were its only loss.
var knownFailures = map[string]knownFailure{
	// Plain `create` where `create or modify` is needed (#705 item 5).

	// #721 G: describe output that does not parse — struck for every building
	// block by ako/mxcli#2579, which made describe print a create statement.

	// Authorable since ako/mxcli#2579; the residue is widget round-trip gaps
	// pages share, measured when building blocks and page templates became
	// creatable.
	"building block Atlas_Web_Content.PageheaderImage_WithBack":     {laws: []law{lawGetPut}, issue: "#2579", why: "a link button stored with AriaRole Link is rewritten as Button: describe does not print the role (ako/mxcli#2579 measurement)"},
	"building block Atlas_Web_Content.PageheaderImage_WithControls": {laws: []law{lawGetPut}, issue: "#2579", why: "a link button stored with AriaRole Link is rewritten as Button: describe does not print the role (ako/mxcli#2579 measurement)"},
	"building block Atlas_Web_Content.Pageheader_WithBack":          {laws: []law{lawGetPut}, issue: "#2579", why: "a link button stored with AriaRole Link is rewritten as Button: describe does not print the role (ako/mxcli#2579 measurement)"},
	"building block Atlas_Web_Content.Pageheader_WithControls":      {laws: []law{lawGetPut}, issue: "#2579", why: "a link button stored with AriaRole Link is rewritten as Button: describe does not print the role (ako/mxcli#2579 measurement)"},
	"page template Atlas_Web_Content.Grid":                          {laws: []law{lawGetPut, lawPutGet}, issue: "#2579", why: "a button whose create-object or call-nanoflow action names nothing is described without the action and rebuilt as no action (ako/mxcli#2579 measurement)"},
	"page template Atlas_Web_Content.Grid_Card":                     {laws: []law{lawGetPut, lawPutGet}, issue: "#2579", why: "a button whose create-object or call-nanoflow action names nothing is described without the action and rebuilt as no action (ako/mxcli#2579 measurement)"},
	"page template Atlas_Web_Content.Login":                         {laws: []law{lawGetPut, lawPutGet}, issue: "#2579", why: "a button whose create-object or call-nanoflow action names nothing is described without the action and rebuilt as no action (ako/mxcli#2579 measurement)"},
	"page template Atlas_Web_Content.Dashboard_Page_Settings":       {laws: []law{lawExec}, issue: "#2579", why: "a data view listens to listView3, which the template no longer holds; exec refuses the dangling selection rather than write it"},

	// #721 E: menus — struck by ako/mxcli#980 (the menu item writer's missing
	// AlternativeText and Items).

	// Pages: #705 item 1 plus #721 C.
}
