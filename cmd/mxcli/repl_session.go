// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"io"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/repl"
)

// newSessionREPL is the interactive REPL as `mxcli` without -c runs it: the
// backend factory that honours --mcp, the tracer, and the project's write lock
// around each input that may write.
func newSessionREPL(in io.Reader, out, errOut io.Writer) *repl.REPL {
	r := repl.New(in, out)
	// Honor --mcp in interactive mode; the REPL ignored it and used its
	// own local backend. The unified factory routes writes to the model
	// engine or to a live Studio Pro as configured. Must precede the
	// auto-connect, since CONNECT consumes the factory.
	r.SetBackendFactory(newBackendFactory())
	r.SetTracer(mcpTracer())
	r.SetWriteGuard(replWriteGuard(errOut))
	return r
}

// replWriteGuard takes the project's write lock for one REPL input that may
// write the project, as `exec` and `-c` do for a run (ako/mxcli#3127). Without
// it a REPL write ran beside an `exec` or `-c` writing the same unit, and one
// side's change was lost although both reported success. The lock is taken
// per input, never for the whole session, so an idle REPL blocks nobody; an
// input that only reads takes none. While another writer holds it the input
// waits; one held for the whole wait is refused and nothing of it runs.
func replWriteGuard(errOut io.Writer) repl.WriteGuard {
	return func(prog *ast.Program, projectPath string) (func(), error) {
		if projectPath == "" || !programWritesModel(prog) {
			return func() {}, nil
		}
		var msg strings.Builder
		release, code := acquireProjectWriteLock(projectPath, "interactive session", &msg)
		if code != 0 {
			return nil, errors.New(strings.TrimPrefix(strings.TrimSpace(msg.String()), "Error: "))
		}
		_, _ = io.WriteString(errOut, msg.String()) // a rolled-back earlier run, if any
		return release, nil
	}
}
