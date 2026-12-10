// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSnippetWireframeEmptyRootIsArray(t *testing.T) {
	for name, widgets := range map[string][]rawWidget{"nil": nil, "empty": {}} {
		root := snippetWireframeRoot(widgets, &wireframeCounter{})
		b, err := json.Marshal(pageWireframeData{Root: root})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"root":[]`) {
			t.Errorf("%s widgets: got %s", name, b)
		}
	}
}
