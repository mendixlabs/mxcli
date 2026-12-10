// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mendixlabs/mxcli/mdl/types"
)

// RouteProbe is what a short, read-only look at a Studio Pro MCP server tells
// the caller that has to decide whether to send writes there
// (MXCLI_STUDIO_PRO_ROUTE=auto). It makes no write and opens no project: it
// performs the handshake, lists the tools and, when the server has it, asks
// list_modules.
type RouteProbe struct {
	ServerName    string
	ServerVersion string
	// Tools are Studio Pro's own tools (federated mcp_* tools are left out, as in
	// the capability report).
	Tools       []string
	ToolsProbed bool
	// Features is the capability table resolved for this session, the same one
	// `mxcli mcp capabilities` prints.
	Features []Capability
	// Modules are the module names the server reports (list_modules);
	// ModulesKnown is false when the tool is absent or its answer was not understood.
	Modules      []string
	ModulesKnown bool
}

// ProbeStudioPro connects to the MCP server at mcpURL (dial overrides the TCP
// address, as for --mcp-dial) with a request timeout of timeout, and reports
// what it found. pv is the project's Mendix version: capability resolution is
// keyed on it. An error means the server did not answer a handshake.
func ProbeStudioPro(mcpURL, dial string, pv *types.ProjectVersion, timeout time.Duration) (*RouteProbe, error) {
	c, err := NewClient(ClientOptions{URL: mcpURL, Dial: dial, Timeout: timeout})
	if err != nil {
		return nil, err
	}
	si, err := c.Initialize()
	if err != nil {
		return nil, err
	}
	p := &RouteProbe{ServerName: si.Name, ServerVersion: si.Version}
	if tools, err := c.ListTools(); err == nil {
		p.ToolsProbed = true
		for _, t := range tools {
			if !strings.HasPrefix(t, federatedToolPrefix) {
				p.Tools = append(p.Tools, t)
			}
		}
		sort.Strings(p.Tools)
	}
	p.Features = resolveCapabilities(pv, p.Tools, p.ToolsProbed)
	if p.HasTool("list_modules") {
		if res, err := c.CallTool("list_modules", map[string]any{}); err == nil && !res.IsError {
			p.Modules, p.ModulesKnown = parseModuleNames(res.Text)
		}
	}
	return p, nil
}

// HasTool reports whether Studio Pro's own tool of that name was present.
func (p *RouteProbe) HasTool(name string) bool {
	for _, t := range p.Tools {
		if t == name {
			return true
		}
	}
	return false
}

// Feature returns the capability with that key for this session.
func (p *RouteProbe) Feature(key string) (Capability, bool) {
	for _, f := range p.Features {
		if f.Key == key {
			return f, true
		}
	}
	return Capability{}, false
}

// Why returns "" when the capability is authorable in this session, else the
// reason (the session's blocker, else the table's note).
func (p *RouteProbe) Why(key string) string {
	f, ok := p.Feature(key)
	switch {
	case !ok:
		return "no capability table entry"
	case f.Available:
		return ""
	case f.Blocker != "":
		return f.Blocker
	}
	return f.Note
}

// parseModuleNames reads list_modules' answer: a JSON array of
// {moduleName, ...}, or an object holding that array. ok is false for anything
// else, including an empty list, so the caller does not mistake "not understood"
// for "no modules".
func parseModuleNames(text string) ([]string, bool) {
	text = strings.TrimSpace(text)
	var arr []struct {
		ModuleName string `json:"moduleName"`
	}
	if err := json.Unmarshal([]byte(text), &arr); err != nil {
		var wrapped struct {
			Modules []struct {
				ModuleName string `json:"moduleName"`
			} `json:"modules"`
		}
		if err2 := json.Unmarshal([]byte(text), &wrapped); err2 != nil {
			return nil, false
		}
		arr = wrapped.Modules
	}
	var names []string
	for _, m := range arr {
		if m.ModuleName != "" {
			names = append(names, m.ModuleName)
		}
	}
	return names, len(names) > 0
}

// String is a one-line summary for messages.
func (p *RouteProbe) String() string {
	return fmt.Sprintf("%s %s", orUnknown(p.ServerName), orUnknown(p.ServerVersion))
}
