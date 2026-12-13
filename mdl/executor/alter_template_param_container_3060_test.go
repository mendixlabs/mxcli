// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3060 (mendixlabs/mxcli#2131): on a text inside a gallery inside a
// data view, `alter page … set (ContentParams: ({1} = $dvProject.Title))`
// dropped `$dvProject` and bound Title on the gallery's entity — check passed,
// mx check reported CE1613. CREATE PAGE knew the containers it built inside
// of; an ALTER did not. It now asks the stored document, and refuses a
// `$name.Attr` whose name is no parameter and no data container around the
// widget instead of binding on the nearest entity.
package executor

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const page3060 = `mdl 1;
create persistent entity MyFirstModule.Project3060 (Title: String(100));
create persistent entity MyFirstModule.Task3060 (Name: String(100));
create association MyFirstModule.Task3060_Project3060 from MyFirstModule.Task3060 to MyFirstModule.Project3060 type Reference;
create page MyFirstModule.ProjectPage3060 (Title: 'Project', Layout: Atlas_Core.Atlas_Default, Params: ($Project: MyFirstModule.Project3060)) {
  dataview dvProject (DataSource: $Project) {
    dynamictext txtTitle (Content: 'Project {1}', ContentParams: ({1} = Title))
    gallery galTasks (DataSource: $currentObject/MyFirstModule.Task3060_Project3060) {
      dynamictext txtTask (Content: 'Task {1}', ContentParams: ({1} = Name))
    }
  }
};`

// storedTextParam returns the stored AttributeRef.Attribute and the
// SourceVariable's Widget and PageParameter of the text's first parameter.
func storedTextParam(t *testing.T, exec *Executor, text string) (attr, widget, param string) {
	t.Helper()
	_, raw := pageUnitByName(t, exec, "ProjectPage3060")
	var d bson.D
	if err := bson.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	found := false
	walkStoredDocs(d, func(x bson.D) {
		if found || afGet(x, "Name") != text {
			return
		}
		walkStoredDocs(x, func(p bson.D) {
			if found || afGet(p, "$Type") != "Forms$ClientTemplateParameter" {
				return
			}
			found = true
			if ar, ok := afGet(p, "AttributeRef").(bson.D); ok {
				attr, _ = afGet(ar, "Attribute").(string)
			}
			if sv, ok := afGet(p, "SourceVariable").(bson.D); ok {
				widget, _ = afGet(sv, "Widget").(string)
				param, _ = afGet(sv, "PageParameter").(string)
			}
		})
	})
	if !found {
		t.Fatalf("no template parameter on %s", text)
	}
	return attr, widget, param
}

func TestAlterTemplateParamReadsThroughEnclosingContainer(t *testing.T) {
	for _, tc := range []struct{ name, stmt, text string }{
		{"set", "set (ContentParams: ({1} = $dvProject.Title)) on txtTask;", "txtTask"},
		{"replace", "replace txtTask with { dynamictext txtTask (Content: 'Task {1}', ContentParams: ({1} = $dvProject.Title)) };", "txtTask"},
		{"insert", "insert after txtTask { dynamictext txtTask2 (Content: 'Of {1}', ContentParams: ({1} = $dvProject.Title)) };", "txtTask2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, out := openPedAppWithWidgets(t)
			if err := agreeExec(t, exec, page3060); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			out.Reset()
			if err := agreeExec(t, exec, "mdl 1;\nalter page MyFirstModule.ProjectPage3060 {\n  "+tc.stmt+"\n};"); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			attr, widget, param := storedTextParam(t, exec, tc.text)
			if attr != "MyFirstModule.Project3060.Title" || widget != "dvProject" || param != "Project" {
				t.Errorf("stored Attribute %q, SourceVariable {Widget %q, PageParameter %q}; want MyFirstModule.Project3060.Title, dvProject, Project",
					attr, widget, param)
			}
			if d := describeOut(t, exec, "describe page MyFirstModule.ProjectPage3060;"); !strings.Contains(d, "({1} = $dvProject.Title)") {
				t.Errorf("describe does not print the binding through dvProject:\n%s", d)
			}
		})
	}
}

func TestAlterTemplateParamUnknownSourceRefused(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	dir := filepath.Dir(exec.newExecContext(context.Background()).Backend.Path())
	if err := agreeExec(t, exec, page3060); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	// txtTitle is not inside galTasks: $galTasks names no container around it.
	assertAgree(t, exec, dir, "mdl 1;\nalter page MyFirstModule.ProjectPage3060 {\n  set (ContentParams: ({1} = $galTasks.Name)) on txtTitle;\n};", "$galTasks")
	// The control: a container that does enclose it.
	assertAgree(t, exec, dir, "mdl 1;\nalter page MyFirstModule.ProjectPage3060 {\n  set (ContentParams: ({1} = $galTasks.Name)) on txtTask;\n};", "")
}
