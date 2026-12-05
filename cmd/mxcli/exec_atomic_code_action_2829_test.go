// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#2829: a failed exec rolled back the model but not a code action's
// generated source, so javasource/<module>/actions/X.java (and the .js of a
// JavaScript action) stayed behind with no action in the model, while exec said
// "the project is as it was before exec".

const codeActionScript2829 = "create module Atom2829;\n" +
	"create java action Atom2829.JA_Hello() returns String as $$\nreturn \"hi\";\n$$;\n" +
	"create javascript action Atom2829.JSA_Hello() returns String as $$\nreturn \"hi\";\n$$;\n"

func TestExecRollsBackCodeActionSource(t *testing.T) {
	for _, fx := range atomicFixtures {
		t.Run(fx.name, func(t *testing.T) {
			dir := copyFixtureTree(t, fx.src)
			before := hashTree(t, dir)

			err := runScriptOn(t, filepath.Join(dir, fx.mpr), codeActionScript2829+"drop entity Atom2829.DoesNotExist;\n")
			if err == nil {
				t.Fatal("the script's last statement fails; exec reported success")
			}
			if !strings.Contains(err.Error(), "Nothing was written") {
				t.Errorf("error does not say the writes were rolled back: %v", err)
			}
			if diff := diffTrees(before, hashTree(t, dir)); diff != "" {
				t.Errorf("a failed exec left the project changed:\n%s", diff)
			}
		})
	}
}

// THE CONTROL: without the failing statement the script writes both sources, so
// the test above does not pass because no source is ever written.
func TestExecWritesCodeActionSource(t *testing.T) {
	for _, fx := range atomicFixtures {
		t.Run(fx.name, func(t *testing.T) {
			dir := copyFixtureTree(t, fx.src)
			if err := runScriptOn(t, filepath.Join(dir, fx.mpr), codeActionScript2829); err != nil {
				t.Fatalf("exec: %v", err)
			}
			for _, p := range []string{
				filepath.Join("javasource", "atom2829", "actions", "JA_Hello.java"),
				filepath.Join("javascriptsource", "atom2829", "actions", "JSA_Hello.js"),
			} {
				if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
					t.Errorf("%s was not written: %v", p, err)
				}
			}
		})
	}
}
