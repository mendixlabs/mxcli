// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#2789 (upstream mendixlabs/mxcli#2038): a script that adds image B
// to a collection (`create or modify image collection M.Imgs { … image B (…) }`)
// and then names it as a widget icon (`Icon: image 'M.Imgs.B'`) was refused by
// check --references: '"B" does not exist in image collection "M.Imgs"'. The
// icon pass resolved against the stored project only; the image-widget pass
// already overlaid the script's own collections (mendixlabs/mxcli#1419).

func TestIconRefSeesScriptImages_Issue2789(t *testing.T) {
	prog, errs := visitor.Build(`create or modify image collection MyModule.Images { image logo (File: 'a.png') image B (File: 'b.png') };
create image collection MyModule.Fresh { image C (File: 'c.png') };`)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	idx := testIconIndex()
	idx.addScriptImages(prog)
	for _, ref := range []string{"MyModule.Images.B", "MyModule.Images.logo", "MyModule.Fresh.C"} {
		if err := idx.check(iconRef{value: ref, kind: types.MenuIconImage, where: "linkbutton 'x'"}); err != nil {
			t.Errorf("%s, which the script creates, was refused: %v", ref, err)
		}
	}
	// CONTROL: an image neither stored nor created is still refused.
	err := idx.check(iconRef{value: "MyModule.Images.Nope", kind: types.MenuIconImage, where: "linkbutton 'x'"})
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("an image nobody created must still be refused, got %v", err)
	}
}
