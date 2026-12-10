// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// #3000: a handler written `call M.H()` does not pass the event object, so its
// microflow takes no parameter, and mxbuild builds it clean. MDL120 reported
// "takes 0 parameters" for it, judging it as if the object were passed.
func TestEventHandlerSignature_NoEventObject_3000(t *testing.T) {
	accepted := []struct{ mf, handler string }{
		{`create microflow Ev.H () returns Boolean as $R begin return true; end;`, "on before commit call Ev.H() raise error"},
		{`create microflow Ev.H () returns Boolean as $R begin return true; end;`, "on before delete call Ev.H()"},
		{`create microflow Ev.H () begin log info node 'x' 'y'; end;`, "on after commit call Ev.H()"},
	}
	for _, c := range accepted {
		t.Run(c.handler, func(t *testing.T) {
			src := eventBase + c.mf + "\nalter entity Ev.Item add event handler " + c.handler + ";\n"
			if got := domainEventsViolations(t, src, "MDL120"); len(got) != 0 {
				t.Errorf("parameterless handler without the event object reported:\n%s", strings.Join(got, "\n"))
			}
		})
	}
	// The return-type rule still holds for a before handler that takes no object.
	t.Run("void before commit without object", func(t *testing.T) {
		src := eventBase + "create microflow Ev.H () begin log info node 'x' 'y'; end;\n" +
			"alter entity Ev.Item add event handler on before commit call Ev.H();\n"
		got := strings.Join(domainEventsViolations(t, src, "MDL120"), "\n")
		if !strings.Contains(got, "returns nothing") || strings.Contains(got, "parameters") {
			t.Errorf("want only the return-type MDL120, got:\n%s", got)
		}
	})
	// Control: passing the object to a parameterless microflow is still refused.
	t.Run("control: object passed", func(t *testing.T) {
		src := eventBase + "create microflow Ev.H () returns Boolean as $R begin return true; end;\n" +
			"alter entity Ev.Item add event handler on before commit call Ev.H($currentObject) raise error;\n"
		if got := strings.Join(domainEventsViolations(t, src, "MDL120"), "\n"); !strings.Contains(got, "takes 0 parameters") {
			t.Errorf("want takes 0 parameters, got:\n%s", got)
		}
	})
}
