// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

func TestFlowELK_AnnotationNode(t *testing.T) {
	a := &microflows.Annotation{Caption: "Explains the flow"}
	a.ID = model.ID("ann-1")
	n := buildMicroflowELKNode(a, nil, "en_US")
	if n.ID != "node-ann-1" || n.Type != "annotation" || n.Category != "annotation" {
		t.Fatalf("unexpected annotation node: %+v", n)
	}
	if n.Label != "Explains the flow" {
		t.Errorf("label = %q", n.Label)
	}
	if n.Width <= 0 || n.Height <= 0 {
		t.Errorf("size = %vx%v", n.Width, n.Height)
	}
}

func TestFlowELK_MergeNode(t *testing.T) {
	m := &microflows.ExclusiveMerge{}
	m.ID = model.ID("m-1")
	n := buildMicroflowELKNode(m, nil, "en_US")
	if n.ID != "node-m-1" || n.Type != "merge" || n.Label != "Merge" || n.Width != 24 || n.Height != 24 {
		t.Fatalf("unexpected merge node: %+v", n)
	}
}

func TestFlowELK_CaptionUsed(t *testing.T) {
	act := &microflows.ActionActivity{
		BaseActivity: microflows.BaseActivity{Caption: "XSS Sanitize Feedback"},
		Action:       &microflows.MicroflowCallAction{},
	}
	act.ID = model.ID("a-1")
	if got := buildMicroflowELKNode(act, nil, "en_US").Label; got != "XSS Sanitize Feedback" {
		t.Errorf("label = %q", got)
	}
	act.AutoGenerateCaption = true
	if got := buildMicroflowELKNode(act, nil, "en_US").Label; got != "Call Microflow" {
		t.Errorf("auto caption label = %q", got)
	}
	sp := &microflows.ExclusiveSplit{Caption: "Is valid?"}
	sp.ID = model.ID("s-1")
	if got := buildMicroflowELKNode(sp, nil, "en_US").Label; got != "Is valid?" {
		t.Errorf("split label = %q", got)
	}
}

func TestFlowELK_NodeIDsStable(t *testing.T) {
	st := &microflows.StartEvent{}
	st.ID = model.ID("abc")
	if got := buildMicroflowELKNode(st, nil, "en_US").ID; got != "node-abc" {
		t.Errorf("id = %q", got)
	}
}
