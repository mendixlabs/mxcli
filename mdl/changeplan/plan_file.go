// SPDX-License-Identifier: Apache-2.0

package changeplan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
)

// SchemaV1 is the value of the "schema" field of a version-1 plan file.
const SchemaV1 = "mxcli.plan/1"

// Plan is the plan file, schema mxcli.plan/1. This is the effect part only
// (document, before hash, after hash); script text, inputs and the MDL
// renderings the proposal also lists are added by the commands that need them.
type Plan struct {
	Schema string   `json:"schema"`
	Effect []Effect `json:"effect"`
}

// Effect is one document the script adds, changes or removes. Before is empty
// for an added document, After empty for a removed one; otherwise both are
// 64-char lowercase hex SHA-256 canonical hashes.
type Effect struct {
	ID     string `json:"id"`
	Before string `json:"before"`
	After  string `json:"after"`
}

var hexHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validHash(h string) bool { return h == "" || hexHash.MatchString(h) }

// Validate checks the schema value and every effect entry.
func (p *Plan) Validate() error {
	if p.Schema != SchemaV1 {
		return schemaError(p.Schema)
	}
	seen := map[string]bool{}
	for i, e := range p.Effect {
		if e.ID == "" {
			return fmt.Errorf("plan effect[%d]: empty document id", i)
		}
		if seen[e.ID] {
			return fmt.Errorf("plan effect: duplicate document id %q", e.ID)
		}
		seen[e.ID] = true
		if !validHash(e.Before) || !validHash(e.After) {
			return fmt.Errorf("plan effect %q: before/after must be 64 lowercase hex characters or empty", e.ID)
		}
		if e.Before == "" && e.After == "" {
			return fmt.Errorf("plan effect %q: neither before nor after", e.ID)
		}
	}
	return nil
}

func schemaError(got string) error {
	if got == "" {
		return fmt.Errorf("plan file has no %q field: expected %q", "schema", SchemaV1)
	}
	return fmt.Errorf("unsupported plan schema %q: this mxcli reads only %q; upgrade mxcli or re-plan with a matching version", got, SchemaV1)
}

// Marshal serializes the plan deterministically: the schema is forced to
// SchemaV1 only if empty is NOT accepted (Validate runs first), effects are
// sorted by id, struct field order is fixed, output is indented JSON with a
// trailing newline. Same plan, same bytes.
func Marshal(p *Plan) ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	c := Plan{Schema: p.Schema, Effect: append([]Effect{}, p.Effect...)}
	sort.Slice(c.Effect, func(i, j int) bool { return c.Effect[i].ID < c.Effect[j].ID })
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(&c); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Unmarshal reads a plan file. The version is checked before anything else,
// so a future mxcli.plan/2 file is refused with an upgrade hint instead of
// being half-read; a missing version is refused too. Unknown fields in a /1
// file are rejected (a minor addition would need a new schema value).
func Unmarshal(data []byte) (*Plan, error) {
	var head struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("plan file does not parse: %w", err)
	}
	if head.Schema != SchemaV1 {
		return nil, schemaError(head.Schema)
	}
	var p Plan
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("plan file does not parse: %w", err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}
