// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// oneShotGCPercent is the garbage collector's target for a command that reads
// or changes the project once and exits. Go's default, 100, collected often
// enough in a 0.2 s exec that the background mark workers were a quarter of
// its CPU samples; at 400 a one-microflow exec on testdata/pedapp went from
// about 195 to 175 ms, its peak memory from 107 to 151 MB (ako/mxcli#3393).
const oneShotGCPercent = 400

// oneShotCommands are the top-level commands that run once and exit. Anything
// else keeps Go's default: a server, the REPL or a watch loop stays up, and a
// higher target there is memory held for the life of the process.
var oneShotCommands = map[string]bool{
	"exec": true, "check": true, "diff": true, "describe": true, "show": true,
	"lint": true, "report": true, "graph-report": true, "refs": true,
	"callers": true, "callees": true, "impact": true, "context": true,
	"search": true, "structure": true, "project-tree": true, "rename": true,
	"fmt": true, "syntax": true, "version": true,
}

// gcPercentFor is the GC percentage cmd should run with, or 0 to leave the
// runtime as it is. command is the root's -c; lookup reads the environment.
// A GOGC the user set, any value, wins.
func gcPercentFor(cmd *cobra.Command, command string, lookup func(string) (string, bool)) int {
	if _, set := lookup("GOGC"); set {
		return 0
	}
	top := cmd
	for top.HasParent() && top.Parent() != cmd.Root() {
		top = top.Parent()
	}
	if top == cmd.Root() {
		if command != "" {
			return oneShotGCPercent
		}
		return 0 // the REPL
	}
	if oneShotCommands[top.Name()] {
		return oneShotGCPercent
	}
	return 0
}

// applyOneShotGCPercent sets the GC percentage for cmd, once cobra has
// resolved it.
func applyOneShotGCPercent(cmd *cobra.Command) {
	command := ""
	if f := cmd.Flags().Lookup("command"); f != nil && cmd == cmd.Root() {
		command = f.Value.String()
	}
	if p := gcPercentFor(cmd, command, os.LookupEnv); p != 0 {
		debug.SetGCPercent(p)
	}
}
