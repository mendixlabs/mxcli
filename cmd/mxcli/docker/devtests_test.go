// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func devTestsServer(t *testing.T, h http.HandlerFunc) M2EEOptions {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return M2EEOptions{Host: u.Hostname(), Port: port, Token: "secret", Direct: true}
}

func TestRunDevTests_SendsCaseIDsWithAdminAuth(t *testing.T) {
	opts := devTestsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dev/tests_run" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-M2EE-Authentication"); got != base64.StdEncoding.EncodeToString([]byte("secret")) {
			t.Errorf("auth header %q", got)
		}
		var req struct {
			CaseIDs []string `json:"caseIds"`
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &req); err != nil || len(req.CaseIDs) != 1 || req.CaseIDs[0] != "M.T" {
			t.Errorf("body %s", b)
		}
		_, _ = w.Write([]byte(`{"events":[]}`))
	})
	body, err := RunDevTests(opts, []string{"M.T"})
	if err != nil || string(body) != `{"events":[]}` {
		t.Errorf("body=%s err=%v", body, err)
	}
}

func TestRunDevTests_StatusMapping(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusNotFound, ErrDevTestsNotFound},
		{http.StatusForbidden, ErrAdminAuth},
	} {
		opts := devTestsServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) })
		if _, err := RunDevTests(opts, nil); !errors.Is(err, tc.want) {
			t.Errorf("HTTP %d: err = %v, want %v", tc.status, err, tc.want)
		}
	}
	// A refusal with a body keeps the body for the caller to read.
	opts := devTestsServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"events":[{"type":"runFailed","message":"Another test run is still running."}]}`))
	})
	body, err := RunDevTests(opts, []string{"M.T"})
	if err == nil || len(body) == 0 {
		t.Errorf("HTTP 409: body=%q err=%v", body, err)
	}
}
