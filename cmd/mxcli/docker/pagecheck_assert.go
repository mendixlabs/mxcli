// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// pagecheck_assert.go turns page signals into a pass/fail answer.
//
// The verdict line says what the page looks like; this decides whether that is
// a failure, so `mxcli playwright check` can exit non-zero and a script (or an
// agent) can branch on the exit code instead of reading the output.

// CountAssertion is one `--assert-count` check: SELECTOR OP N.
type CountAssertion struct {
	Raw      string
	Selector string
	Op       string // >=, <=, ==, !=, >, <
	N        int
}

// ParseCountAssertion parses `selector>=N`-style assertions. The operator is
// read from the RIGHT, so a selector may use the child combinator:
// `.mx-listview>ul>li>=1` is selector `.mx-listview>ul>li`, op `>=`, 1.
// A bare selector means "at least one".
func ParseCountAssertion(s string) (CountAssertion, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return CountAssertion{}, fmt.Errorf("empty --assert-count")
	}
	// Trailing digits.
	i := len(raw)
	for i > 0 && raw[i-1] >= '0' && raw[i-1] <= '9' {
		i--
	}
	if i == len(raw) {
		return CountAssertion{Raw: raw, Selector: raw, Op: ">=", N: 1}, nil
	}
	n, err := strconv.Atoi(raw[i:])
	if err != nil {
		return CountAssertion{}, fmt.Errorf("--assert-count %q: %w", raw, err)
	}
	rest := strings.TrimRight(raw[:i], " ")
	op := ""
	for _, cand := range []string{">=", "<=", "==", "!=", ">", "<", "="} {
		if strings.HasSuffix(rest, cand) {
			op = cand
			break
		}
	}
	if op == "" {
		// Digits with no operator are part of the selector (e.g. `.col-6`).
		return CountAssertion{Raw: raw, Selector: raw, Op: ">=", N: 1}, nil
	}
	sel := strings.TrimSpace(strings.TrimSuffix(rest, op))
	if sel == "" {
		return CountAssertion{}, fmt.Errorf("--assert-count %q has no selector", raw)
	}
	if op == "=" {
		op = "=="
	}
	return CountAssertion{Raw: raw, Selector: sel, Op: op, N: n}, nil
}

// Holds reports whether a measured count satisfies the assertion. A negative
// count means the selector itself was invalid, which never holds.
func (c CountAssertion) Holds(got int) bool {
	if got < 0 {
		return false
	}
	switch c.Op {
	case ">=":
		return got >= c.N
	case "<=":
		return got <= c.N
	case "==":
		return got == c.N
	case "!=":
		return got != c.N
	case ">":
		return got > c.N
	case "<":
		return got < c.N
	}
	return false
}

// CheckSpec is what a page must satisfy beyond rendering cleanly.
type CheckSpec struct {
	Texts  []string         // --assert-text: body text must contain each
	Counts []CountAssertion // --assert-count
	// AllowConsoleErrors keeps console errors in the verdict but out of the
	// pass/fail decision, for apps with known console noise.
	AllowConsoleErrors bool
}

// CountSelectors lists the selectors the probe must count.
func (s CheckSpec) CountSelectors() []string {
	out := make([]string, len(s.Counts))
	for i, c := range s.Counts {
		out[i] = c.Selector
	}
	return out
}

// EvaluatePage returns the reasons a page fails, empty when it passes.
//
// A page fails when it was still loading when the wait ran out, when the
// browser was refused it (HTTP >= 400), when the runtime refused it to the
// signed-in user (403: the user's roles may not open it), when it shows
// the sign-in form instead of itself, when a /p/ URL ended somewhere else (an
// unknown page URL lands on the home page), when it shows an error banner or error
// dialog, when the console reports an error, when a same-origin request it
// made failed, or when an assertion does not hold. Warnings and validation
// messages are reported in the verdict but do not fail it.
func EvaluatePage(sig PageSignals, spec CheckSpec) []string {
	var fails []string
	// A page measured before it finished loading may be missing exactly what
	// the check is for — the rows of a list whose data had not arrived
	// (ako/mxcli#845) — so it cannot pass, whatever else it shows. The sign-in
	// form is not that page, and no longer wait would turn it into the page:
	// its failure below is the one that says what to do.
	if sig.Unsettled && !sig.LoginForm {
		fails = append(fails, "still loading when measured, so the verdict may describe a partly "+
			"rendered page (raise --wait if it is only slow)")
	}
	if sig.Status >= 400 {
		fails = append(fails, fmt.Sprintf("HTTP %d", sig.Status))
	}
	switch {
	case sig.Anonymous && (sig.AccessDenied() || sig.LoginForm || sig.NeedsLogin()):
		// Checked signed out on purpose: no credentials would be the answer.
		fails = append(fails, "signed out: the page requires sign-in (the guest user role may not open it, or guest access is off)")
	case sig.AccessDenied():
		fails = append(fails, sig.accessDeniedReason())
	case sig.LoginForm:
		fails = append(fails, "the sign-in form is showing, not the page (pass --user/--password or --role)")
	case sig.NeedsLogin():
		fails = append(fails, "not signed in: the runtime answered 401 (pass --user/--password or --role)")
	}
	// Everything else describes the page the browser ended on. For an unknown
	// /p/ URL that is the home page, which renders cleanly (ako/mxcli#998).
	if requested, landed, home := sig.wrongPage(); requested != "" {
		f := fmt.Sprintf("the browser ended on %s, not on %s", landed, requested)
		if home {
			f += ": the client sends a /p/ URL it has no page for to the home page"
		}
		fails = append(fails, f)
	}
	if n := len(sig.ErrorAlerts); n > 0 {
		fails = append(fails, fmt.Sprintf("%d error banner(s)", n))
	}
	// On the sign-in form the client's own 401s are the consequence of not
	// being signed in, not separate failures; counting them would bury the one
	// reason that matters.
	//
	// A refused page never started at all: the 403 and the client's "[Startup]
	// An error occurred while creating a new session" are the refusal itself,
	// so none of them count. They stay on the verdict's ERR and HTTP lines.
	consoleErrs, httpErrs := sig.ConsoleErrors, sig.HTTPErrors
	switch {
	case sig.AccessDenied():
		consoleErrs, httpErrs = nil, nil
	case sig.NeedsLogin():
		consoleErrs, httpErrs = without401(consoleErrs), without401(httpErrs)
	}
	if n := len(consoleErrs); n > 0 && !spec.AllowConsoleErrors {
		fails = append(fails, fmt.Sprintf("%d console error(s)", n))
	}
	if n := len(httpErrs); n > 0 {
		fails = append(fails, fmt.Sprintf("%d failed request(s)", n))
	}
	for i, t := range spec.Texts {
		if i >= len(sig.TextFound) || !sig.TextFound[i] {
			fails = append(fails, fmt.Sprintf("assert-text %q not found", clip(t, 60)))
		}
	}
	for i, c := range spec.Counts {
		got := -1
		if i < len(sig.Counts) {
			got = sig.Counts[i]
		}
		if !c.Holds(got) {
			if got < 0 {
				fails = append(fails, fmt.Sprintf("assert-count %q: selector did not evaluate", c.Raw))
			} else {
				fails = append(fails, fmt.Sprintf("assert-count %q: got %d", c.Raw, got))
			}
		}
	}
	return fails
}

// NeedsLogin reports that the page was not shown because the browser is not
// signed in: the sign-in form is up, or the runtime refused the client's
// session with a 401. A session the runtime has forgotten (it restarted) shows
// the second: the client gets a 401 and renders nothing, with no form at all.
//
// A page the user may not open also ends on the sign-in form, but the browser
// is signed in: the runtime knew the session and refused the page. Signing in
// again as the same user gets the same answer, so that is not this — and
// reading it as this replaced a live session with a new one on every check.
func (s PageSignals) NeedsLogin() bool {
	if s.AccessDenied() {
		return false
	}
	if s.LoginForm || s.Status == 401 {
		return true
	}
	for _, h := range s.HTTPErrors {
		if strings.HasPrefix(h, "401 ") {
			return true
		}
	}
	return false
}

// AccessDenied reports that the runtime refused the page to the browser's
// signed-in user: the user's roles may not open it. Measured on 11.13 and
// 11.15: the runtime answers the client's session request for such a page
// (POST /xas/ get_session_data, referrer the page) with 403, and the client
// goes to /login.html?messageCode=403#/<page>. That is the sign-in form, with
// no message on it — login.js misreads the code, so its "not enough
// permissions" text never shows, and it would be translated if it did.
// Anonymous, or with a session the runtime has forgotten, the same request is
// answered 401 and the client goes to /login.html#/<page>: the same form
// without the code, guest access on or off. So the code in the URL is the one
// signal that tells "sign in" from "this user may not".
func (s PageSignals) AccessDenied() bool {
	if s.FinalURL == "" {
		return false
	}
	u, err := url.Parse(s.FinalURL)
	if err != nil {
		return false
	}
	return u.Query().Get("messageCode") == "403"
}

// accessDeniedReason is the failure for a page the signed-in user was refused.
func (s PageSignals) accessDeniedReason() string {
	page := "the page"
	if req, _, ok := s.locations(); ok {
		page = relativeURL(req)
	}
	if s.SignedInAs == "" {
		return fmt.Sprintf("access denied: the runtime refused %s to the signed-in user (403)", page)
	}
	return fmt.Sprintf("access denied: signed in as %s, the runtime refused %s (403)", s.SignedInAs, page)
}

func without401(ss []string) []string {
	var out []string
	for _, s := range ss {
		if !strings.Contains(s, "401") {
			out = append(out, s)
		}
	}
	return out
}

// formatCheckResult is the verdict plus a FAIL line per reason.
func formatCheckResult(label string, sig PageSignals, fails []string) string {
	var b strings.Builder
	b.WriteString(formatPageVerdict(label, sig))
	for _, f := range fails {
		fmt.Fprintf(&b, "  FAIL   %s\n", f)
	}
	if sig.Screenshot != "" {
		fmt.Fprintf(&b, "  PNG    %s\n", sig.Screenshot)
	}
	return b.String()
}
