// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"reflect"
	"sort"

	"github.com/antlr4-go/antlr/v4"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// A raw parser error that no specific hint explains ends in a pointer to
// `mxcli syntax`. It used to be the same everywhere — "see: mxcli syntax
// <topic>, e.g. entity | microflow | page" — so the reader still had to work
// out which topic the failing statement was (ako/mxcli#3367). The parser knows:
// the rule it was in when it failed sits on its context stack, and the
// innermost statement there names the topic.

// statementTopics maps a parser rule to the `mxcli syntax` topic of the
// statement it parses. The innermost match wins, so a retrieve inside a
// microflow names `microflow.retrieve`, and anything else in that microflow
// names `microflow`. TestSyntaxHintTopicsResolve (cmd/mxcli/syntax) holds every
// value to a real topic.
var statementTopics = map[reflect.Type]string{
	// Domain model
	ctxType[parser.CreateEntityStatementContext]():      "domain-model.entity.create",
	ctxType[parser.CreateAssociationStatementContext](): "domain-model.association.create",
	ctxType[parser.CreateEnumerationStatementContext](): "domain-model.enumeration.create",
	ctxType[parser.CreateConstantStatementContext]():    "domain-model.constant.create",
	ctxType[parser.CreateIndexStatementContext]():       "domain-model.entity",

	// Microflows, nanoflows, rules, tests
	ctxType[parser.CreateMicroflowStatementContext](): "microflow.create",
	ctxType[parser.CreateNanoflowStatementContext]():  "microflow.nanoflow",
	ctxType[parser.CreateRuleStatementContext]():      "microflow.rule",
	ctxType[parser.CreateTestflowStatementContext]():  "microflow.testflow",

	// Microflow activities
	ctxType[parser.DeclareStatementContext]():        "microflow.variables",
	ctxType[parser.SetStatementContext]():            "microflow.variables",
	ctxType[parser.RetrieveStatementContext]():       "microflow.retrieve",
	ctxType[parser.IfStatementContext]():             "microflow.control-flow",
	ctxType[parser.LoopStatementContext]():           "microflow.control-flow",
	ctxType[parser.WhileStatementContext]():          "microflow.control-flow",
	ctxType[parser.CaseStatementContext]():           "microflow.splits",
	ctxType[parser.ListOperationStatementContext]():  "microflow.list-operations",
	ctxType[parser.AggregateListStatementContext]():  "microflow.list-operations",
	ctxType[parser.CreateListStatementContext]():     "microflow.list-operations",
	ctxType[parser.AddToListStatementContext]():      "microflow.list-operations",
	ctxType[parser.RemoveFromListStatementContext](): "microflow.list-operations",
	ctxType[parser.CreateObjectStatementContext]():   "microflow.object-operations",
	ctxType[parser.ChangeObjectStatementContext]():   "microflow.object-operations",
	ctxType[parser.CommitStatementContext]():         "microflow.object-operations",
	ctxType[parser.DeleteObjectStatementContext]():   "microflow.object-operations",
	ctxType[parser.CallMicroflowStatementContext]():  "microflow.call",
	ctxType[parser.CallNanoflowStatementContext]():   "microflow.call",
	ctxType[parser.CallJavaActionStatementContext](): "microflow.call",
	ctxType[parser.ShowPageStatementContext]():       "microflow.show-page",
	ctxType[parser.LogStatementContext]():            "microflow.logging",
	ctxType[parser.SendEmailStatementContext]():      "microflow.send-email",
	ctxType[parser.RestCallStatementContext]():       "rest.call",

	// Pages and their building blocks
	ctxType[parser.CreatePageStatementContext]():          "page.create",
	ctxType[parser.CreateSnippetStatementContext]():       "snippet.create",
	ctxType[parser.CreateLayoutStatementContext]():        "layout",
	ctxType[parser.CreateBuildingBlockStatementContext](): "buildingblock.create",
	ctxType[parser.CreatePageTemplateStatementContext]():  "pagetemplate.create",

	// Security
	ctxType[parser.CreateModuleRoleStatementContext]():           "security.module-role",
	ctxType[parser.CreateUserRoleStatementContext]():             "security.user-role",
	ctxType[parser.CreateDemoUserStatementContext]():             "security.demo-user",
	ctxType[parser.GrantEntityAccessStatementContext]():          "security.entity-access",
	ctxType[parser.RevokeEntityAccessStatementContext]():         "security.entity-access",
	ctxType[parser.GrantMicroflowAccessStatementContext]():       "security.microflow-access",
	ctxType[parser.RevokeMicroflowAccessStatementContext]():      "security.microflow-access",
	ctxType[parser.GrantNanoflowAccessStatementContext]():        "security.microflow-access",
	ctxType[parser.RevokeNanoflowAccessStatementContext]():       "security.microflow-access",
	ctxType[parser.GrantPageAccessStatementContext]():            "security.page-access",
	ctxType[parser.RevokePageAccessStatementContext]():           "security.page-access",
	ctxType[parser.AlterProjectSecurityStatementContext]():       "security.project-security",
	ctxType[parser.CreateNavigationStatementContext]():           "navigation.create",
	ctxType[parser.CreateMenuStatementContext]():                 "navigation.menu-document",
	ctxType[parser.CreateWorkflowStatementContext]():             "workflow.create",
	ctxType[parser.CreateJavaActionStatementContext]():           "java-action.create",
	ctxType[parser.CreateRestClientStatementContext]():           "rest.consumed",
	ctxType[parser.CreatePublishedRestServiceStatementContext](): "rest.published",
	ctxType[parser.CreateODataClientStatementContext]():          "odata.consume",
	ctxType[parser.CreateODataServiceStatementContext]():         "odata.publish",
	ctxType[parser.CreateScheduledEventStatementContext]():       "scheduled-event",
	ctxType[parser.CreateImportMappingStatementContext]():        "import-mapping",
	ctxType[parser.CreateExportMappingStatementContext]():        "export-mapping",
	ctxType[parser.CreateJsonStructureStatementContext]():        "json-structure",
}

// ctxType is the reflect type of a parser rule context, so the table above is
// keyed by types the compiler checks rather than by names.
func ctxType[T any]() reflect.Type { return reflect.TypeOf((*T)(nil)) }

// statementTopic is the `mxcli syntax` topic of the innermost statement the
// parser was in when it reported an error, or "" when it was in none the table
// knows (a misspelled verb fails before any statement rule is entered).
func statementTopic(rec antlr.Recognizer) string {
	p, ok := rec.(antlr.Parser)
	if !ok {
		return ""
	}
	for ctx := antlr.Tree(p.GetParserRuleContext()); ctx != nil; ctx = ctx.GetParent() {
		if topic, ok := statementTopics[reflect.TypeOf(ctx)]; ok {
			return topic
		}
	}
	return ""
}

// SyntaxHintTopics lists every topic a parser error can point at, for the test
// that holds them to the syntax registry.
func SyntaxHintTopics() []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range statementTopics {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// genericSyntaxHint ends a parser error no specific hint explains. With the
// failing statement's topic it names that page; without, it names the cheat
// sheet, which shows every common statement at once.
func genericSyntaxHint(topic string) string {
	if topic != "" {
		return "  [see: mxcli syntax " + topic + "]"
	}
	return "  [see: mxcli syntax cheatsheet, or mxcli syntax <topic>, e.g. entity | microflow | page]"
}
