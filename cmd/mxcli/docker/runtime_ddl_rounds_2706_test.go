// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"strings"
	"testing"
)

// ako/mxcli#2706 (mendixlabs/mxcli#1992): a database last opened by an older
// Mendix version needs two schema-update rounds — the platform's own migration,
// then the model's. Start ran one, and when the next start still answered
// "The database has to be updated", it gave up and shut the runtime down;
// running again came up, because the second round ran then.

func TestStart_RepeatsSchemaUpdatesUntilTheDatabaseIsCurrent(t *testing.T) {
	m, opts := newMockAdmin(t, map[string]func(int) M2EEResponse{
		"start": func(call int) M2EEResponse {
			if call < 2 {
				return M2EEResponse{Result: 3, Message: "The database has to be updated."}
			}
			return M2EEResponse{}
		},
		"execute_ddl_commands": ok,
	})
	if _, err := NewRuntimeController(opts).Start(); err != nil {
		t.Fatalf("Start: %v (calls %v)", err, m.calls)
	}
	want := "start execute_ddl_commands start execute_ddl_commands start"
	if got := strings.Join(m.calls, " "); got != want {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

// A runtime that keeps asking must not be answered forever: the rounds are
// bounded, and the error says how many ran.
func TestStart_SchemaUpdateRoundsAreBounded(t *testing.T) {
	m, opts := newMockAdmin(t, map[string]func(int) M2EEResponse{
		"start":                func(int) M2EEResponse { return M2EEResponse{Result: 3, Message: "The database has to be updated."} },
		"execute_ddl_commands": ok,
	})
	_, err := NewRuntimeController(opts).Start()
	if err == nil {
		t.Fatal("Start succeeded against a database that never becomes current")
	}
	ddl := 0
	for _, c := range m.calls {
		if c == "execute_ddl_commands" {
			ddl++
		}
	}
	if ddl != maxSchemaRounds {
		t.Errorf("ran %d schema rounds, want the bound %d (calls %v)", ddl, maxSchemaRounds, m.calls)
	}
	if !strings.Contains(err.Error(), "database has to be updated") || !strings.Contains(err.Error(), "rounds") {
		t.Errorf("error %q should say the database still needs updating after the rounds ran", err)
	}
}
