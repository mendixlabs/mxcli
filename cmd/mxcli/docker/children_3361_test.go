// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"errors"
	"testing"
)

// ako/mxcli#3361: a `test --local` stopped during the build left mxbuild --serve
// running on its port, because the build server leads its own process group
// and nothing that handled the signal could reach it. StopChildren stops what
// this process started, and refuses whatever would start after it.
func TestStopChildren_StopsTrackedAndRefusesLater_3361(t *testing.T) {
	t.Cleanup(func() {
		liveChildren.mu.Lock()
		liveChildren.closing = false
		liveChildren.stop = map[int]func(){}
		liveChildren.mu.Unlock()
	})

	stopped := map[string]int{}
	a, err := trackChild(func() { stopped["serve"]++ })
	if err != nil {
		t.Fatal(err)
	}
	b, _ := trackChild(func() { stopped["runtime"]++ })
	gone, _ := trackChild(func() { stopped["gone"]++ })
	untrackChild(gone) // its owner stopped it already
	_, _ = a, b

	StopChildren()
	if stopped["serve"] != 1 || stopped["runtime"] != 1 || stopped["gone"] != 0 {
		t.Errorf("stopped = %v, want serve and runtime once, gone never", stopped)
	}

	// A build server started after the sweep would be orphaned the same way.
	if _, err := trackChild(func() { stopped["late"]++ }); !errors.Is(err, ErrShuttingDown) {
		t.Errorf("a start after StopChildren: err = %v, want ErrShuttingDown", err)
	}
	if stopped["late"] != 1 {
		t.Error("the late child was not stopped")
	}
}
