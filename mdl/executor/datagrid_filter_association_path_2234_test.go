// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2234 (mendixlabs/mxcli#1847): a Data grid 2 filter widget given an
// attribute over an association — `textfilter tf (attrChoice: linked,
// Attributes: [Booking_Customer/Name])` — was stored as the one flat attribute
// name `Mod.Booking.Booking_Customer/Name` with no EntityRef. check and exec
// passed; mx check answered CE1613 "The selected attribute … no longer exists"
// for every filter type (text, number, date, drop-down) and every path length.
//
// Studio Pro stores a filter attribute over an association the way it stores a
// Data grid 2 column's: the FINAL attribute, with an IndirectEntityRef of one
// EntityRefStep per hop (PedApp Administration.Account_Overview). The filter's
// `attributes/attribute` and the drop-down filter's `attr` are linked to the
// grid's datasource (`../linkedDs` / `linkedDs`), so — as for a column — a
// reference set is a valid hop.
//
// The reporter's domain model, created in the Studio Pro-authored PedApp
// fixture: Booking -> Customer -> Region.
const filterPath2234 = `mdl 1;
create enumeration MyFirstModule.Tier (Gold 'Gold', Silver 'Silver');
create persistent entity MyFirstModule.Region (
  Name: String(100)
);
create persistent entity MyFirstModule.Customer (
  Name: String(100),
  Score: Integer,
  Since: DateTime,
  Level: Enumeration(MyFirstModule.Tier)
);
create persistent entity MyFirstModule.Booking (
  Code: String(20)
);
create association MyFirstModule.Booking_Customer from MyFirstModule.Booking to MyFirstModule.Customer;
create association MyFirstModule.Customer_Region from MyFirstModule.Customer to MyFirstModule.Region;
create page MyFirstModule.P2234 (title: 'P', layout: Atlas_Core.Atlas_Default) {
  datagrid grid1 (DataSource: database from MyFirstModule.Booking, columnsFilterable: no) {
    controlbar {
      textfilter tfCode (attrChoice: linked, Attributes: [MyFirstModule.Booking.Code])
      textfilter tfCustomerName (attrChoice: linked, Attributes: [Booking_Customer/Name])
      textfilter tfQualified (attrChoice: linked, Attributes: [MyFirstModule.Booking_Customer/Name])
      numberfilter nfCustomerScore (attrChoice: linked, Attributes: [Booking_Customer/Score])
      datefilter dfCustomerSince (attrChoice: linked, Attributes: [Booking_Customer/Since])
      dropdownfilter ddfCustomerLevel (attrChoice: linked, Attributes: [Booking_Customer/Level])
      textfilter tfRegionName (attrChoice: linked, Attributes: [Booking_Customer/Customer_Region/Name])
      textfilter tfSingular (Attribute: Booking_Customer/Name)
    }
    column (Attribute: Code, Caption: 'Code')
    column (Attribute: Booking_Customer/Name, Caption: 'Customer')
  }
};`

func TestDatagridFilterAssociationPath2234_StoredAsSteps(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	if err := afRun(t, exec, filterPath2234); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}
	got := storedAttributeRefs(t, exec, "MyFirstModule.P2234")
	const hop = "|MyFirstModule.Booking_Customer>MyFirstModule.Customer"
	for name, want := range map[string]string{
		// Control: an own-entity attribute stays a direct reference.
		"tfCode":           "MyFirstModule.Booking.Code",
		"tfCustomerName":   "MyFirstModule.Customer.Name" + hop,
		"tfQualified":      "MyFirstModule.Customer.Name" + hop,
		"nfCustomerScore":  "MyFirstModule.Customer.Score" + hop,
		"dfCustomerSince":  "MyFirstModule.Customer.Since" + hop,
		"ddfCustomerLevel": "MyFirstModule.Customer.Level" + hop,
		"tfRegionName":     "MyFirstModule.Region.Name" + hop + "|MyFirstModule.Customer_Region>MyFirstModule.Region",
		// The singular spelling feeds the same list (ako/mxcli#3192).
		"tfSingular": "MyFirstModule.Customer.Name" + hop,
	} {
		if got[name] != want {
			t.Errorf("%s AttributeRef = %q, want %q", name, got[name], want)
		}
	}
}

// describe reads each path back as it was written, so describe → exec keeps it.
func TestDatagridFilterAssociationPath2234_DescribeRoundTrips(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	if err := afRun(t, exec, filterPath2234); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}
	described := describeOn(t, exec, out, "MyFirstModule.P2234")
	for _, want := range []string{
		"textfilter tfCode (Attributes: [Code]",
		"textfilter tfCustomerName (Attributes: [Booking_Customer/Name]",
		"numberfilter nfCustomerScore (Attributes: [Booking_Customer/Score]",
		"datefilter dfCustomerSince (Attributes: [Booking_Customer/Since]",
		"dropdownfilter ddfCustomerLevel (Attributes: [Booking_Customer/Level]",
		"textfilter tfRegionName (Attributes: [Booking_Customer/Customer_Region/Name]",
	} {
		if !strings.Contains(described, want) {
			t.Errorf("missing %q:\n%s", want, described)
		}
	}
}

// A path that does not resolve is refused — by exec rather than written as a
// flat name CE1613 rejects, and by check, which must agree with exec.
func TestDatagridFilterAssociationPath2234_UnresolvedPathRefused(t *testing.T) {
	page := func(filter string) string {
		return `mdl 1;
create page Administration.P2234X (title: 'P', layout: Atlas_Core.Atlas_Default) {
  datagrid grid1 (DataSource: database from Administration.Account) {
    controlbar {
      ` + filter + `
    }
    column (Attribute: FullName, Caption: 'Name')
  }
};`
	}
	for name, filter := range map[string]string{
		"list":      "textfilter tfBad (attrChoice: linked, Attributes: [NoSuchAssoc/FullName])",
		"drop-down": "dropdownfilter ddfBad (attrChoice: linked, Attributes: [NoSuchAssoc/Active])",
	} {
		t.Run(name, func(t *testing.T) {
			execErr, checkErrs := pluggablePathRefusals(t, page(filter))
			if !strings.Contains(execErr, "does not resolve") {
				t.Errorf("exec: want a 'does not resolve' refusal, got %q", execErr)
			}
			if !strings.Contains(checkErrs, "does not resolve") {
				t.Errorf("check: want a 'does not resolve' refusal, got %q", checkErrs)
			}
		})
	}
	// Control: a resolving path (a reference set, as a column may follow)
	// passes both.
	execErr, checkErrs := pluggablePathRefusals(t, page("textfilter tfRole (attrChoice: linked, Attributes: [System.UserRoles/Name])"))
	if execErr != "" || checkErrs != "" {
		t.Errorf("a resolving filter path was refused:\nexec: %s\ncheck: %s", execErr, checkErrs)
	}
}
