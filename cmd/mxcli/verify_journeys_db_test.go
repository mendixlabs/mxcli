// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// The boot takes the database options run --local has. Without any it stays on
// the built-in database, which needs no server.
func TestBuildBootsOnTheGivenDatabase(t *testing.T) {
	boot := &fakeApp{codes: map[string]int{"run wait": 3}}
	v := boot.runner()
	v.db = verify.Database{Type: "postgresql", Host: "127.0.0.1:5433", Name: "shifts", User: "app", Password: "@env:PGPASS"}
	out, err := v.build()
	if err != nil {
		t.Fatal(err)
	}
	call := strings.Join(boot.calls, "\n")
	for _, want := range []string{"--db-type postgresql", "--db-host 127.0.0.1:5433", "--db-name shifts", "--db-user app", "--db-password @env:PGPASS"} {
		if !strings.Contains(call, want) {
			t.Errorf("boot lacks %q: %s", want, call)
		}
	}
	if strings.Contains(call, "hsqldb") || strings.Contains(out.Note, "built-in") {
		t.Errorf("a PostgreSQL boot reads as the built-in database: %s / %q", call, out.Note)
	}

	// Control: no options → the built-in database, as before.
	boot = &fakeApp{codes: map[string]int{"run wait": 3}}
	v = boot.runner()
	if out, _ := v.build(); !strings.Contains(strings.Join(boot.calls, "\n"), "--db-type hsqldb") || !strings.Contains(out.Note, "built-in") {
		t.Errorf("default boot: %v / %q", boot.calls, out.Note)
	}
}

// A running app started with the same constants is accepted; one started with
// other constants, or none, is refused with the difference named. The database
// type is compared the same way.
func TestJourneysAcceptARunningAppWithTheSameConstants(t *testing.T) {
	app := runningApp()
	app.state.Args = []string{"--local", "--watch", "-p", "App.mpr", "--constant", "Sim.Speed=10", "--constant=Sim.Clock=fast"}
	sh := &fakeShell{}
	v := journeysRunner(t, sh, app)
	_ = verify.WriteMxBaseline(filepath.Join(v.baselineDir, "journeys.json"), journeysChecker, "", nil)

	v.journeysConstants = []string{"Sim.Clock=fast", "Sim.Speed=10"}
	if _, err := v.journeys(); err != nil || sh.calls != 1 {
		t.Errorf("same constants, other order: %v (ran %d)", err, sh.calls)
	}
	v.journeysConstants = []string{"Sim.Clock=fast", "Sim.Speed=1"}
	if _, err := v.journeys(); err == nil || !strings.Contains(err.Error(), "Sim.Speed=1") {
		t.Errorf("different constants: %v", err)
	}
	// The app has constants the journeys do not ask for: not the same app either.
	v.journeysConstants = nil
	if _, err := v.journeys(); err == nil || !strings.Contains(err.Error(), "Sim.Speed=10") {
		t.Errorf("app with constants, none asked: %v", err)
	}

	// The run state redacts a literal value (run_redact.go): the name is
	// compared, and the result says the value was not.
	app.state.Args = []string{"--local", "--constant", "Sim.Speed=" + redactedValue, "--constant=Sim.Clock=fast"}
	v.journeysConstants = []string{"Sim.Clock=fast", "Sim.Speed=10"}
	if out, err := v.journeys(); err != nil || !strings.Contains(out.Note, "Sim.Speed") || strings.Contains(out.Note, "Sim.Clock,") {
		t.Errorf("redacted value: %q, %v", out.Note, err)
	}
	v.journeysConstants = []string{"Sim.Clock=slow", "Sim.Speed=10"}
	if _, err := v.journeys(); err == nil {
		t.Error("a visible value that differs was accepted beside a redacted one")
	}
	v.journeysConstants = []string{"Sim.Clock=fast", "Sim.Other=10"}
	if _, err := v.journeys(); err == nil {
		t.Error("a redacted constant of another name was accepted")
	}
	// An empty value is a value: a constant of another name is not it.
	v.journeysConstants = []string{"Sim.Clock=fast", "Sim.Empty="}
	if _, err := v.journeys(); err == nil {
		t.Error("an empty-valued constant matched one of another name")
	}
	app.state.Args = []string{"--local", "-p", "App.mpr", "--constant", "Sim.Speed=10", "--constant=Sim.Clock=fast"}

	v.journeysConstants = []string{"Sim.Clock=fast", "Sim.Speed=10"}
	v.db = verify.Database{Type: "hsqldb"}
	if _, err := v.journeys(); err == nil || !strings.Contains(err.Error(), "postgresql") {
		t.Errorf("an app on PostgreSQL was used for journeys recorded on hsqldb: %v", err)
	}
	app.state.Args = append(app.state.Args, "--db-type", "hsqldb")
	if _, err := v.journeys(); err != nil {
		t.Errorf("same database type: %v", err)
	}
}

// Journeys that fail on the built-in database get a note that it may be the
// cause; passing ones, or failures on PostgreSQL, do not.
func TestJourneysNoteTheBuiltInDatabaseOnFailure(t *testing.T) {
	sh := &fakeShell{junit: playwrightJUnit, code: 1}
	app := runningApp()
	v := journeysRunner(t, sh, app)
	v.booted = true // booted by verify, with no database options: hsqldb
	_ = verify.WriteMxBaseline(filepath.Join(v.baselineDir, "journeys.json"), journeysChecker, "", nil)
	out, err := v.journeys()
	if err != nil || !strings.Contains(out.Note, "built-in database") {
		t.Errorf("failure on hsqldb: %q, %v", out.Note, err)
	}
	v.db = verify.Database{Type: "postgresql"}
	if out, _ := v.journeys(); strings.Contains(out.Note, "built-in database") {
		t.Errorf("failure on PostgreSQL: %q", out.Note)
	}
	v.db = verify.Database{}
	sh.junit, sh.code = strings.Replace(playwrightJUnit, `<failure message="two dialogs opened"/>`, "", 1), 0
	if out, _ := v.journeys(); strings.Contains(out.Note, "built-in database") {
		t.Errorf("passing on hsqldb: %q", out.Note)
	}
	// Asked for by name, the built-in database is still the built-in database.
	v.db = verify.Database{Type: "hsqldb"}
	sh.junit, sh.code = playwrightJUnit, 1
	if out, _ := v.journeys(); !strings.Contains(out.Note, "built-in database") {
		t.Errorf("failure on --db-type hsqldb: %q", out.Note)
	}
	v.db = verify.Database{}
	// A running app that verify did not boot, started on PostgreSQL (the default
	// of run --local): no note.
	v.booted = false
	if out, _ := v.journeys(); strings.Contains(out.Note, "built-in database") {
		t.Errorf("running app on PostgreSQL: %q", out.Note)
	}
	// The same, started on hsqldb.
	app.state.Args = []string{"--local", "--db-type", "hsqldb"}
	sh.junit, sh.code = playwrightJUnit, 1
	if out, _ := v.journeys(); !strings.Contains(out.Note, "built-in database") {
		t.Errorf("running app on hsqldb: %q", out.Note)
	}
}

// The database is recorded with the command, and the password only as a
// reference: a literal one never reaches the file.
func TestJourneysRecordTheDatabaseButNotALiteralPassword(t *testing.T) {
	sh := &fakeShell{junit: playwrightJUnit}
	v := journeysRunner(t, sh, runningApp())
	v.booted, v.update, v.acceptErrors = true, true, true
	v.db = verify.Database{Type: "postgresql", Name: "shifts", Password: "s3cret"}
	out, err := v.journeys()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(v.baselineDir, "journeys.json")
	b, _ := verify.LoadMxBaseline(p)
	if b == nil || b.Database == nil || b.Database.Name != "shifts" || b.Database.Password != "" {
		t.Errorf("recorded %+v", b)
	}
	if !strings.Contains(out.Note, "password") {
		t.Errorf("the note does not say the password was left out: %q", out.Note)
	}
	v.db.Password = "@env:PGPASS"
	_, _ = v.journeys()
	if b, _ := verify.LoadMxBaseline(p); b.Database.Password != "@env:PGPASS" {
		t.Errorf("a reference was not recorded: %+v", b.Database)
	}

	// Later runs take it from the file; flags override it.
	c, err := verifyJourneysConfig(journeysConfig{}, false, p)
	if err != nil || c.DB.Type != "postgresql" || c.DB.Name != "shifts" {
		t.Errorf("from the file: %+v, %v", c, err)
	}
	c, _ = verifyJourneysConfig(journeysConfig{DB: verify.Database{Type: "hsqldb"}}, false, p)
	if c.DB.Type != "hsqldb" || c.DB.Name != "" {
		t.Errorf("flags: %+v", c.DB)
	}
}

var _ = docker.PhaseRunning
