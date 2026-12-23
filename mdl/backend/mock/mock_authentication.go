// SPDX-License-Identifier: Apache-2.0

package mock

import (
	"fmt"

	"github.com/mendixlabs/mxcli/model"
)

// AuthenticationBackend — authentication documents (Mendix 11.18).
//
// The write methods default to a descriptive error rather than nil so a test
// that forgets to configure one fails on the missing stub instead of silently
// reporting a write that never happened.

func (m *MockBackend) ListAuthentications() ([]*model.Authentication, error) {
	if m.ListAuthenticationsFunc != nil {
		return m.ListAuthenticationsFunc()
	}
	return nil, nil
}

func (m *MockBackend) CreateAuthentication(a *model.Authentication) error {
	if m.CreateAuthenticationFunc != nil {
		return m.CreateAuthenticationFunc(a)
	}
	return fmt.Errorf("MockBackend.CreateAuthentication not configured")
}

func (m *MockBackend) UpdateAuthentication(a *model.Authentication) error {
	if m.UpdateAuthenticationFunc != nil {
		return m.UpdateAuthenticationFunc(a)
	}
	return fmt.Errorf("MockBackend.UpdateAuthentication not configured")
}

func (m *MockBackend) DeleteAuthentication(id string) error {
	if m.DeleteAuthenticationFunc != nil {
		return m.DeleteAuthenticationFunc(id)
	}
	return fmt.Errorf("MockBackend.DeleteAuthentication not configured")
}
