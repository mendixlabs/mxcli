// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ValidateProgram runs every semantic check mxcli can make from the parsed
// script alone, plus the few that additionally consult a project when one is
// given. It is the single definition of "what `mxcli check` checks".
//
// It exists as one function because it has two callers that must not diverge:
// `mxcli check`, which reports the violations, and `mxcli exec`, which refuses
// to apply a script whose violations include an error. Those were previously
// unconnected — `check` held this list inline and `exec` ran none of it — so a
// script `check` rejected was applied by `exec` anyway (mxcli-banking findings,
// slice 2: "a page with an invalid widget property was written to the model").
// Keeping the list in one place is what makes "check before exec" enforceable
// rather than a convention.
//
// projectPath may be empty; the checks that need a project skip themselves.
// Parse errors are the caller's business — this operates on a built program.
func ValidateProgram(prog *ast.Program, projectPath string) []linter.Violation {
	// Statement-level checks that need no project connection.
	var violations []linter.Violation
	securityEnabled := programEnablesSecurity(prog)
	// The project, opened at most once and only if a check needs it.
	var lazyProject backend.FullBackend
	lazyOpened := false
	project := func() backend.FullBackend {
		if !lazyOpened {
			lazyOpened = true
			lazyProject = openProjectForValidation(projectPath)
		}
		return lazyProject
	}
	defer func() {
		if lazyProject != nil {
			_ = lazyProject.Disconnect()
		}
	}()
	// Which Java/JavaScript action calls target a void action — such a call
	// declares no variable (MDL063, #953). The script answers for the actions
	// it creates; the project for the rest.
	voids := newVoidCodeActions(prog, project)
	// owner Both between an entity and itself or its generalization (CE0002).
	violations = append(violations, ValidateAssociationOwnerBoth(prog)...)
	// a snippet that reaches itself through snippet calls (CE0534).
	violations = append(violations, ValidateSnippetCycles(prog, project)...)
	// A mapping element whose association does not connect it to its parent (CE0295).
	violations = append(violations, ValidateMappingAssociations(prog, project)...)
	// An alter that leaves a published OData attribute published as the wrong type (CE5016).
	violations = append(violations, ValidatePublishedAttributeTypes(prog, project)...)
	// A mapping value of the wrong type (CE5015) or naming no attribute (CE1613),
	// and an import from mapping fed something that is not text (CE0239).
	violations = append(violations, ValidateMappingValues(prog, project)...)
	// A JSON member or root step the structure does not have (exec refuses it).
	violations = append(violations, ValidateMappingSchemaPaths(prog, project)...)
	violations = append(violations, ValidateImportFromMappingInputs(prog, project)...)
	// A published REST service path, resource or operation the build rejects
	// (CE3471, CE0357, CE0331, CE0358).
	violations = append(violations, ValidatePublishedRestShape(prog)...)
	// A list item, second list or download of the wrong entity, or a change of a
	// list (CE0117, CE0024, CE0480, CE1613).
	violations = append(violations, ValidateMicroflowOperandEntities(prog, project)...)
	// A calculated attribute exec refuses, or an index on one (CE0083).
	violations = append(violations, ValidateCalculatedAttributes(prog, project)...)
	// An entity-type action parameter given an expression: a project that
	// cannot be loaded (MDL-JA04, ako/mxcli#3055).
	violations = append(violations, ValidateEntityTypeArguments(prog)...)
	for _, stmt := range prog.Statements {
		// Check enumeration values for reserved words
		if enumStmt, ok := stmt.(*ast.CreateEnumerationStmt); ok {
			violations = append(violations, ValidateEnumeration(enumStmt)...)
		}
		// Check entity attributes for reserved system names
		if entityStmt, ok := stmt.(*ast.CreateEntityStmt); ok {
			violations = append(violations, ValidateEntity(entityStmt)...)
		}
		// A view entity or a rename lands on a reserved entity name (CE7247);
		// a created entity reports it through ValidateEntity above.
		switch stmt.(type) {
		case *ast.CreateViewEntityStmt, *ast.RenameStmt:
			violations = append(violations, validateReservedEntityName(stmt)...)
		}
		// Apply the same per-attribute checks to ALTER ENTITY ADD ATTRIBUTE
		if alterStmt, ok := stmt.(*ast.AlterEntityStmt); ok {
			violations = append(violations, ValidateAlterEntity(alterStmt)...)
		}
		// An association carries the same pair of contradictory guards (MDL085),
		// and its FROM entity must live in the module it is declared in (MDL070) —
		// the remote-parent form writes a project that cannot be opened.
		if assocStmt, ok := stmt.(*ast.CreateAssociationStmt); ok {
			violations = append(violations, validateIdempotencyGuard(
				assocStmt.CreateOrModify, assocStmt.IfNotExists, "association", assocStmt.Name.String())...)
			violations = append(violations, ValidateAssociationModules(assocStmt)...)
		}
		// A published MCP service the runtime would not start (ako/mxcli#2020).
		if pubStmt, ok := stmt.(*ast.CreatePublishedMCPServiceStmt); ok {
			violations = append(violations, ValidatePublishedMCPService(pubStmt)...)
		}
		// Every other guarded create carries the same contradiction (#731).
		// Entities and associations report it above, from their own flags.
		violations = append(violations, validateCreateGuardContradiction(stmt)...)
		// A user role with no System module role cannot sign in (CE0156) — but
		// only once security is on, which the script may say itself.
		if roleStmt, ok := stmt.(*ast.CreateUserRoleStmt); ok {
			violations = append(violations, ValidateUserRoleSystemModuleRole(roleStmt, securityEnabled)...)
		}
		// A navigation menu item with no icon is unreadable once the sidebar is
		// collapsed to its icon rail (MDL077). Covers both statements that carry
		// menu items, which share one AST node so they cannot diverge.
		// Text accepted and not stored: an index name (a Mendix index is
		// anonymous, MDL-IDX01) and a doc comment on an enumeration value
		// (MDL-ENUMDOC01). Warnings — the model itself is right (ako/mxcli#706).
		violations = append(violations, validateIndexNames(stmt)...)
		violations = append(violations, validateEnumValueDocs(stmt)...)
		violations = append(violations, validateMenuItemIcons(stmt)...)
		// A NativePhone bottom bar is flat, page-only and glyph-iconed; exec
		// refuses the rest, one at a time (MDL-NATIVEBAR01, ako/mxcli#2561).
		violations = append(violations, validateNativeBottomBar(stmt)...)
		violations = append(violations, validateGlyphCodes(stmt)...)
		// A `[%Token%]` whose name Mendix does not have where it is written:
		// lexed whatever the name, so a typo passed check and exec and the build
		// refused it, CE0117 or CE0161 (MDL-TOKEN01, ako/mxcli#2271).
		violations = append(violations, validateTokenNames(stmt)...)
		// A layout must declare exactly one placeholder named `Main`, with unique
		// names (MDL081/MDL082). mxbuild validates this — CE0848/CE0849/CE0495 —
		// and nothing before it resolves a placeholder name, so the reported
		// script passed check AND exec and failed a build later
		// (mendixlabs/mxcli#1063).
		violations = append(violations, validateLayoutPlaceholders(stmt)...)
		// A data view in a layout (CE6086), a toggling region with no sidebar
		// toggle (CE0611), a toggle the layout's outermost scroll container does
		// not hold (CE0628), a toggle on a page or snippet (CE6086): each passed
		// check and exec and failed the build (MDL-LAYOUT01..04, ako/mxcli#2461).
		violations = append(violations, validateLayoutWidgets(stmt)...)
		// `optional` on a snippet parameter, which no version stores (MDL087). A
		// primitive one is a version gate, 11.17+ (mendixlabs/mxcli#1028).
		violations = append(violations, validateSnippetParameters(stmt)...)
		// A page, snippet, Java action or JavaScript action parameter named with
		// a platform-reserved word (`Context`, `Type`, `Id`, …): CE7247 at build
		// time, after exec wrote the document and its callers (MDL-PARAM01,
		// ako/mxcli#1651). The list attributes and enumeration values use.
		violations = append(violations, validateReservedParameterNames(stmt)...)
		// A name outside Mendix's grammar (`"1abc"`, `"a-b"`, `"café"`): CE7247
		// on every element kind measured (MDL145, check-gap f260).
		violations = append(violations, validateElementNames(stmt)...)
		// A business event message attribute named with a platform-reserved
		// word (`id`, `Type`, …): no entity can declare it, so mxbuild reports
		// it "not present on the entity" (MDL-BE08, ako/mxcli#1407).
		violations = append(violations, validateBusinessEventReservedAttributes(stmt)...)
		// A stated business event channel that makes no Kafka topic, or two
		// messages of one service on one channel: mx check passes both, the
		// broker or the deployment does not (MDL-BE09/BE10, ako/mxcli#1407).
		violations = append(violations, validateBusinessEventChannels(stmt)...)
		// A microflow's URL / export level / concurrency clauses, against the
		// same rules the writer applies (MDL-MF01..MF04).
		violations = append(violations, validateMicroflowDocumentProperties(stmt)...)
		// A page with parameters and a Url must name each parameter in it (CE5601).
		if pageStmt, ok := stmt.(*ast.CreatePageStmtV3); ok {
			violations = append(violations, ValidatePageURLParameters(pageStmt)...)
			// …and every `{…}` segment must name a parameter (CE5606/CE5603).
			violations = append(violations, ValidatePageURLSegments(pageStmt)...)
		}
		// A Java action parameter typed by an unqualified name that is no
		// declared type parameter is written as the entity `.Name` — CE1613
		// at build time (MDL-JA01, mendixlabs/mxcli#1404).
		if jaStmt, ok := stmt.(*ast.CreateJavaActionStmt); ok {
			violations = append(violations, validateJavaActionTypeNames(jaStmt)...)
			// A return type no action can have (MDL-JA03).
			violations = append(violations, validateJavaActionReturnType(jaStmt)...)
		}
		// A text template is a Java action type only (MDL-JSA01).
		if jsStmt, ok := stmt.(*ast.CreateJavaScriptActionStmt); ok {
			violations = append(violations, validateJavaScriptActionTypes(jsStmt)...)
		}
		// Check microflow body for common issues
		if mfStmt, ok := stmt.(*ast.CreateMicroflowStmt); ok {
			violations = append(violations, validateMicroflowWith(mfStmt, voids)...)
			violations = append(violations,
				ValidateFlowParameterAnnotations("microflow '"+mfStmt.Name.String()+"'", mfStmt.Parameters)...)
		}
		// An alter fragment is a body too: an annotation its builder drops was
		// refused in create and passed here (mendixlabs/mxcli#1597).
		if afStmt, ok := stmt.(*ast.AlterFlowStmt); ok {
			violations = append(violations, validateAlterFlowWith(afStmt, voids)...)
		}
		// Parameter annotations for the two flow flavours that do not go through
		// ValidateMicroflow but share the parameter grammar.
		if nfStmt, ok := stmt.(*ast.CreateNanoflowStmt); ok {
			// MDL044 over the body (mendixlabs/mxcli#1033).
			violations = append(violations, validateNanoflowWith(nfStmt, voids)...)
			violations = append(violations,
				ValidateFlowParameterAnnotations("nanoflow '"+nfStmt.Name.String()+"'", nfStmt.Parameters)...)
		}
		// An assert outside a testflow: CE0009 at build time (MDL-ASSERT01).
		violations = append(violations, assertOutsideTestflowViolations(stmt)...)
		if tfStmt, ok := stmt.(*ast.CreateTestflowStmt); ok {
			violations = append(violations, validateMicroflowWith(testflowAsMicroflow(tfStmt), voids)...)
		}
		if ruleStmt, ok := stmt.(*ast.CreateRuleStmt); ok {
			violations = append(violations,
				ValidateFlowParameterAnnotations("rule '"+ruleStmt.Name.String()+"'", ruleStmt.Parameters)...)
			violations = append(violations,
				setTargetViolations("rule", ruleStmt.Name.String(), ruleStmt.Parameters, ruleStmt.Body)...)
			// A rule logs and may send email (MDL-TEMPLATE01, ako/mxcli#1683).
			violations = append(violations,
				messageTemplateViolations("rule", ruleStmt.Name.String(), ruleStmt.Body)...)
			// …and its templates' braces (MDL-TEMPLATE02, ako/mxcli#1397).
			violations = append(violations,
				templateGrammarViolations("rule", ruleStmt.Name.String(), ruleStmt.Body)...)
			// $currentObject outside an iterator expression (CE0109).
			violations = append(violations, ruleCurrentObjectViolations(ruleStmt)...)
		}
		// Check workflow for constructs MxBuild rejects (missing page,
		// single-outcome-with-activities, invalid decision outcome names)
		if wfStmt, ok := stmt.(*ast.CreateWorkflowStmt); ok {
			violations = append(violations, ValidateWorkflow(wfStmt)...)
		}
		// ALTER WORKFLOW … INSERT BRANCH writes the same outcome value, so it
		// carries the same load-time trap (MDL-WF03); an ALTER that inserts or
		// replaces an activity reaches the same build errors as a CREATE body, so
		// MDL-WF06 is checked over what it introduces.
		if awfStmt, ok := stmt.(*ast.AlterWorkflowStmt); ok {
			violations = append(violations, ValidateAlterWorkflow(awfStmt)...)
		}
		// A page element is addressed by name; a caption or @n target is
		// refused before exec would stop on it (MDL-ALTER01).
		violations = append(violations, validateAlterPageAddresses(stmt)...)
		// Check GRANT for member rights Mendix cannot store
		if grantStmt, ok := stmt.(*ast.GrantEntityAccessStmt); ok {
			violations = append(violations, ValidateGrantEntityAccess(grantStmt)...)
		}
		if revokeStmt, ok := stmt.(*ast.RevokeEntityAccessStmt); ok {
			violations = append(violations, ValidateRevokeEntityAccess(revokeStmt)...)
		}
		// Check typed ALTER SETTINGS / CREATE CONFIGURATION property values
		if setStmt, ok := stmt.(*ast.AlterSettingsStmt); ok {
			violations = append(violations, ValidateSettings(setStmt)...)
		}
		if cfgStmt, ok := stmt.(*ast.CreateConfigurationStmt); ok {
			violations = append(violations, ValidateCreateConfiguration(cfgStmt)...)
		}
		// Check database connection credentials: a literal where Mendix
		// stores a constant reference writes an UNOPENABLE project.
		if dbStmt, ok := stmt.(*ast.CreateDatabaseConnectionStmt); ok {
			violations = append(violations, ValidateDatabaseConnection(dbStmt)...)
		}
		// Check view entity OQL
		if viewStmt, ok := stmt.(*ast.CreateViewEntityStmt); ok {
			if viewStmt.Query.RawQuery != "" {
				violations = append(violations, ValidateOQLSyntax(viewStmt.Query.RawQuery)...)
				violations = append(violations, ValidateOQLTypes(viewStmt.Query.RawQuery, viewStmt.Attributes)...)
				violations = append(violations, ValidateOQLPortability(viewStmt.Query.RawQuery)...)
				violations = append(violations, ValidateViewAttributeDeclarations(viewStmt.Query.RawQuery, viewStmt.Attributes)...)
			}
		}
	}

	// MDL-WF02 for ALTER WORKFLOW: a user task the script leaves with one outcome
	// holding activities (CE1876). Judged over the whole script, since a later
	// statement may add the second outcome; a stored task's outcomes need the
	// project (ako/mxcli#2097, mendixlabs/mxcli#1798).
	violations = append(violations, validateAlterWorkflowSingleOutcomes(prog, project)...)

	// Check for intra-script duplicate definitions (CREATE X … CREATE X without DROP)
	violations = append(violations, CheckScriptDuplicates(prog)...)

	// An ALTER PAGE / SNIPPET target on a document the script itself creates,
	// against the names that document holds by then — building blocks and
	// fragments expanded as exec expands them, which needs the project
	// (MDL-ALTER02, ako/mxcli#2182). The stored-document passes skip such a
	// document, so a misspelt target passed check and stopped exec.
	violations = append(violations, ValidateScriptWidgetTargets(prog, project)...)

	// A member named like one already on its entity's generalization chain
	// (CE0069, ako/mxcli#1645), among what the script declares and the System
	// module. With a project, the reference pass judges it against the whole
	// model instead (validateMemberNameClashes) — running both would report it
	// twice.
	if projectPath == "" {
		violations = append(violations, scriptMemberNameClashes(prog)...)
	}

	// Validate design properties against the project's theme registry
	// (themesource design-properties.json) — flags unknown keys and invalid
	// option values, listing the allowed values. Only runs with --project.
	violations = append(violations, ValidateDesignProperties(prog, projectPath, project)...)

	// The same question for ALTER STYLING, which that pass never looked at — the
	// one statement whose entire job is writing design properties, and the one
	// where an unsupported key was silent until mxbuild said CE6083
	// (ako/mxcli#509). Here it asks whether ANY widget type declares the key;
	// the reference pass, which can open the document, then judges a key some
	// OTHER type declares against the stored widget's own type
	// (validateAlterStylingStoredTypes, ako/mxcli#613). See the file comment.
	violations = append(violations, validateAlterStylingDesignProps(
		prog, LoadThemeRegistryForProject(projectPath))...)

	// Validate pluggable widget properties against widget definitions —
	// catches typos in property keys before MxBuild does. Uses built-in
	// definitions alone when no project is given; with --project, also
	// loads project-installed .def.json files for full coverage.
	violations = append(violations, withoutWebOnlyNotesOnNativePages(ValidateWidgetProperties(prog, projectPath), prog, project)...)

	// Warn (MPR010) when an edit/new form (a parameter-bound DataView) is not
	// wrapped in a layout grid — its label/input widths only render correctly
	// inside a layoutgrid. Same rule as the MPR010 lint rule, surfaced at
	// authoring time on the AST.
	// A page on a native layout is exempt (ako/mxcli#962); only the project
	// can say which layouts are native.
	violations = append(violations, ValidatePageLayoutGrid(prog, projectNativeLayouts(project))...)

	// A pluggable widget whose package declares the other platform than its
	// page's — a web combobox on a native page, a native slider on a web one
	// (MDL-WIDGET55). Judged only where both platforms are known.
	violations = append(violations, ValidateWidgetPlatforms(prog, projectPath, project)...)

	// A layout-grid row whose desktop widths do not add up to 12, in a project
	// whose mxbuild still requires it (MDL-GRID01, CE0535).
	violations = append(violations, ValidateLayoutGridRowWeights(prog, project)...)

	// A widget data source constraint whose one-hop comparand is the wrong type
	// (MDL-XPATH02) or names its association unqualified (MDL-XPATH01) —
	// CE0161 at build time (mendixlabs/mxcli#1466). The script's declarations
	// answer first; the project, when there is one, for the rest.
	violations = append(violations, ValidateDatasourceXPathComparands(prog, project)...)

	// A constant in any XPath constraint (MDL-XPATH03): mxbuild rejects
	// `[Total > @Mod.C]` with CE0161 whether or not the constant exists, so this
	// needs no project (ako/mxcli#1685).
	violations = append(violations, validateXPathConstants(prog)...)

	// A function XPath does not have in a data source, access rule, targeting
	// or offline sync constraint (MDL091) — CE0161; the retrieve slot is the
	// microflow validator's.
	violations = append(violations, validateXPathFunctionNames(prog)...)

	// An association between a persistable and a non-persistable entity must
	// start in the non-persistable one and have owner Default — CE0001
	// (MDL-ASSOC01, ako/mxcli#819). The script's declarations answer first.
	violations = append(violations, ValidateAssociationPersistence(prog, project)...)

	// Warn (MDL-OFFLINE01) when a page binds an attribute across more than one
	// association in a project that has an offline navigation profile. Mendix
	// rejects those with CE6206 on any page an offline profile can reach, and
	// the error appears far from the statement that caused it — adding the
	// PROFILE is what invalidates pages written earlier.
	violations = append(violations, ValidateOfflineAttributePaths(prog, project)...)

	// Warn (MDL-WORKFLOW10) when a microflow completes a user task it never
	// assigned. TARGETING decides who may SEE a task; it does not assign it, and
	// completing an unassigned one fails only at runtime, with the button
	// appearing to do nothing.
	violations = append(violations, ValidateTaskClaimsIn(prog, func() func(major, minor int) bool {
		return projectVersionAtLeast(project())
	})...)

	// Warn (MDL-WF20) when a user task's page has no button that completes one
	// of its outcomes: the instance waits at the task and nothing reports it.
	violations = append(violations, ValidateTaskPageOutcomes(prog)...)

	// Flag control-bar buttons that pass $currentObject — a control bar is
	// not row-scoped, so the argument is unbound (CE1571) at build time.
	violations = append(violations, ValidatePageButtonContext(prog)...)
	violations = append(violations, ValidateTopLevelCurrentObject(prog)...)
	violations = append(violations, ValidatePageUndefinedVariables(prog)...)

	// Flag a database-connection TYPE Studio Pro does not offer. mxcli writes
	// the string through and mxbuild does not check it, so a wrong value
	// builds green and simply does not connect.
	violations = append(violations, ValidateDatabaseConnectionType(prog)...)

	// Flag OData property names nothing below will act on. The grammar takes
	// any `name: value` pair, so a typo used to be discarded in silence and
	// the model quietly lacked what the author asked for.
	violations = append(violations, ValidateODataProperties(prog)...)

	// Flag a microflow-backed OData resource whose read microflow cannot keep
	// the promises the service makes for it. A read microflow has no
	// System.HttpResponse parameter, so it cannot answer 400 — its contract
	// has to be declared correctly up front, and nothing else checks that.
	violations = append(violations, ValidateODataReadContract(prog)...)

	// Flag the `microflow` authentication method with no microflow named. The grammar
	// makes the name optional, so this parses and executes into a service
	// Mendix refuses to build (CE0333).
	violations = append(violations, ValidateODataAuth(prog)...)

	// Flag two service shapes mxbuild rejects — a Path that breaks its
	// slash rules, and the PublishAssociations mode whose name invites
	// exactly the wrong value. A Path with no slash at all is the reason
	// this is worth a check: mxbuild throws out of its own validator with
	// no error code, so there is nothing to look up.
	violations = append(violations, ValidateODataServiceShape(prog)...)

	// Flag a published entity with no KEY (CE6585), or with a single KEY
	// attribute that has no unique validation rule on a persistent entity
	// (CE6624). Both were written and only failed the build
	// (mendixlabs/mxcli#1426). The second resolves the entity from the script,
	// then the project, and says nothing when it cannot.
	violations = append(violations, ValidateODataKeys(prog, projectPath)...)

	// Flag a page whose widgets point at a page created further down the same
	// script. `exec` resolves page references in statement order and is not
	// transactional, so this fails after earlier statements are already
	// written. --references catches it too, but the ordering needs no project
	// when the target is created by a plain CREATE (#9).
	violations = append(violations, ValidateScriptPageOrder(prog)...)

	// Flag the same ordering mistake for the other reference kinds the executor
	// resolves at write time — a flow's parameter and return types, an entity
	// attribute's enumeration, an association's endpoints, a CALL, and a GRANT.
	// `exec` already produces the diagnosis once a statement has failed; this
	// says it before the first write (#955).
	violations = append(violations, ValidateScriptDefinitionOrder(prog)...)

	// Flag a document-access GRANT naming a role from another module — Mendix
	// rejects it with CE0148. Needs no project, so it runs here rather than
	// under --references, where it would only fire with -p (#836).
	violations = append(violations, ValidateGrantRoles(prog)...)

	// MDL-GRANT04: the same mistake in a widget's `Visible: roles (…)` — a role of
	// another module than the document's is CE0149. Also needs no project.
	violations = append(violations, ValidateVisibleRolesModule(prog)...)

	// MDL-GRANT03: a role given a constrained and an unconstrained rule on one
	// entity in this script — rules add up, so the constraint limits nothing
	// (ako/mxcli#2320). The overlap with the project's rules is reported under
	// --references (CheckAccessRuleOverlap).
	violations = append(violations, ValidateAccessRuleOverlap(prog)...)

	// Warn on an AI model or knowledge base Provider no Studio Pro document has
	// been seen to hold. mxbuild never reads it, so a typo builds and only
	// shows in Studio Pro (ako/mxcli#2023).
	violations = append(violations, ValidateAgentProviders(prog)...)
	violations = append(violations, ValidateAgentUsageTypes(prog)...)
	// MDL-AGENT02 depends on the project's Agent Editor version; without a
	// project it judges as the current releases (ako/mxcli#2294).
	violations = append(violations, ValidateAgentSelectedModel(prog, func() string {
		if b := project(); b != nil {
			return agentEditorCommonsVersion(b)
		}
		return ""
	})...)
	violations = append(violations, ValidateConsumedMCPEndpoint(prog)...)
	// An agent value longer than the Agent Commons attribute it is copied
	// into fails the startup import and leaves the old agent in use (#2211).
	violations = append(violations, ValidateAgentCommonsLengths(prog)...)

	// Flag an after-startup microflow that does not return Boolean (CE0142).
	// The reference RESOLVES — the name exists — so #274's existence check has
	// nothing to say; the constraint is on the thing the setting names. When the
	// script creates the microflow itself, which is the usual shape, the answer
	// is in the script and needs no project (CapTrackV2 FINDINGS §6).
	violations = append(violations, ValidateAfterStartupReturnType(prog)...)

	// Flag `CALL MICROFLOW … IN QUEUE …` on a microflow that returns a value —
	// Mendix requires a background microflow to return nothing (CE7033). Same
	// shape as the after-startup check: the call resolves, and the constraint is
	// on the flow it names (mendixlabs/mxcli#1064).
	violations = append(violations, ValidateQueuedCallReturnType(prog)...)

	// Flag an export mapping value whose member is a nested path — an export has
	// to produce the intermediate node, so Mendix rejects it with CE5015. The
	// answer is in the statement, so it runs here rather than under --references
	// (#927).
	violations = append(violations, ValidateExportMappingMembers(prog)...)

	// Flag a CREATE whose target name has no module. `exec` refuses it and
	// `check` passed it, so a script stopped partway through with the earlier
	// statements already applied (mendixlabs/mxcli#1050).
	violations = append(violations, ValidateCreateIsQualified(prog)...)

	// Flag `RETURNS void AS $x`. The alias names the returned variable, so
	// pairing it with void is a contradiction — and mxcli believed the alias,
	// writing `return $x` into a flow with no such variable (CE0109,
	// mendixlabs/mxcli#1041).
	violations = append(violations, ValidateVoidReturnAlias(prog)...)

	// Flag a CUSTOM NAME MAP entry that matches nothing in the snippet. Silence
	// there made a typo indistinguishable from not writing the entry, which is
	// how #272's missing `item of` stayed hidden (ako/mxcli#272).
	violations = append(violations, ValidateJsonStructureNames(prog)...)

	// Flag an import mapping element that searches for an object without a key
	// (CE0250), or over an entity that is not persistable (CE0251). The key half
	// is decidable from the statement and runs with or without a project; the
	// persistability half needs the domain model and skips itself without one
	// (ako/mxcli#253).
	violations = append(violations, ValidateImportMappingFind(prog, projectPath)...)

	// Flag `first` or `offset` on an import whose mapping is object-rooted: the
	// first throws at runtime past three green gates, the second is CE6100. The
	// mapping's shape comes from the script, or the project when given
	// (ako/mxcli#570).
	violations = append(violations, ValidateImportMappingRange(prog, projectPath)...)
	// A REST call declared to return a list from a mapping that returns one object (CE0243).
	violations = append(violations, ValidateRestMappingResult(prog, projectPath)...)
	// A custom object handler naming a parameter its microflow does not declare (CE1613).
	violations = append(violations, ValidateMappingHandlerParams(prog, project)...)
	// A custom handler feeding a JSON member to a microflow parameter of another type (CE0282).
	violations = append(violations, ValidateMappingHandlerTypes(prog, project)...)
	// A `split type` without its subject's own entity, with a duplicate, or with an entity that is not a specialization (CE0090/CE0771/CE0774).
	violations = append(violations, ValidateInheritanceSplits(prog, project)...)
	// `show page` passing a value the page parameter cannot take (CE0117).
	violations = append(violations, ValidateShowPageArgumentTypes(prog, project)...)
	// A data source or text-template parameter naming a parameter it cannot take (MDL-PAGE22).
	violations = append(violations, ValidatePageParameterBindings(prog)...)
	// `create object … then show page` to a page that cannot take the new object (CE7410/CE7411/CE1620).
	violations = append(violations, ValidateCreateObjectShowPage(prog, project)...)
	// A decision calling a rule with arguments that do not match its parameters (CE0117/CE0115/CE1613).
	violations = append(violations, ValidateRuleCalls(prog, project)...)
	// A range validation rule whose bound the attribute's type cannot hold (CE7247).
	violations = append(violations, ValidateValidationRuleBounds(prog, project)...)
	// Gaps the check-gap parity sweep found: a constant default that does not parse
	// (CE0047), an index on an unlimited String, HashedString or Binary attribute
	// (CE0085/CE0084), a change or create that sets an AutoNumber (CE0852), and a
	// document named with a reserved word (CE7247).
	violations = append(violations, ValidateConstantDefaults(prog)...)
	violations = append(violations, ValidateIndexAttributeTypes(prog, project)...)
	violations = append(violations, ValidateEntityIndexes(prog, project)...)
	violations = append(violations, ValidateAutoNumberAssignments(prog, project)...)
	violations = append(violations, ValidateReservedDocumentNames(prog)...)
	// A page URL that is duplicated or starts with a slash (CE5600/CE0899), and
	// a home page that takes a parameter (CE0529).
	violations = append(violations, ValidatePageURLs(prog, project)...)
	violations = append(violations, ValidateHomePageParameters(prog, project)...)
	// An entity event handler whose microflow has the wrong parameter or return
	// type (CE7247), and an attribute default the build rejects (CE7247/CE1613).
	violations = append(violations, ValidateEntityEventHandlerSignatures(prog, project)...)
	violations = append(violations, ValidateAttributeDefaults(prog, project)...)
	// A scheduled event whose microflow takes a parameter (CE7247), and a
	// constant of type Binary (CE0046).
	violations = append(violations, ValidateScheduledEventMicroflows(prog, project)...)
	violations = append(violations, ValidateConstantTypes(prog)...)
	// `modify attribute` on an external entity away from the type the service publishes (CE6616/CE6621).
	violations = append(violations, ValidateExternalModifyAttribute(prog, project)...)
	// `call external action` naming an action the consumed service's contract does not have (CE7251).
	violations = append(violations, ValidateExternalActionNames(prog, project)...)
	// A published OData service that exposes a Binary attribute (CE5013).
	violations = append(violations, ValidatePublishedBinary(prog, project)...)

	// Flag a REST client operation whose Body/Response mapping clause has no
	// `{ ... }` body — Mendix cannot reference a mapping document from an
	// operation, so the mapping would be dropped in silence (#843).
	violations = append(violations, ValidateRestClientMappings(prog)...)
	violations = append(violations, ValidateRestClientShape(prog)...)

	// Flag a published REST operation whose commit option is not one Mendix
	// has; it used to parse and be thrown away (ako/mxcli#571).
	violations = append(violations, ValidatePublishedRestCommit(prog)...)

	// Flag a scheduled event whose Repeat and fields disagree (a Multiplier on
	// a Daily repeat, an HourOfDay of 99). Decidable from the statement, so it
	// runs here rather than at exec, where the script would already have
	// passed check.
	violations = append(violations, ValidateScheduledEvents(prog)...)

	// Flag an annotation written before a CREATE that the document does not
	// read — a typo, or one on the wrong document kind. The grammar accepts an
	// annotation on every create statement while only six read one, so these
	// parsed and did nothing (MDL059, the same rule statements already have).
	violations = append(violations, ValidateDocumentAnnotations(prog)...)

	// Flag a doc comment before a statement that cannot store documentation
	// (a drop, grant, set, …): it parses and is silently lost (MDL089,
	// ako/mxcli#877).
	violations = append(violations, ValidateDetachedDocComments(prog)...)
	// A `\n` in a string under mdl 1 is a backslash and an n, not a line
	// break (MDL147, mendixlabs/mxcli#1691).
	violations = append(violations, ValidateLiteralEscapes(prog)...)

	// Warn on every deprecated spelling (MDL-DEPRnnn): an alias left over from
	// consolidating MDL onto one canonical form (ADR-0010/0011). The registry
	// is mdl/deprecation.
	violations = append(violations, ValidateDeprecations(prog)...)

	// The `mdl <n>;` header: every construct kept at an older meaning warns
	// (ADR-0011).
	violations = append(violations, ValidateLanguageVersion(prog)...)

	return violations
}
