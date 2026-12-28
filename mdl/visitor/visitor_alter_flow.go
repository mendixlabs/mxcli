// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// exitAlterFlowStatement builds an AlterFlowStmt from
// ALTER MICROFLOW|NANOFLOW Module.Name { insert / replace / replace body of / drop }.
func (b *Builder) exitAlterFlowStatement(ctx *parser.AlterStatementContext) {
	stmt := &ast.AlterFlowStmt{Nanoflow: ctx.NANOFLOW() != nil}
	if qn := ctx.QualifiedName(); qn != nil {
		stmt.Name = buildQualifiedName(qn)
	}
	for _, opCtx := range ctx.AllAlterFlowOperation() {
		op := opCtx.(*parser.AlterFlowOperationContext)
		o := &ast.AlterFlowOperation{Target: alterFlowTargetText(op.AlterFlowTarget()), IfNotExists: op.IfNotExists() != nil}
		switch {
		case op.INSERT() != nil && op.BEFORE() != nil:
			o.Op = ast.AlterFlowInsertBefore
		case op.INSERT() != nil:
			o.Op = ast.AlterFlowInsertAfter
		case op.REPLACE() != nil && op.BODY() != nil:
			o.Op = ast.AlterFlowReplaceBody
		case op.REPLACE() != nil:
			o.Op = ast.AlterFlowReplace
		default:
			o.Op = ast.AlterFlowDrop
		}
		if frag, ok := op.AlterFlowFragment().(*parser.AlterFlowFragmentContext); ok && frag != nil {
			if body := frag.MicroflowBody(); body != nil {
				o.Body = buildMicroflowBody(body)
			}
		}
		stmt.Operations = append(stmt.Operations, o)
	}
	b.statements = append(b.statements, stmt)
}

// alterFlowTargetText returns a target as the author wrote it — whitespace and
// quoting included — since a statement pattern is matched token by token
// against describe's rendering, and the grammar only knows it as a run of
// arbitrary tokens.
func alterFlowTargetText(ctx parser.IAlterFlowTargetContext) string {
	if ctx == nil {
		return ""
	}
	start, stop := ctx.GetStart(), ctx.GetStop()
	// A conjured token (start -1) has no source text to slice (ako/mxcli#2957).
	if start == nil || stop == nil || start.GetInputStream() == nil || start.GetStart() < 0 || stop.GetStop() < start.GetStart() {
		return strings.TrimSpace(ctx.GetText())
	}
	return strings.TrimSpace(start.GetInputStream().GetText(start.GetStart(), stop.GetStop()))
}
