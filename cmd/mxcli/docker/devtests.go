// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// devTestsRunPath is the Mendix 11.18 development-mode endpoint that runs the
// model's native testflows. It sits on the admin port beside
// devPreviewOQLPath, with the same X-M2EE-Authentication header, and exists
// only when the runtime is in development mode.
//
// Request: {"caseIds": ["Module.Testflow", ...]}. Response: {"events": [...]},
// each event a {"type": ...} object (runStarted, testStarted,
// assertionRecorded, testFinished, runFinished, runFailed). Read from the
// runtime's com.mendix.basis.tests.TestProtocol and verified on a booted
// 11.18.0 app.
const devTestsRunPath = "/dev/tests_run"

// ErrDevTestsNotFound is a runtime without /dev/tests_run (HTTP 404): older
// than 11.18, or not in development mode.
var ErrDevTestsNotFound = errors.New("the runtime has no /dev/tests_run endpoint")

// RunDevTests POSTs the case ids to /dev/tests_run over HTTP and returns the
// raw response body. Only the direct transport is supported: a test run boots
// its own local runtime, whose admin port is on loopback.
func RunDevTests(opts M2EEOptions, caseIDs []string) ([]byte, error) {
	if err := resolveM2EEDefaults(&opts); err != nil {
		return nil, err
	}
	if caseIDs == nil {
		caseIDs = []string{}
	}
	body, err := json.Marshal(map[string]any{"caseIds": caseIDs})
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	url := fmt.Sprintf("http://%s:%d%s", opts.Host, opts.Port, devTestsRunPath)
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("X-M2EE-Authentication", m2eeAuthHeader(opts.Token))

	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil, adminUnreachable(fmt.Sprintf("cannot reach the admin API at %s:%d: %v", opts.Host, opts.Port, err))
	}
	defer resp.Body.Close()
	respBody, rerr := io.ReadAll(resp.Body)

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrDevTestsNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, adminAuthFailed(resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		// The runtime answers a refused run (a run already in progress, an app
		// still starting) with a body that says so; keep it for the caller.
		if rerr == nil && len(bytes.TrimSpace(respBody)) > 0 {
			return respBody, fmt.Errorf("HTTP %d from %s", resp.StatusCode, devTestsRunPath)
		}
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, devTestsRunPath)
	}
	if rerr != nil {
		return nil, fmt.Errorf("reading response: %w", rerr)
	}
	return respBody, nil
}
