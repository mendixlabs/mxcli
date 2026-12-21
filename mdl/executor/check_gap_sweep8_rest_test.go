// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 8, f178 f181 f182 f183 f184: each passed check -p, and MxBuild
// 11.16.1 rejected the project (f184: exec refused it). Every case below,
// reported and control, was measured there, one project per case.

const r8Head = `mdl 1;
create module R8;
create persistent entity R8.Item ( Name: String(100) );
`

func r8Prs(params, method string) string {
	return r8Head + "create microflow R8.P (" + params + ") begin log info node 'x' 'y'; end;\n" +
		"create published rest service R8.API ( path: 'rest/r8/v1', version: '1.0.0', ServiceName: 'R8' ) { resource 'items' { " +
		method + " '' microflow R8.P; } };\n"
}

func r8Client(base, path, params string) string {
	return r8Head + "create consumed rest service R8.RC ( BaseUrl: '" + base + "' ) { operation Op ( method: get, path: '" + path +
		"', " + params + " timeout: 30, response: none ) };\n"
}

func r8Shutdown(sig, body string) string {
	return r8Head + "create microflow R8.SD " + sig + " begin " + body + " end;\nalter settings runtime ( BeforeShutdownMicroflow: 'R8.SD' );\n"
}

const r8Resp = "$httpResponse: System.HttpResponse"

func TestSweep8RestGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"GET with an entity body", r8Prs(r8Resp+", $Item: R8.Item", "get"), "CE0351"},
		{"GET with a file document body", r8Prs(r8Resp+", $F: System.FileDocument", "get"), "CE0351"},
		{"GET with a list body", r8Prs(r8Resp+", $L: List of R8.Item", "get"), "CE0351"},
		{"HEAD with an entity body", r8Prs(r8Resp+", $Item: R8.Item", "head"), "CE0351"},
		{"POST entity body, no import mapping", r8Prs(r8Resp+", $Item: R8.Item", "post"), "CE6541"},
		{"PUT entity body, no import mapping", r8Prs(r8Resp+", $Item: R8.Item", "put"), "CE6541"},
		{"DELETE entity body, no import mapping", r8Prs(r8Resp+", $Item: R8.Item", "delete"), "CE6541"},
		{"path parameter undeclared", r8Client("https://example.com", "/items/{id}", ""), "CE7056"},
		{"path parameter declared as query", r8Client("https://example.com", "/items/{id}", "Query: ($id: String),"), "CE7056"},
		{"base URL without scheme", r8Client("example.com", "/items", ""), "CE7247"},
		{"base URL ftp", r8Client("ftp://example.com", "/items", ""), "CE7247"},
		{"before shutdown with a parameter", r8Shutdown("($T: String)", "log info node 'x' 'y';"), "CE0143"},
		{"before shutdown returning Boolean", r8Shutdown("() returns Boolean as $R", "return true;"), "CE0144"},
		{"invalid JSON sample", r8Head + `create json structure R8.J sample '{"id": 1, "name": }';` + "\n", "MDL-JSON04"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %s, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"GET with a query parameter", r8Prs(r8Resp+", $Q: String", "get")},
		{"POST with a file document body", r8Prs(r8Resp+", $F: System.FileDocument", "post")},
		{"path parameter declared", r8Client("https://example.com", "/items/{id}", "Parameters: ($id: String),")},
		{"base URL http", r8Client("http://example.com", "/items", "")},
		{"base URL HTTPS uppercase", r8Client("HTTPS://example.com", "/items", "")},
		{"before shutdown, no parameters, returns nothing", r8Shutdown("()", "log info node 'x' 'y';")},
		{"valid JSON sample", r8Head + `create json structure R8.J sample '{"id": 1, "name": "x"}';` + "\n"},
	}
	for _, c := range controls {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
