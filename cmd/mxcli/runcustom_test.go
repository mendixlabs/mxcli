// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
)

func customSettingsProject() *model.ProjectSettings {
	return &model.ProjectSettings{Configuration: &model.ConfigurationSettings{
		Configurations: []*model.ServerConfiguration{{
			Name: "Default",
			CustomSettings: []*model.CustomSetting{
				{Name: "Kafka.BootstrapServers", Value: "127.0.0.1:9092"},
				{Name: "EventBroker.Space", Value: "space1"},
				{Name: "Some.Port", Value: "8080"},
			},
		}},
	}}
}

// TestResolveConstantChain_CarriesCustomSettings: the configuration's custom
// runtime settings ride on the chain with its JVM options and ports, from the
// same one configuration choice.
func TestResolveConstantChain_CarriesCustomSettings(t *testing.T) {
	chain, err := resolveConstantChain(customSettingsProject(), "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(chain.CustomSettings) != 3 || chain.CustomSettings[0].Name != "Kafka.BootstrapServers" {
		t.Fatalf("CustomSettings = %+v, want the configuration's three, in stored order", chain.CustomSettings)
	}
}

// TestConfigurationRuntimeSettings_AppliesCustomSettings: a configuration's
// custom runtime settings (Kafka.BootstrapServers for entity CDC) reached the
// model via `alter settings custom` (ako/mxcli#2947) but never the app that
// `run --local` booted — only an explicit --runtime-setting did, so the model
// said one thing and the running app another, silently. They are now passed
// first, so an explicit flag for the same key still wins.
func TestConfigurationRuntimeSettings_AppliesCustomSettings(t *testing.T) {
	chain, err := resolveConstantChain(customSettingsProject(), "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	merged, applied, overridden := configurationRuntimeSettings(chain, []string{"EventBroker.Space=space2", "Metrics.Registries=[]"})

	if strings.Join(applied, ",") != "Kafka.BootstrapServers,Some.Port" {
		t.Errorf("applied = %v", applied)
	}
	if strings.Join(overridden, ",") != "EventBroker.Space" {
		t.Errorf("overridden = %v", overridden)
	}
	// The flags come last, unchanged, so the boot payload (last key wins) keeps
	// the explicit value.
	if n := len(merged); n != 4 || merged[2] != "EventBroker.Space=space2" || merged[3] != "Metrics.Registries=[]" {
		t.Fatalf("merged = %v", merged)
	}
	// A stored value is a string, and stays one: "8080" must not turn into a
	// number on the way through --runtime-setting's JSON parsing.
	got := map[string]any{}
	for _, s := range merged[:2] {
		k, raw, _ := strings.Cut(s, "=")
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatalf("%s: value %q is not JSON: %v", k, raw, err)
		}
		got[k] = v
	}
	if got["Kafka.BootstrapServers"] != "127.0.0.1:9092" || got["Some.Port"] != "8080" {
		t.Errorf("values = %#v, want the stored strings verbatim", got)
	}
}

// TestReportCustomSettings_NamesWithoutValues: every run says what it applied
// (silence must never mean "applied"), naming the settings but not their
// values, which can be credentials.
func TestReportCustomSettings_NamesWithoutValues(t *testing.T) {
	var buf bytes.Buffer
	reportCustomSettings(&buf, "Default", []string{"Kafka.BootstrapServers"}, []string{"EventBroker.Space"})
	out := buf.String()
	for _, want := range []string{"1 custom runtime setting", `"Default"`, "Kafka.BootstrapServers", "EventBroker.Space", "--runtime-setting"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "9092") {
		t.Errorf("report prints a value:\n%s", out)
	}
	buf.Reset()
	reportCustomSettings(&buf, "Default", nil, nil)
	if buf.Len() != 0 {
		t.Errorf("a configuration without custom settings printed %q", buf.String())
	}
}
