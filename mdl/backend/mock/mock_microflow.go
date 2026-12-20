// SPDX-License-Identifier: Apache-2.0

package mock

import (
	"fmt"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

func (m *MockBackend) ListMicroflows() ([]*microflows.Microflow, error) {
	if m.ListMicroflowsFunc != nil {
		return m.ListMicroflowsFunc()
	}
	return nil, nil
}

func (m *MockBackend) GetMicroflow(id model.ID) (*microflows.Microflow, error) {
	if m.GetMicroflowFunc != nil {
		return m.GetMicroflowFunc(id)
	}
	return nil, nil
}

func (m *MockBackend) CreateMicroflow(mf *microflows.Microflow) error {
	if m.CreateMicroflowFunc != nil {
		return m.CreateMicroflowFunc(mf)
	}
	return nil
}

func (m *MockBackend) UpdateMicroflow(mf *microflows.Microflow) error {
	if m.UpdateMicroflowFunc != nil {
		return m.UpdateMicroflowFunc(mf)
	}
	return nil
}

func (m *MockBackend) DeleteMicroflow(id model.ID) error {
	if m.DeleteMicroflowFunc != nil {
		return m.DeleteMicroflowFunc(id)
	}
	return nil
}

func (m *MockBackend) MoveMicroflow(mf *microflows.Microflow) error {
	if m.MoveMicroflowFunc != nil {
		return m.MoveMicroflowFunc(mf)
	}
	return nil
}

func (m *MockBackend) ParseMicroflowFromRaw(raw map[string]any, unitID, containerID model.ID) *microflows.Microflow {
	if m.ParseMicroflowFromRawFunc != nil {
		return m.ParseMicroflowFromRawFunc(raw, unitID, containerID)
	}
	panic("mock ParseMicroflowFromRaw called but ParseMicroflowFromRawFunc is not set")
}

func (m *MockBackend) ParseNanoflowFromRaw(raw map[string]any, unitID, containerID model.ID) *microflows.Nanoflow {
	if m.ParseNanoflowFromRawFunc != nil {
		return m.ParseNanoflowFromRawFunc(raw, unitID, containerID)
	}
	panic("mock ParseNanoflowFromRaw called but ParseNanoflowFromRawFunc is not set")
}

func (m *MockBackend) ParseMicroflowBSON(contents []byte, unitID, containerID model.ID) (*microflows.Microflow, error) {
	if m.ParseMicroflowBSONFunc != nil {
		return m.ParseMicroflowBSONFunc(contents, unitID, containerID)
	}
	return nil, fmt.Errorf("MockBackend.ParseMicroflowBSON not configured")
}

func (m *MockBackend) ListRules() ([]*microflows.Rule, error) {
	if m.ListRulesFunc != nil {
		return m.ListRulesFunc()
	}
	return nil, fmt.Errorf("MockBackend.ListRules not configured")
}

func (m *MockBackend) GetRule(id model.ID) (*microflows.Rule, error) {
	if m.GetRuleFunc != nil {
		return m.GetRuleFunc(id)
	}
	return nil, fmt.Errorf("MockBackend.GetRule not configured")
}

func (m *MockBackend) CreateRule(rule *microflows.Rule) error {
	if m.CreateRuleFunc != nil {
		return m.CreateRuleFunc(rule)
	}
	return fmt.Errorf("MockBackend.CreateRule not configured")
}

func (m *MockBackend) UpdateRule(rule *microflows.Rule) error {
	if m.UpdateRuleFunc != nil {
		return m.UpdateRuleFunc(rule)
	}
	return fmt.Errorf("MockBackend.UpdateRule not configured")
}

func (m *MockBackend) DeleteRule(id model.ID) error {
	if m.DeleteRuleFunc != nil {
		return m.DeleteRuleFunc(id)
	}
	return fmt.Errorf("MockBackend.DeleteRule not configured")
}

func (m *MockBackend) MoveRule(rule *microflows.Rule) error {
	if m.MoveRuleFunc != nil {
		return m.MoveRuleFunc(rule)
	}
	return fmt.Errorf("MockBackend.MoveRule not configured")
}

func (m *MockBackend) ListNanoflows() ([]*microflows.Nanoflow, error) {
	if m.ListNanoflowsFunc != nil {
		return m.ListNanoflowsFunc()
	}
	return nil, fmt.Errorf("MockBackend.ListNanoflows not configured")
}

func (m *MockBackend) GetNanoflow(id model.ID) (*microflows.Nanoflow, error) {
	if m.GetNanoflowFunc != nil {
		return m.GetNanoflowFunc(id)
	}
	return nil, fmt.Errorf("MockBackend.GetNanoflow not configured")
}

func (m *MockBackend) CreateNanoflow(nf *microflows.Nanoflow) error {
	if m.CreateNanoflowFunc != nil {
		return m.CreateNanoflowFunc(nf)
	}
	return fmt.Errorf("MockBackend.CreateNanoflow not configured")
}

func (m *MockBackend) UpdateNanoflow(nf *microflows.Nanoflow) error {
	if m.UpdateNanoflowFunc != nil {
		return m.UpdateNanoflowFunc(nf)
	}
	return fmt.Errorf("MockBackend.UpdateNanoflow not configured")
}

func (m *MockBackend) DeleteNanoflow(id model.ID) error {
	if m.DeleteNanoflowFunc != nil {
		return m.DeleteNanoflowFunc(id)
	}
	return fmt.Errorf("MockBackend.DeleteNanoflow not configured")
}

func (m *MockBackend) MoveNanoflow(nf *microflows.Nanoflow) error {
	if m.MoveNanoflowFunc != nil {
		return m.MoveNanoflowFunc(nf)
	}
	return fmt.Errorf("MockBackend.MoveNanoflow not configured")
}

func (m *MockBackend) IsRule(qualifiedName string) (bool, error) {
	if m.IsRuleFunc != nil {
		return m.IsRuleFunc(qualifiedName)
	}
	return false, nil
}

// ReadBackMicroflow errors unless stubbed: without a codec the mock cannot say
// how a microflow reads back, and the caller then compares statements.
func (m *MockBackend) ReadBackMicroflow(mf *microflows.Microflow) (*microflows.Microflow, error) {
	if m.ReadBackMicroflowFunc != nil {
		return m.ReadBackMicroflowFunc(mf)
	}
	return nil, fmt.Errorf("MockBackend.ReadBackMicroflow not configured")
}

// ReadBackNanoflow errors unless stubbed, like ReadBackMicroflow.
func (m *MockBackend) ReadBackNanoflow(nf *microflows.Nanoflow) (*microflows.Nanoflow, error) {
	if m.ReadBackNanoflowFunc != nil {
		return m.ReadBackNanoflowFunc(nf)
	}
	return nil, fmt.Errorf("MockBackend.ReadBackNanoflow not configured")
}

func (m *MockBackend) ListTestflows() ([]*microflows.Testflow, error) {
	if m.ListTestflowsFunc != nil {
		return m.ListTestflowsFunc()
	}
	return nil, fmt.Errorf("MockBackend.ListTestflows not configured")
}

func (m *MockBackend) GetTestflow(id model.ID) (*microflows.Testflow, error) {
	if m.GetTestflowFunc != nil {
		return m.GetTestflowFunc(id)
	}
	return nil, fmt.Errorf("MockBackend.GetTestflow not configured")
}

func (m *MockBackend) CreateTestflow(tf *microflows.Testflow) error {
	if m.CreateTestflowFunc != nil {
		return m.CreateTestflowFunc(tf)
	}
	return fmt.Errorf("MockBackend.CreateTestflow not configured")
}

func (m *MockBackend) UpdateTestflow(tf *microflows.Testflow) error {
	if m.UpdateTestflowFunc != nil {
		return m.UpdateTestflowFunc(tf)
	}
	return fmt.Errorf("MockBackend.UpdateTestflow not configured")
}

func (m *MockBackend) DeleteTestflow(id model.ID) error {
	if m.DeleteTestflowFunc != nil {
		return m.DeleteTestflowFunc(id)
	}
	return fmt.Errorf("MockBackend.DeleteTestflow not configured")
}
