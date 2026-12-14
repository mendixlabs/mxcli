// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A @verify's query was read for its shape only, so `check -p` passed an
// unknown entity in its FROM and an unknown attribute in its WHERE, and the run
// reported the test as an ERROR (follow-up to ako/mxcli#3088,
// mendixlabs/mxcli#2150). With a project, the names now resolve as a view
// entity's do, and the finding names the @verify's own line.
//
// The controls are the forms an author writes against the same project: an
// attribute a specialization inherits from System.User, an aliased read, an
// association path, ID, and a subquery whose bare names belong to it.
func TestCheck_TestFileVerifyResolvesNames(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "pedapp")
	if _, err := os.Stat(filepath.Join(src, "PedApp.mpr")); err != nil {
		t.Skipf("PedApp fixture not found: %v", err)
	}
	dir := t.TempDir()
	if err := copyTree(src, dir); err != nil {
		t.Fatal(err)
	}
	mpr := filepath.Join(dir, "PedApp.mpr")
	_ = checkCmd.InheritedFlags()
	_ = rootCmd.PersistentFlags().Set("project", mpr)
	defer func() {
		_ = rootCmd.PersistentFlags().Set("project", "")
		rootCmd.PersistentFlags().Lookup("project").Changed = false
	}()

	check := func(t *testing.T, verify string) (int, string) {
		t.Helper()
		body := "/**\n * @test probe\n * @cleanup none\n * @verify " + verify + "\n */\nDECLARE $a Boolean = true;\n/\n"
		file := writeScript(t, t.TempDir(), "probe.test.mdl", body)
		var code int
		out := captureStd(t, func() { code = runCheckFiles(checkCmd, []string{file}) })
		return code, out
	}

	bad := map[string]struct{ verify, want string }{
		"unknown entity":                {"select count(*) as n from System.Userz = 0", "System.Userz"},
		"unknown entity before WHERE":   {"select count(*) as n from System.Userz where Name = 'x' = 0", "System.Userz"},
		"unknown attribute in WHERE":    {"select count(*) as n from System.User where Nmae = 'x' >= 0", "Nmae"},
		"unknown inherited attribute":   {"select count(*) as n from Administration.Account where Nmae = 'x' >= 0", "Nmae"},
		"unknown attribute via alias":   {"select count(*) as n from Administration.Account as a where a.FullNmae = 'x' >= 0", "FullNmae"},
		"unknown attribute selected":    {"select Nmae from System.User where Name = 'x' = 'x'", "Nmae"},
		"unknown entity in a JOIN":      {"select count(*) as n from System.User as u join Administration.Nope as x on x.ID = u.ID >= 0", "Administration.Nope"},
		"unknown entity in a subquery":  {"select count(*) as n from System.User where ID in (select x.ID from System.Nope as x) >= 0", "System.Nope"},
		"lowercase keyword, bare where": {"select count(*) as n from System.User where Name = 'x' and Blocked = false and Nope = 1 >= 0", "Nope"},
	}
	for name, c := range bad {
		t.Run(name, func(t *testing.T) {
			code, out := check(t, c.verify)
			if code == 0 || !strings.Contains(out, c.want) || !strings.Contains(out, "MDL-TEST01") {
				t.Errorf("@verify %s: want MDL-TEST01 naming %q (exit %d):\n%s", c.verify, c.want, code, out)
			}
			// The @verify is on line 4 of the file.
			if !strings.Contains(out, "line 4") {
				t.Errorf("@verify %s: the finding does not name the @verify's line 4:\n%s", c.verify, out)
			}
		})
	}

	good := map[string]string{
		"System entity":           "select count(*) as n from System.User where Name = 'x' >= 0",
		"inherited attribute":     "select count(*) as n from Administration.Account where Name = 'x' and FullName != 'y' >= 0",
		"aliased":                 "select count(*) as n from Administration.Account as a where a.FullName = 'x' >= 0",
		"ID":                      "select count(*) as n from System.User where ID != empty >= 0",
		"association path":        "select count(*) as n from System.User as u where u/System.UserRoles/System.UserRole/Name = 'x' >= 0",
		"bare association path":   "select count(*) as n from System.User where System.UserRoles/System.UserRole/Name = 'x' >= 0",
		"subquery's own names":    "select count(*) as n from System.User where ID in (select r.ID from System.UserRole as r where r.Name = 'x') >= 0",
		"selected attribute":      "select Name from System.User where Name = 'x' = 'x'",
		"selected and aliased":    "select Name as UserName from System.User where Name = 'x' = 'x'",
		"date token and function": "select count(*) as n from System.User where LastLogin < '[%CurrentDateTime%]' and length(Name) > 0 >= 0",
		"order by alias":          "select max(Name) as m from System.User group by Blocked order by m = 'x'",
	}
	for name, verify := range good {
		t.Run(name, func(t *testing.T) {
			if code, out := check(t, verify); code != 0 {
				t.Errorf("@verify %s: a valid query was refused (exit %d):\n%s", verify, code, out)
			}
		})
	}
}
