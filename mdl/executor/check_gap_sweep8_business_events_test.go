// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 8, f189 f190: each passed check -p, and MxBuild 11.16.1
// rejected the project. Every case below, reported and control, was measured
// there, one project per case.


// b8Service declares the publishing entity B8.Pub with pubAttrs, the
// subscribing entity B8.Sub with subAttrs, and a service whose one message has
// msgAttrs and the given operations.
func b8Service(withModule bool, pubAttrs, subAttrs, msgAttrs, ops string) string {
	src := "mdl 1;\ncreate module B8;\n"
	if withModule {
		src += "create module BusinessEvents;\n"
	}
	src += "create persistent entity B8.Pub ( " + pubAttrs + " );\n" +
		"create persistent entity B8.Sub ( " + subAttrs + " );\n" +
		"create microflow B8.H ($E: B8.Sub) begin log info node 'x' 'y'; end;\n" +
		"create business event service B8.BES ( ServiceName: 'O', EventNamePrefix: '' ) { message OrderCreated (" +
		msgAttrs + ") { " + ops + " }; };\n"
	return src
}

const (
	b8Publish   = "publish (Entity: B8.Pub);"
	b8Subscribe = "subscribe (Entity: B8.Sub, Microflow: B8.H);"
	b8Both      = b8Publish + " " + b8Subscribe
)

func TestSweep8BusinessEventGaps(t *testing.T) {
	const notPresent, notDefined = "is not present on the entity", "is not defined in the Business Event"
	reported := []struct {
		name, src string
		want      []string
	}{
		{"published service without the module",
			b8Service(false, "OrderId: Long", "OrderId: Long", "OrderId: Long", b8Publish), []string{"MDL-BE05"}},
		{"message attribute the publishing entity lacks",
			b8Service(true, "OrderId: Long", "OrderId: Long", "OrderId: Long, Note: String(50)", b8Publish),
			[]string{"'Note' " + notPresent}},
		{"publishing entity attribute the message lacks",
			b8Service(true, "OrderId: Long, Extra: String(50)", "OrderId: Long", "OrderId: Long", b8Publish),
			[]string{"'Extra' " + notDefined}},
		{"names differ only in case",
			b8Service(true, "orderid: Long", "OrderId: Long", "OrderId: Long", b8Publish),
			[]string{"'OrderId' " + notPresent, "'orderid' " + notDefined}},
		{"message attribute the subscribing entity lacks",
			b8Service(true, "OrderId: Long", "OrderId: Long", "OrderId: Long, Note: String(50)", b8Subscribe),
			[]string{"'Note' " + notPresent, "B8.Sub does not declare"}},
		{"publish and subscribe, the subscribing entity lacks one",
			b8Service(true, "OrderId: Long, Note: String(50)", "OrderId: Long", "OrderId: Long, Note: String(50)", b8Both),
			[]string{"'Note' " + notPresent, "B8.Sub does not declare"}},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := wfgCheck(t, c.src)
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("check -p must report %q, reported:\n%s", w, got)
				}
			}
		})
	}
	controls := []struct{ name, src string }{
		{"matching publish", b8Service(true, "OrderId: Long, Note: String(50)", "OrderId: Long", "OrderId: Long, Note: String(50)", b8Publish)},
		{"matching subscribe", b8Service(true, "OrderId: Long", "OrderId: Long", "OrderId: Long", b8Subscribe)},
		{"matching publish and subscribe", b8Service(true, "OrderId: Long", "OrderId: Long", "OrderId: Long", b8Both)},
		// A module named BusinessEvents satisfies the module rule: measured,
		// MxBuild then reports a different, version-folder error.
		{"module named BusinessEvents", b8Service(true, "OrderId: Long", "OrderId: Long", "OrderId: Long", b8Publish)},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); strings.Contains(got, "B8.BES") {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
