// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"errors"
	"sync"
)

// The long-lived children of a local run — mxbuild --serve and the runtime JVM —
// each lead their own process group (procgroup_unix.go), so a SIGINT or SIGTERM
// sent to mxcli never reaches them. A command that handles the signal itself has
// to stop them, and it cannot always reach the object that owns them: the build
// server is started inside StartLocalApp, which returns nothing until the build
// is done. A `test --local` stopped during the build left mxbuild holding port
// 6544, and the next run refused to start (ako/mxcli#3361).
//
// So every child registers how it is stopped, and StopChildren stops them all.
// From then on starting a new one is refused: the caller is shutting down, and
// a build server started after the sweep would be orphaned the same way.

// ErrShuttingDown is returned by a start that comes after StopChildren.
var ErrShuttingDown = errors.New("mxcli is shutting down: not starting another process")

var liveChildren = struct {
	mu      sync.Mutex
	next    int
	stop    map[int]func()
	closing bool
}{stop: map[int]func(){}}

// trackChild registers stop for a child that has just started, and returns the
// handle untrackChild takes. After StopChildren it runs stop at once and
// returns ErrShuttingDown.
func trackChild(stop func()) (int, error) {
	liveChildren.mu.Lock()
	if liveChildren.closing {
		liveChildren.mu.Unlock()
		stop()
		return 0, ErrShuttingDown
	}
	liveChildren.next++
	id := liveChildren.next
	liveChildren.stop[id] = stop
	liveChildren.mu.Unlock()
	return id, nil
}

// untrackChild forgets a child its owner has stopped. 0 is no handle.
func untrackChild(id int) {
	if id == 0 {
		return
	}
	liveChildren.mu.Lock()
	delete(liveChildren.stop, id)
	liveChildren.mu.Unlock()
}

// StopChildren stops every build server and runtime this process started and
// has not stopped yet, and refuses any start after it. For a signal handler:
// the process is on its way out.
func StopChildren() {
	liveChildren.mu.Lock()
	liveChildren.closing = true
	stops := make([]func(), 0, len(liveChildren.stop))
	for id, stop := range liveChildren.stop {
		stops = append(stops, stop)
		delete(liveChildren.stop, id)
	}
	liveChildren.mu.Unlock()

	var wg sync.WaitGroup
	for _, stop := range stops {
		wg.Add(1)
		go func(stop func()) {
			defer wg.Done()
			stop()
		}(stop)
	}
	wg.Wait()
}
