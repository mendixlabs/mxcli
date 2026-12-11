// SPDX-License-Identifier: Apache-2.0

package settingsoverlay

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
)

// TestServerConfiguration_WritesCustomSettings: a configuration's custom runtime
// settings (Settings$CustomSetting) were read by nobody and written by nobody, so
// Kafka.BootstrapServers for entity CDC could only be set in Studio Pro
// (ako/mxcli#2947). The overlay now writes the modelled list: a stored setting
// keeps its $ID and any key mxcli does not model, a new one gets the shape
// Studio Pro writes, and one no longer modelled is removed.
func TestServerConfiguration_WritesCustomSettings(t *testing.T) {
	raw := map[string]any{
		"$ID":  "cfg-id",
		"Name": "Default",
		"CustomSettings": bson.A{
			int32(3),
			bson.M{"$ID": "kept-id", "$Type": "Settings$CustomSetting", "Name": "Kafka.BootstrapServers", "Value": "old:9092", "Future": "x"},
			bson.M{"$ID": "gone-id", "$Type": "Settings$CustomSetting", "Name": "Dropped.Setting", "Value": "1"},
		},
	}
	cfg := &model.ServerConfiguration{
		Name: "Default",
		CustomSettings: []*model.CustomSetting{
			{Name: "Kafka.BootstrapServers", Value: "localhost:9092"},
			{Name: "Kafka.SecurityProtocol", Value: "PLAINTEXT"},
		},
	}
	out := ServerConfiguration(cfg, raw, nil)

	arr, _ := out["CustomSettings"].(bson.A)
	if len(arr) == 0 || arr[0] != int32(3) {
		t.Fatalf("list marker not preserved: %#v", out["CustomSettings"])
	}
	got := ArrayElements(out["CustomSettings"])
	if len(got) != 2 {
		t.Fatalf("got %d custom settings, want 2: %#v", len(got), got)
	}
	kept := got[0]
	if kept["$ID"] != "kept-id" || kept["Value"] != "localhost:9092" || kept["Future"] != "x" {
		t.Errorf("existing setting not overlaid in place: %#v", kept)
	}
	added := got[1]
	if added["$Type"] != "Settings$CustomSetting" || added["Name"] != "Kafka.SecurityProtocol" || added["Value"] != "PLAINTEXT" {
		t.Errorf("new setting has the wrong shape: %#v", added)
	}
	if _, ok := added["$ID"].(bson.Binary); !ok {
		t.Errorf("new setting has no binary $ID: %#v", added["$ID"])
	}
}

// TestServerConfiguration_NoCustomSettingsKeyStaysAbsent: a stored configuration
// without the list must not gain one just because the overlay ran — never invent
// a property the stored shape does not have.
func TestServerConfiguration_NoCustomSettingsKeyStaysAbsent(t *testing.T) {
	out := ServerConfiguration(&model.ServerConfiguration{Name: "Default"}, map[string]any{"Name": "Default"}, nil)
	if v, has := out["CustomSettings"]; has {
		t.Errorf("CustomSettings invented: %#v", v)
	}
}

// TestServerConfiguration_CustomSettingsNilKeepsStored: nil is "not modelled".
// A configuration built without reading its custom settings must not wipe the
// ones Studio Pro stored; only an explicit (possibly empty) list replaces them.
func TestServerConfiguration_CustomSettingsNilKeepsStored(t *testing.T) {
	stored := func() map[string]any {
		return map[string]any{"Name": "Default", "CustomSettings": bson.A{
			int32(3), bson.M{"$ID": "id", "$Type": "Settings$CustomSetting", "Name": "EventBroker.Space", "Value": "space1"},
		}}
	}
	kept := ServerConfiguration(&model.ServerConfiguration{Name: "Default"}, stored(), nil)
	if got := ArrayElements(kept["CustomSettings"]); len(got) != 1 || got[0]["Name"] != "EventBroker.Space" {
		t.Errorf("nil CustomSettings wiped the stored list: %#v", kept["CustomSettings"])
	}
	cleared := ServerConfiguration(&model.ServerConfiguration{Name: "Default", CustomSettings: []*model.CustomSetting{}}, stored(), nil)
	if got := ArrayElements(cleared["CustomSettings"]); len(got) != 0 {
		t.Errorf("an empty list did not clear the stored settings: %#v", cleared["CustomSettings"])
	}
}
