// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/modelsdk/element"
	genMf "github.com/mendixlabs/mxcli/modelsdk/gen/microflows"
	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// The testflow defaults Studio Pro 11.18.0 writes on a new testflow, measured
// on both ako/TestApp testflows. ReturnVariableName "WorksAsExpected" is
// testflow-specific: a regular microflow stores "".
const (
	testflowDefaultExportLevel        = "API"
	testflowDefaultReturnVariableName = "WorksAsExpected"
)

func init() {
	// Studio Pro writes Flows on every testflow; as on a rule, a body with no
	// sequence flows must still store the bare typed-array marker.
	codec.RegisterTypeDefaults("Microflows$Testflow", codec.TypeDefaults{
		MandatoryLists: []string{"Flows"},
	})
}

// ListTestflows returns every Microflows$Testflow document. A testflow is its
// own doctype, so it is deliberately absent from ListMicroflows.
func (b *Backend) ListTestflows() ([]*microflows.Testflow, error) {
	units, err := listUnits[*genMf.Testflow](b)
	if err != nil {
		return nil, err
	}
	out := make([]*microflows.Testflow, 0, len(units))
	for _, u := range units {
		out = append(out, testflowFromGen(u.Element, u.ContainerID))
	}
	return out, nil
}

// GetTestflow returns the testflow with the given ID, or nil.
func (b *Backend) GetTestflow(id model.ID) (*microflows.Testflow, error) {
	units, err := listUnits[*genMf.Testflow](b)
	if err != nil {
		return nil, err
	}
	for _, u := range units {
		if model.ID(u.Element.ID()) == id {
			return testflowFromGen(u.Element, u.ContainerID), nil
		}
	}
	return nil, nil
}

// testflowFromGen mirrors ruleFromGen. A testflow has no parameters (the body
// holds none), and its return type is always void, so neither is read.
func testflowFromGen(t *genMf.Testflow, containerID model.ID) *microflows.Testflow {
	out := &microflows.Testflow{
		ContainerID:        containerID,
		Name:               t.Name(),
		Documentation:      t.Documentation(),
		Excluded:           t.Excluded(),
		MarkAsUsed:         t.MarkAsUsed(),
		ApplyEntityAccess:  t.ApplyEntityAccess(),
		ExportLevel:        t.ExportLevel(),
		ReturnVariableName: t.ReturnVariableName(),
	}
	out.ID = model.ID(t.ID())
	_, objs := splitFlowObjects(t.ObjectCollection())
	flows := flowsFromGen(t.FlowsItems())
	annotFlows := annotationFlowsFromGen(t.FlowsItems())
	if objs != nil || flows != nil || annotFlows != nil {
		out.ObjectCollection = &microflows.MicroflowObjectCollection{Objects: objs, Flows: flows, AnnotationFlows: annotFlows}
	}
	return out
}

// CreateTestflow inserts a new Microflows$Testflow document unit.
func (b *Backend) CreateTestflow(tf *microflows.Testflow) error {
	if tf == nil {
		return fmt.Errorf("CreateTestflow: nil testflow")
	}
	if b.writer == nil {
		return fmt.Errorf("CreateTestflow: not connected for writing")
	}
	if tf.ID == "" {
		tf.ID = model.ID(mmpr.GenerateID())
	}
	contents, err := encodeTestflow(tf, b.flowVersion())
	if err != nil {
		return fmt.Errorf("CreateTestflow: %w", err)
	}
	if err := b.writer.InsertUnit(string(tf.ID), string(tf.ContainerID), "Documents", "Microflows$Testflow", contents); err != nil {
		return fmt.Errorf("CreateTestflow: insert: %w", err)
	}
	return nil
}

// UpdateTestflow rebuilds a testflow document (the CREATE OR MODIFY path).
func (b *Backend) UpdateTestflow(tf *microflows.Testflow) error {
	if tf == nil {
		return fmt.Errorf("UpdateTestflow: nil testflow")
	}
	if b.writer == nil {
		return fmt.Errorf("UpdateTestflow: not connected for writing")
	}
	contents, err := encodeTestflow(tf, b.flowVersion())
	if err != nil {
		return fmt.Errorf("UpdateTestflow: %w", err)
	}
	if err := b.writer.UpdateRawUnit(string(tf.ID), contents); err != nil {
		return fmt.Errorf("UpdateTestflow: update: %w", err)
	}
	return nil
}

// DeleteTestflow removes the testflow unit.
func (b *Backend) DeleteTestflow(id model.ID) error {
	if b.writer == nil {
		return fmt.Errorf("DeleteTestflow: not connected for writing")
	}
	return b.writer.DeleteUnit(string(id))
}

func encodeTestflow(tf *microflows.Testflow, v flowVersion) ([]byte, error) {
	g := testflowToGen(tf, v)
	g.SetID(element.ID(tf.ID))
	assignTestflowIDs(g)
	contents, err := (&codec.Encoder{}).Encode(g)
	if err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}
	return contents, nil
}

// testflowToGen builds a gen Testflow: exactly the ten properties a Studio
// Pro-authored testflow stores. The return type is always a VoidType — the
// dialog offers "Nothing" only — and there are no parameters.
func testflowToGen(tf *microflows.Testflow, v flowVersion) *genMf.Testflow {
	out := genMf.NewTestflow()
	out.SetName(tf.Name)
	out.SetDocumentation(tf.Documentation)
	out.SetExportLevel(orDefault(tf.ExportLevel, testflowDefaultExportLevel))
	out.SetExcluded(tf.Excluded)
	out.SetMarkAsUsed(tf.MarkAsUsed)
	out.SetApplyEntityAccess(tf.ApplyEntityAccess)
	out.SetReturnVariableName(orDefault(tf.ReturnVariableName, testflowDefaultReturnVariableName))
	out.SetMicroflowReturnType(microflowDataTypeToGen(&microflows.VoidType{}))

	oc := genMf.NewMicroflowObjectCollection()
	if tf.ObjectCollection != nil {
		for _, obj := range tf.ObjectCollection.Objects {
			if g := microflowObjectToGen(obj); g != nil {
				oc.AddObjects(g)
			}
		}
	}
	out.SetObjectCollection(oc)

	if tf.ObjectCollection != nil {
		for _, f := range tf.ObjectCollection.Flows {
			out.AddFlows(sequenceFlowToGen(f, v))
		}
		for _, af := range tf.ObjectCollection.AnnotationFlows {
			out.AddFlows(annotationFlowToGen(af, v))
		}
	}
	return out
}

// assignTestflowIDs is assignRuleIDs for a testflow.
func assignTestflowIDs(t *genMf.Testflow) {
	if rt := t.MicroflowReturnType(); rt != nil {
		assignID(rt)
	}
	if oc, ok := t.ObjectCollection().(*genMf.MicroflowObjectCollection); ok {
		assignObjectCollectionIDs(oc)
	}
	for _, el := range t.FlowsItems() {
		assignID(el)
		if sf, ok := el.(*genMf.SequenceFlow); ok {
			assignSequenceFlowIDs(sf)
		}
	}
}
