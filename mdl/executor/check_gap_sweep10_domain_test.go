// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 10, f211-f214: each passed check -p, and MxBuild rejected
// the project. Every case below, reported and control, was measured on
// MxBuild 11.18.0, one project per case; f211-f214 also on 11.16.1.

const d10Head = `mdl 1;
create module D10;
create persistent entity D10.Item ( Name: String(100) );
`

func TestSweep10DomainGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"index on a non-persistent entity", "create non-persistent entity D10.Y ( V: Integer ) index (V);", "MDL138"},
		{"index added to a non-persistent entity", "create non-persistent entity D10.Y ( V: Integer );\nalter entity D10.Y add index (V);", "MDL138"},
		{"index on a specialization of a non-persistent entity", "create non-persistent entity D10.NP ( V: Integer );\ncreate entity D10.Y extends D10.NP ( W: Integer ) index (W);", "MDL138"},
		{"index on a non-persistent project entity", "alter entity Administration.AccountPasswordData add index (NewPassword);", "MDL138"},
		{"index listing an attribute twice", "create persistent entity D10.Y ( V: Integer ) index (V, V);", "MDL139"},
		{"index added listing an attribute twice", "create persistent entity D10.Y ( V: Integer, W: Integer );\nalter entity D10.Y add index (W, W);", "MDL139"},
		{"view entity from an unknown entity in a script module", "create view entity D10.V ( N: String(100) ) as ( select i.Name as N from D10.Nope as i );", "Cannot resolve object name 'D10.Nope'"},
		{"view entity joining an unknown entity", "create view entity D10.V ( N: String(100) ) as ( select i.Name as N from D10.Item as i join D10.Nope as n on n.ID = i.ID );", "Cannot resolve object name 'D10.Nope'"},
		{"autonumber default text", "create persistent entity D10.Y ( V: AutoNumber default 'x' );", "Value must be a whole number."},
		{"autonumber default fraction", "create persistent entity D10.Y ( V: AutoNumber default 1.5 );", "Value must be a whole number."},
		{"autonumber default zero", "create persistent entity D10.Y ( V: AutoNumber default 0 );", "Value must be 1 or higher."},
		{"autonumber default negative", "create persistent entity D10.Y ( V: AutoNumber default -1 );", "Value must be 1 or higher."},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, d10Head+c.src+"\n"); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"index on a persistent entity", "create persistent entity D10.Y ( V: Integer ) index (V);"},
		{"index with one attribute in both directions", "create persistent entity D10.Y ( V: Integer ) index (V asc, V desc);"},
		{"two indexes sharing an attribute", "create persistent entity D10.Y ( V: Integer, W: Integer ) index (V) index (V, W);"},
		{"view entity over an entity the script declares", "create persistent entity D10.Y ( N: String(100) );\ncreate view entity D10.V ( N: String(100) ) as ( select y.N as N from D10.Y as y );"},
		{"autonumber default quoted whole number", "create persistent entity D10.Y ( V: AutoNumber default '5' );"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, d10Head+c.src+"\n"); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
