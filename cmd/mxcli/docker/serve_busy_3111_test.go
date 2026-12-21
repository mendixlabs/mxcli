// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// busyServe answers {"status": "Busy"} to the first `busy` builds, as
// mxbuild --serve does while another client's build runs in it, then Success.
// busy < 0 means it never stops being busy.
func busyServe(t *testing.T, busy int32) (*ServeServer, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if busy < 0 || n <= busy {
			fmt.Fprint(w, "{\n  \"status\": \"Busy\"\n}")
			return
		}
		fmt.Fprint(w, `{"status":"Success","restartRequired":false}`)
	}))
	t.Cleanup(ts.Close)
	host, port := hostPort(t, ts.URL)
	return &ServeServer{Host: host, Port: port}, &calls
}

func fastBusyRetry(t *testing.T) {
	t.Helper()
	old := serveBusyRetryInterval
	serveBusyRetryInterval = 5 * time.Millisecond
	t.Cleanup(func() { serveBusyRetryInterval = old })
}

// ako/mxcli#3111 (upstream mendixlabs/mxcli#2166): a `test --attach` run and the
// dev loop build through the same mxbuild --serve, and the one that comes
// second is answered {"status": "Busy"}. run --local --watch counted that as a
// failed build and printed "build failed: " with an empty reason. Busy is not a
// build result: the build is retried once the other one has finished.
func TestServeBuild_WaitsOutABusyServeProcess(t *testing.T) {
	fastBusyRetry(t)
	s, calls := busyServe(t, 2)
	res, err := s.Build(BuildRequest{ProjectFilePath: "/abs/app.mpr"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !res.OK() {
		t.Fatalf("a build that mxbuild answered Busy, then built, was reported as %q (%q)", res.Status, res.Message)
	}
	if got := calls.Load(); got != 3 {
		t.Errorf("sent %d build requests, want 3 (two Busy, then the build)", got)
	}
}

// When the serve process stays busy past the build time limit, the failure
// names the cause and the knob, not an empty reason.
func TestServeBuild_ABusyThatOutlastsTheLimitSaysSo(t *testing.T) {
	fastBusyRetry(t)
	s, calls := busyServe(t, -1)
	s.opts.BuildTimeout = 60 * time.Millisecond
	res, err := s.Build(BuildRequest{ProjectFilePath: "/abs/app.mpr"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if res.OK() {
		t.Fatal("a serve process that never stopped being busy reported success")
	}
	if calls.Load() < 2 {
		t.Errorf("gave up after %d request(s); a Busy answer must be retried", calls.Load())
	}
	for _, want := range []string{"busy", "another build", "--build-timeout"} {
		if !strings.Contains(res.Message, want) {
			t.Errorf("message %q does not mention %q", res.Message, want)
		}
	}
}
