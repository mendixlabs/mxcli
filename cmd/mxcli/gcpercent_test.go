// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/spf13/cobra"
)

// ako/mxcli#3393: the garbage collector's background workers were about a
// quarter of the CPU of a one-microflow exec, a process that lives 0.2 s.
// A one-shot command collects less often; a process that stays up does not,
// and a GOGC the user set wins.
func TestOneShotGCPercent(t *testing.T) {
	find := func(args ...string) *cobra.Command {
		t.Helper()
		c, _, err := rootCmd.Find(args)
		if err != nil {
			t.Fatalf("find %v: %v", args, err)
		}
		return c
	}
	cases := []struct {
		name    string
		cmd     *cobra.Command
		command string // root's -c
		gogc    string // "-" for unset
		want    int    // 0: leave the runtime alone
	}{
		{"exec", find("exec"), "", "-", oneShotGCPercent},
		{"check", find("check"), "", "-", oneShotGCPercent},
		{"describe", find("describe"), "", "-", oneShotGCPercent},
		{"root -c", rootCmd, "show modules", "-", oneShotGCPercent},
		{"REPL", rootCmd, "", "-", 0},
		{"lsp", find("lsp"), "", "-", 0},
		{"serve", find("serve"), "", "-", 0},
		{"run", find("run"), "", "-", 0},
		{"tui", find("tui"), "", "-", 0},
		{"user GOGC wins", find("exec"), "", "100", 0},
		{"user GOGC=off wins", find("exec"), "", "off", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(string) (string, bool) { return tc.gogc, tc.gogc != "-" }
			if got := gcPercentFor(tc.cmd, tc.command, lookup); got != tc.want {
				t.Errorf("gcPercentFor = %d, want %d", got, tc.want)
			}
		})
	}
}
