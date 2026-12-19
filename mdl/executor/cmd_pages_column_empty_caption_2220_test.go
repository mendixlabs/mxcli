// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3191 (upstream mendixlabs/mxcli#2220): `Caption: ”` on a Data grid
// 2 column WITH an attribute — an icon or action column with no header — was
// stored as the attribute's name, as if Caption had been left out (#2066). An
// `alter page … replace` gave a pencil column the header "Name", visible only
// in the running app. Both writers (create page's widget engine and alter
// page's column builder) and describe are covered here.
func TestDataGridColumn_StatedEmptyCaptionWithAttribute_2220(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	if err := afRun(t, exec, `create page MyFirstModule.EmptyCap2220 (Title: 'Accounts', Layout: Atlas_Core.Atlas_Default) {
  datagrid dgAccounts (DataSource: database from Administration.Account) {
    column (Attribute: FullName)
    column (Attribute: Name, Caption: '')
  }
};`); err != nil {
		t.Fatalf("create page: %v", err)
	}
	described := describeOn(t, exec, out, "MyFirstModule.EmptyCap2220")
	if !strings.Contains(described, "column (Attribute: Name, Caption: '')") {
		t.Errorf("create page: the stated empty caption did not survive:\n%s", described)
	}
	// Control: the column with no Caption still takes its attribute's name.
	if !strings.Contains(described, "column (Attribute: FullName, Caption: 'FullName')") {
		t.Errorf("control: a column with no Caption lost its fallback header:\n%s", described)
	}

	// The ALTER path builds columns through a second writer.
	if err := afRun(t, exec, `alter page MyFirstModule.EmptyCap2220 {
  insert after dgAccounts column(Name) { column (Attribute: Email, Caption: '') }
};`); err != nil {
		t.Fatalf("alter page: %v", err)
	}
	described = describeOn(t, exec, out, "MyFirstModule.EmptyCap2220")
	if !strings.Contains(described, "column (Attribute: Email, Caption: '')") {
		t.Errorf("alter page insert: the stated empty caption did not survive:\n%s", described)
	}

	// Re-executing the description must be a no-op: the empty header reads
	// back as `Caption: ''`, not as an absent one that would refill the name.
	out.Reset()
	if err := afRun(t, exec, strings.Replace(described, "create page", "create or modify page", 1)); err != nil {
		t.Fatalf("re-exec describe output: %v\n%s", err, described)
	}
	if !strings.Contains(out.String(), "Unchanged") {
		t.Errorf("re-executing the description changed the page: %s", out.String())
	}
}
