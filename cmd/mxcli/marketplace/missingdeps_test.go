// SPDX-License-Identifier: Apache-2.0

package marketplace

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A module installed from the marketplace keeps its references to other
// modules by name. Neither the marketplace API nor the package declares those
// dependencies (measured on Conversational UI 7.5.0 and PgVector Knowledge Base
// 7.1.0: package.xml and manifest.json list files only), so install has to read
// them from the model. ako/mxcli#1409 (upstream mendixlabs/mxcli#1527).
func TestScanDependencies_ReportsAbsentModulesAndWidgets(t *testing.T) {
	docs := []bson.D{
		{
			{Key: "$Type", Value: "Microflows$Microflow"},
			{Key: "Name", Value: "ACT_Query"},
			{Key: "ObjectCollection", Value: bson.D{{Key: "Objects", Value: bson.A{
				int32(3),
				bson.D{
					{Key: "$Type", Value: "Microflows$ActionActivity"},
					{Key: "Action", Value: bson.D{
						{Key: "$Type", Value: "Microflows$JavaActionCallAction"},
						{Key: "JavaAction", Value: "DatabaseConnector.ExecuteQuery"},
					}},
				},
				bson.D{
					{Key: "$Type", Value: "Microflows$ActionActivity"},
					{Key: "Action", Value: bson.D{
						{Key: "$Type", Value: "Microflows$MicroflowCallAction"},
						// Present in the project: not a missing dependency.
						{Key: "Microflow", Value: "GenAICommons.Request_Create"},
					}},
				},
				bson.D{
					{Key: "$Type", Value: "Microflows$ActionActivity"},
					{Key: "Action", Value: bson.D{
						{Key: "$Type", Value: "Microflows$JavaActionCallAction"},
						{Key: "JavaAction", Value: "DatabaseConnector.ExecuteStatement"},
					}},
				},
			}}}},
		},
		{
			{Key: "$Type", Value: "Forms$Page"},
			{Key: "Name", Value: "ChatPage"},
			{Key: "FormCall", Value: bson.D{{Key: "Form", Value: "Atlas_Core.Atlas_Default"}}},
			{Key: "Widgets", Value: bson.A{
				int32(2),
				bson.D{
					{Key: "$Type", Value: "CustomWidgets$CustomWidget"},
					{Key: "Type", Value: bson.D{
						{Key: "$Type", Value: "CustomWidgets$CustomWidgetType"},
						{Key: "WidgetId", Value: "com.mendix.widget.web.markdownviewer.MarkdownViewer"},
					}},
				},
				bson.D{
					{Key: "$Type", Value: "CustomWidgets$CustomWidget"},
					{Key: "Type", Value: bson.D{
						{Key: "$Type", Value: "CustomWidgets$CustomWidgetType"},
						// Shipped in widgets/: not missing.
						{Key: "WidgetId", Value: "com.mendix.widget.web.datagrid.Datagrid"},
					}},
				},
				// Not references: an expression, a caption, a version, the
				// module's own names, and System.
				bson.D{{Key: "Expression", Value: "DatabaseConnector.Query + 'x'"}},
				bson.D{{Key: "Text", Value: "Version 7.5.0"}},
				bson.D{{Key: "Value", Value: "7.5.0"}},
				bson.D{{Key: "Entity", Value: "ConversationalUI.ChatContext"}},
				bson.D{{Key: "Entity", Value: "System.User"}},
				// A member counts as its document.
				bson.D{{Key: "Parameter", Value: "DatabaseConnector.ExecuteQuery.jdbcUrl"}},
				bson.D{{Key: "Placeholder", Value: "Atlas_Core.Atlas_Default.Main"}},
			}},
		},
	}

	present := map[string]bool{"ConversationalUI": true, "GenAICommons": true}
	haveWidget := func(id string) bool { return id == "com.mendix.widget.web.datagrid.Datagrid" }

	got := scanDependencies(docs, "ConversationalUI", present, haveWidget)

	wantModules := []MissingModule{
		{Name: "Atlas_Core", Count: 1, Examples: []string{"Atlas_Core.Atlas_Default"}},
		{Name: "DatabaseConnector", Count: 2, Examples: []string{"DatabaseConnector.ExecuteQuery", "DatabaseConnector.ExecuteStatement"}},
	}
	if !reflect.DeepEqual(got.Modules, wantModules) {
		t.Errorf("modules:\n got %+v\nwant %+v", got.Modules, wantModules)
	}
	wantWidgets := []string{"com.mendix.widget.web.markdownviewer.MarkdownViewer"}
	if !reflect.DeepEqual(got.Widgets, wantWidgets) {
		t.Errorf("widgets: got %v, want %v", got.Widgets, wantWidgets)
	}
}

func TestScanDependencies_NothingMissing(t *testing.T) {
	docs := []bson.D{{
		{Key: "$Type", Value: "Forms$Page"},
		{Key: "FormCall", Value: bson.D{{Key: "Form", Value: "Atlas_Core.Atlas_Default"}}},
	}}
	got := scanDependencies(docs, "M", map[string]bool{"M": true, "Atlas_Core": true}, func(string) bool { return true })
	if !got.Empty() {
		t.Errorf("want nothing missing, got %+v", got)
	}
}

// Examples are capped so a module with hundreds of calls into one absent
// module does not flood the install output.
func TestScanDependencies_CapsExamples(t *testing.T) {
	var objs bson.A
	for _, n := range []string{"A", "B", "C", "D", "E"} {
		objs = append(objs, bson.D{{Key: "Microflow", Value: "Other." + n}})
	}
	got := scanDependencies([]bson.D{{{Key: "Objects", Value: objs}}}, "M", map[string]bool{"M": true}, nil)
	if len(got.Modules) != 1 || got.Modules[0].Count != 5 || len(got.Modules[0].Examples) != maxDependencyExamples {
		t.Errorf("got %+v", got.Modules)
	}
}
