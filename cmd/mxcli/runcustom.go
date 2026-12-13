// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// configurationRuntimeSettings puts the chosen configuration's custom runtime
// settings (Settings$CustomSetting, Studio Pro's Configuration ▸ Custom) in
// front of the --runtime-setting flags, so `run --local` boots the app with
// them as Studio Pro does.
//
// Before this, `alter settings custom 'Kafka.BootstrapServers' …`
// (ako/mxcli#2947) reached the model and nothing else: the app ran without
// it unless every run repeated it as --runtime-setting. That is the shape of
// the constant-override bug in runconstants.go — the model says one thing, the
// running app does another, and nothing reports it.
//
// The configuration's entries come first and the flags after them unchanged:
// the boot payload keeps the last value for a key, so an explicit flag still
// wins, and the name is reported as overridden. Each stored value is passed as
// a JSON string, because --runtime-setting parses a value that is valid JSON
// as JSON — a stored "8080" or "true" is a string in the model and stays one.
//
// It returns the merged list and the names of the settings applied and
// overridden, in stored order.
func configurationRuntimeSettings(c constantChain, flags []string) (merged, applied, overridden []string) {
	flagged := make(map[string]bool, len(flags))
	for _, f := range flags {
		if k, _, ok := strings.Cut(f, "="); ok {
			flagged[strings.TrimSpace(k)] = true
		}
	}
	for _, cs := range c.CustomSettings {
		if cs == nil || strings.TrimSpace(cs.Name) == "" {
			continue
		}
		if flagged[cs.Name] {
			overridden = append(overridden, cs.Name)
			continue
		}
		v, err := json.Marshal(cs.Value)
		if err != nil {
			continue // a Go string always marshals
		}
		merged = append(merged, cs.Name+"="+string(v))
		applied = append(applied, cs.Name)
	}
	merged = append(merged, flags...)
	return merged, applied, overridden
}

// reportCustomSettings says which custom runtime settings the run applies, by
// name only: a value can be a credential (a broker password), and the line
// lands in terminals and CI logs. Silent when the configuration has none.
func reportCustomSettings(w io.Writer, configuration string, applied, overridden []string) {
	if len(applied) == 0 && len(overridden) == 0 {
		return
	}
	line := fmt.Sprintf("Passing %d custom runtime setting(s) from configuration %q", len(applied), configuration)
	if len(applied) > 0 {
		line += ": " + strings.Join(applied, ", ")
	}
	if len(overridden) > 0 {
		line += fmt.Sprintf(" (--runtime-setting overrides %s)", strings.Join(overridden, ", "))
	}
	fmt.Fprintln(w, line)
}
