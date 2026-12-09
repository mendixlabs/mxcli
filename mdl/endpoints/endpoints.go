// SPDX-License-Identifier: Apache-2.0

// Package endpoints classifies the places an app calls out to: whether a REST
// location is fixed in the model (a literal no environment can change) or
// read from a constant, and what kind of host a fixed one names.
//
// `mxcli report configuration` and lint rule CONV027 both classify through
// this package, so the report's checklist and the lint finding cannot
// disagree about the same location (ako/mxcli#2953).
package endpoints

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Host classes.
const (
	Localhost = "localhost"
	Private   = "private"
	Test      = "test"
	External  = "external"
)

var (
	constantUse = regexp.MustCompile(`@([A-Za-z_]\w*\.[A-Za-z_]\w*)`)
	testHost    = regexp.MustCompile(`(?i)(^|[.-])(test|tst|staging|stage|acc|acceptance|dev|sandbox|mock|demo|qa|uat)([.-]|\d|$)|example\.(com|org|net)$`)
	stringLit   = regexp.MustCompile(`^'((?:[^']|'')*)'$`)
)

// Endpoint is one REST location as the model stores it.
type Endpoint struct {
	// Value is the location as written, or the first parameter's expression
	// when the location is only a placeholder ('{1}').
	Value string
	// Constant is the constant the location reads, if any.
	Constant string
	// Fixed: the location is a literal, so no environment can change it.
	Fixed bool
	// Host classifies a fixed location's host.
	Host string
	// PerCall: a REST client's base URL is Dynamic, so each Send REST request
	// activity sets it and Value is only the design-time value.
	PerCall bool
}

// Classify classifies a REST call's location template and the expressions of
// its parameters ({1}, {2}, ...).
func Classify(template string, params []string) Endpoint {
	e := Endpoint{Value: template}
	for _, p := range params {
		if m := constantUse.FindStringSubmatch(p); m != nil {
			e.Constant = m[1]
			break
		}
	}
	t := strings.TrimSpace(template)
	if strings.HasPrefix(t, "{") {
		// A URL built from an expression is stored as the template '{1}' with
		// the expression as its parameter. A string literal there is as fixed
		// as one written into the template.
		if t == "{1}" && len(params) > 0 {
			p := strings.TrimSpace(params[0])
			e.Value = p
			if m := stringLit.FindStringSubmatch(p); m != nil {
				lit := strings.ReplaceAll(m[1], "''", "'")
				if strings.Contains(lit, "://") || HostClass(lit) != "" {
					e.Fixed, e.Host = true, HostClass(lit)
				}
			}
		}
		return e
	}
	if h, ok := hostPart(t); ok && strings.Contains(h, "{") {
		// The host is a parameter ('http://{1}/post'): the template fixes only
		// the scheme and the path, so the parameters decide. A string literal
		// is as fixed as the template; anything else is not.
		host, fixed := h, true
		for i, p := range params {
			ph := "{" + strconv.Itoa(i+1) + "}"
			if !strings.Contains(host, ph) {
				continue
			}
			m := stringLit.FindStringSubmatch(strings.TrimSpace(p))
			if m == nil {
				fixed = false
				break
			}
			host = strings.ReplaceAll(host, ph, strings.ReplaceAll(m[1], "''", "'"))
		}
		if fixed && !strings.Contains(host, "{") {
			e.Fixed, e.Host = true, HostClass("//"+host)
		}
		return e
	}
	if strings.Contains(t, "://") || HostClass(t) != "" {
		e.Fixed, e.Host = true, HostClass(t)
	}
	return e
}

// hostPart returns the authority of a location written as scheme://host/...,
// placeholders included.
func hostPart(loc string) (string, bool) {
	i := strings.Index(loc, "://")
	if i < 0 {
		return "", false
	}
	rest := loc[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	return rest, true
}

// ClassifyBaseURL classifies a REST client's base URL: fixed unless it is
// taken from a constant or is Dynamic — Studio Pro's Base URL dialog option
// that has each Send REST request activity set it (the service's
// BaseUrlParameter), the literal then being only the design-time value.
func ClassifyBaseURL(baseURL, constant string, dynamic bool) Endpoint {
	if dynamic {
		return Endpoint{Value: baseURL, PerCall: true}
	}
	if constant != "" {
		return Endpoint{Constant: constant}
	}
	if baseURL == "" {
		return Endpoint{}
	}
	return Endpoint{Value: baseURL, Fixed: true, Host: HostClass(baseURL)}
}

// HostClass says what kind of host a location names: localhost, private (an
// RFC 1918 or link-local address), test (a test, staging or example name),
// external, or "" when it names none.
func HostClass(loc string) string {
	s := strings.TrimSpace(loc)
	if s == "" {
		return ""
	}
	host := ""
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		host = u.Hostname()
	} else if !strings.ContainsAny(s, " /{}") && strings.Contains(s, ".") {
		host = strings.Split(s, ":")[0]
	}
	if host == "" {
		if strings.Contains(strings.ToLower(s), "localhost") {
			return Localhost
		}
		return ""
	}
	h := strings.ToLower(host)
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return Localhost
	}
	if ip := net.ParseIP(h); ip != nil {
		switch {
		case ip.IsLoopback() || ip.IsUnspecified():
			return Localhost
		case ip.IsPrivate() || ip.IsLinkLocalUnicast():
			return Private
		}
		return External
	}
	if testHost.MatchString(h) {
		return Test
	}
	return External
}

// Phrase names a host class in a sentence.
func Phrase(h string) string {
	switch h {
	case Localhost:
		return "localhost"
	case Private:
		return "a private address"
	case Test:
		return "a test host"
	}
	return "an external host"
}
