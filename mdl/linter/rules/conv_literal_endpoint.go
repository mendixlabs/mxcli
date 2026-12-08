// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/endpoints"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// LiteralEndpointRule flags a REST location written into the model as a
// literal — a REST call action's location or a consumed REST service's base
// URL — instead of read from a constant, so no environment can change it
// (ako/mxcli#2953).
//
// `mxcli report configuration` lists the same locations; both classify
// through package endpoints, so they agree. A localhost, private or test host
// is a warning: it is wrong in production. An external host is info: it may be
// the one production address, but still cannot be pointed at a test double.
type LiteralEndpointRule struct{}

func NewLiteralEndpointRule() *LiteralEndpointRule { return &LiteralEndpointRule{} }

func (r *LiteralEndpointRule) ID() string       { return "CONV027" }
func (r *LiteralEndpointRule) Name() string     { return "LiteralEndpoint" }
func (r *LiteralEndpointRule) Category() string { return "quality" }
func (r *LiteralEndpointRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}

func (r *LiteralEndpointRule) Description() string {
	return "A REST location or base URL written as a literal cannot change per environment: read it from a constant"
}

func (r *LiteralEndpointRule) Check(ctx *linter.LintContext) []linter.Violation {
	var violations []linter.Violation
	if ctx.CatalogDB() != nil {
		for rc := range ctx.RestClients() {
			if v := r.client(rc); v != nil {
				violations = append(violations, *v)
			}
		}
	}
	if ctx.Reader() == nil {
		return violations
	}
	for mf := range ctx.Microflows() {
		if mf.MicroflowType != "MICROFLOW" || mf.Excluded || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		full, err := ctx.FullMicroflow(model.ID(mf.ID))
		if err != nil || full == nil || full.ObjectCollection == nil {
			continue
		}
		violations = append(violations, r.scanMicroflow(mf, full.ObjectCollection)...)
	}
	return violations
}

func (r *LiteralEndpointRule) severity(host string) linter.Severity {
	if host == endpoints.External || host == "" {
		return linter.SeverityInfo
	}
	return linter.SeverityWarning
}

// client reports a consumed REST service whose base URL is a literal.
func (r *LiteralEndpointRule) client(rc linter.RestClient) *linter.Violation {
	ep := endpoints.ClassifyBaseURL(rc.BaseUrl, rc.BaseUrlConstant, rc.BaseUrlDynamic)
	if !ep.Fixed {
		return nil
	}
	return &linter.Violation{
		RuleID:   r.ID(),
		Severity: r.severity(ep.Host),
		Message: fmt.Sprintf("Consumed REST service '%s' has its base URL fixed to %s ('%s'): no environment can change it.",
			rc.QualifiedName, endpoints.Phrase(ep.Host), ep.Value),
		Location: linter.Location{
			Module:       rc.ModuleName,
			DocumentType: "consumed rest service",
			DocumentName: rc.Name,
			DocumentID:   rc.ID,
		},
		// Studio Pro's way is the Dynamic base URL: the service gets a
		// BaseUrlParameter and each call maps it, usually to a constant. MDL
		// cannot write either yet (ako/mxcli#2971).
		Suggestion: "In Studio Pro, set the base URL to Dynamic (Base URL dialog) and give each Send REST request " +
			"activity the base URL from a constant; MDL cannot write a dynamic base URL yet (ako/mxcli#2971)",
	}
}

// scanMicroflow reports each REST call action, in the flow or in a loop,
// whose location is a literal.
func (r *LiteralEndpointRule) scanMicroflow(mf linter.Microflow, oc *microflows.MicroflowObjectCollection) []linter.Violation {
	var out []linter.Violation
	var walk func(oc *microflows.MicroflowObjectCollection)
	walk = func(oc *microflows.MicroflowObjectCollection) {
		if oc == nil {
			return
		}
		for _, obj := range oc.Objects {
			switch o := obj.(type) {
			case *microflows.LoopedActivity:
				walk(o.ObjectCollection)
			case *microflows.ActionActivity:
				call, ok := o.Action.(*microflows.RestCallAction)
				if !ok || call.HttpConfiguration == nil {
					continue
				}
				hc := call.HttpConfiguration
				ep := endpoints.Classify(hc.LocationTemplate, hc.LocationParams)
				if !ep.Fixed {
					continue
				}
				out = append(out, linter.Violation{
					RuleID:   r.ID(),
					Severity: r.severity(ep.Host),
					Message: fmt.Sprintf("%s '%s' calls a REST location fixed to %s (%s): no environment can change it.",
						mf.DocumentNounTitle(), mf.QualifiedName, endpoints.Phrase(ep.Host), ep.Value),
					Location: linter.Location{
						Module:       mf.ModuleName,
						DocumentType: mf.DocumentNoun(),
						DocumentName: mf.Name,
						DocumentID:   mf.ID,
					},
					Suggestion: "Build the location from a String constant ('{1}' with {1} = @Module.ApiBaseUrl + '/path') " +
						"and override the constant per environment",
				})
			}
		}
	}
	walk(oc)
	return out
}
