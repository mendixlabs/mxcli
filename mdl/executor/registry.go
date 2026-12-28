// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
)

// StmtHandler executes a single statement type.
// Implementations receive the concrete statement via type assertion.
type StmtHandler func(ctx *ExecContext, stmt ast.Statement) error

// Registry maps AST statement types to their handler functions.
type Registry struct {
	handlers map[reflect.Type]StmtHandler
}

// NewRegistry creates a Registry with all statement handlers registered.
func NewRegistry() *Registry {
	r := &Registry{
		handlers: make(map[reflect.Type]StmtHandler),
	}
	// Registration functions are called here explicitly (no init()).
	// Each function registers handlers for its domain.
	registerConnectionHandlers(r)
	registerModuleHandlers(r)
	registerEnumerationHandlers(r)
	registerConstantHandlers(r)
	registerDatabaseConnectionHandlers(r)
	registerEntityHandlers(r)
	registerAssociationHandlers(r)
	registerMicroflowAndNanoflowHandlers(r)
	registerPageHandlers(r)
	registerSecurityHandlers(r)
	registerNavigationHandlers(r)
	registerTranslationHandlers(r)
	registerImageHandlers(r)
	registerQueueHandlers(r)
	registerScheduledEventHandlers(r)
	registerRegularExpressionHandlers(r)
	registerXmlSchemaHandlers(r)
	registerAuthenticationHandlers(r)
	registerValidationRuleHandlers(r)
	registerWorkflowHandlers(r)
	registerBusinessEventHandlers(r)
	registerSettingsHandlers(r)
	registerODataHandlers(r)
	registerJSONStructureHandlers(r)
	registerMessageDefinitionHandlers(r)
	registerMappingHandlers(r)
	registerRESTHandlers(r)
	registerDataTransformerHandlers(r)
	registerQueryHandlers(r)
	registerStylingHandlers(r)
	registerRepositoryHandlers(r)
	registerSessionHandlers(r)
	registerLintHandlers(r)
	registerAlterPageHandlers(r)
	registerFragmentHandlers(r)
	registerSQLHandlers(r)
	registerImportHandlers(r)
	registerAgentEditorHandlers(r)
	return r
}

// Register maps a statement type to its handler. It panics on duplicate
// registrations to catch wiring errors at startup.
func (r *Registry) Register(stmt ast.Statement, handler StmtHandler) {
	t := reflect.TypeOf(stmt)
	if _, exists := r.handlers[t]; exists {
		panic(fmt.Sprintf("registry: duplicate handler registration for %s", t))
	}
	r.handlers[t] = handler
}

// Lookup returns the handler for the given statement, or nil if none is
// registered.
func (r *Registry) Lookup(stmt ast.Statement) StmtHandler {
	return r.handlers[reflect.TypeOf(stmt)]
}

// Dispatch finds and executes the handler for stmt. Returns an
// UnsupportedError if no handler is registered.
func (r *Registry) Dispatch(ctx *ExecContext, stmt ast.Statement) error {
	h := r.Lookup(stmt)
	if h == nil {
		return mdlerrors.NewUnsupported(fmt.Sprintf("unhandled statement type %T", stmt))
	}
	// CREATE … IF NOT EXISTS: an element that is already there is left
	// untouched, and the handler — which would refuse or rewrite it — never
	// runs (ako/mxcli#731).
	// RENAME … IF EXISTS whose source is gone or whose new name is taken is a
	// skip, decided before the name-clash refusal below (mendixlabs/mxcli#1691).
	if r, ok := stmt.(*ast.RenameStmt); ok {
		if note := renameIfExistsSkip(ctx, r); note != "" {
			fmt.Fprintln(ctx.Output, note)
			return nil
		}
	}
	if skipped, err := skipExistingCreate(ctx, stmt); skipped || err != nil {
		return err
	}
	// A create that would give an element a name another kind already has in
	// its module — a nanoflow over a microflow, a snippet over a page, an
	// enumeration over an entity — is refused before the handler writes it:
	// Mendix rejects the model (CE0122 / CE0065, ako/mxcli#793).
	if err := refuseNameClash(ctx, stmt); err != nil {
		return err
	}
	err := h(ctx, stmt)
	// DROP … IF EXISTS: a missing target is a skip, not a failure (#531). The
	// guard lives here rather than in the ~35 drop handlers because every one
	// of them already reports a missing target as NotFoundError; any other
	// error — not connected, a failed write — still propagates.
	if g, ok := stmt.(ast.IfExistsDrop); ok && g.DropIfExists() && err != nil {
		var nf *mdlerrors.NotFoundError
		if errors.As(err, &nf) {
			fmt.Fprintf(ctx.Output, "%s, skipped (if exists)\n", nf.Error())
			return nil
		}
	}
	return err
}

// Validate checks that every known AST statement type has a registered
// handler. Returns an error listing all unregistered types, or nil if
// the registry is complete.
func (r *Registry) Validate(knownTypes []ast.Statement) error {
	var missing []string
	for _, s := range knownTypes {
		t := reflect.TypeOf(s)
		if _, ok := r.handlers[t]; !ok {
			missing = append(missing, t.String())
		}
	}
	if len(missing) > 0 {
		return mdlerrors.NewValidationf("registry: %d unregistered statement type(s): %v", len(missing), missing)
	}
	return nil
}

// HandlerCount returns the number of registered handlers.
func (r *Registry) HandlerCount() int {
	return len(r.handlers)
}
