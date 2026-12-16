// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"
	"testing"
)

// TestTestAppWidgetProperties pins a pluggable widget's settings by their
// Mendix property key, a Data grid 2's columns as rows of widget_objects, and
// which column slot a widget sits in (ako/mxcli#2725, ako/mxcli#2633).
//
// The subject is TestApp's Studio Pro-authored Administration.Account_Overview.
// The expected values were read from the stored unit independently of this code:
// each property's TypePointer resolved to its PropertyKey through the widget's
// own Type.ObjectType.
func TestTestAppWidgetProperties(t *testing.T) {
	cat := testAppActivities(t)
	const grid = `w.Name = 'dataGrid21' AND w.ContainerQualifiedName = 'Administration.Account_Overview'`

	got := agentQueryRows(t, cat, `
		SELECT json_extract(Properties, '$.itemSelection'), json_extract(Properties, '$.itemSelectionMethod'),
		       json_extract(Properties, '$.itemSelectionMode'), json_extract(Properties, '$.pagination'),
		       json_extract(Properties, '$.pageSize')
		FROM widgets w WHERE `+grid)
	want := []string{"None|checkbox|clear|buttons|20"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("grid settings by key:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `
		SELECT o.Ordinal, o.ListKey, json_extract(o.Properties, '$.showContentAs'),
		       json_extract(o.Properties, '$.attribute'), json_extract(o.Properties, '$.hidable')
		FROM widget_objects o JOIN widgets w ON o.WidgetId = w.Id
		WHERE `+grid+` ORDER BY o.Ordinal`)
	want = []string{
		"0|columns|attribute|Administration.Account.FullName|yes",
		"1|columns|attribute|System.User.Name|yes",
		"2|columns|attribute|System.UserRole.Name|yes",
		"3|columns|dynamicText|System.User.LastLogin|yes",
		"4|columns|customContent|System.User.Active|yes",
		"5|columns|attribute|System.User.WebServiceUser|yes",
		"6|columns|attribute|Administration.Account.IsLocalUser|yes",
		"7|columns|customContent|Administration.Account.FullName|no",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("grid columns:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `
		SELECT o.Ordinal, c.Slot, c.Name, c.ParentWidgetId = w.Id
		FROM widgets c
		JOIN widget_objects o ON c.ObjectId = o.Id
		JOIN widgets w ON o.WidgetId = w.Id
		WHERE `+grid+` ORDER BY o.Ordinal, c.Slot, c.Name`)
	want = []string{
		"0|filter|textFilter1|1",
		"1|filter|textFilter2|1",
		"2|filter|drop_downFilter1|1",
		"3|filter|dateFilter1|1",
		"4|content|text2|1",
		"4|content|text3|1",
		"4|filter|drop_downFilter2|1",
		"5|filter|drop_downFilter3|1",
		"6|filter|drop_downFilter4|1",
		"7|content|actionButton3|1",
		"7|content|actionButton4|1",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("widgets by column slot:\n got %q\nwant %q", got, want)
	}

	// CONTROL: a widget outside any object list has no column and no slot, and
	// a built-in widget's Properties is an empty object — valid JSON, so a
	// json_extract over every widget does not fail on it.
	got = agentQueryRows(t, cat, `
		SELECT Name, ObjectId, Slot, Properties FROM widgets
		WHERE ContainerQualifiedName = 'Administration.Account_Overview' AND Name IN ('dataGrid21', 'label1')
		ORDER BY Name`)
	if n := agentQueryRows(t, cat, `SELECT count(*) FROM widgets WHERE json_extract(Properties, '$.pagination') = 'buttons'`); len(n) != 1 || n[0] == "0" {
		t.Errorf("json_extract over every widget: %q", n)
	}
	if len(got) != 2 || !strings.HasPrefix(got[0], "dataGrid21|||{") || got[1] != "label1|||{}" {
		t.Errorf("grid and label rows: %q", got)
	}
}
