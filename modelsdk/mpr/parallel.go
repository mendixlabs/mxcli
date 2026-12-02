// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// forEachParallel calls fn(0) .. fn(n-1) from a pool of at most NumCPU
// goroutines (16 at most) and returns when all have returned. fn is called
// once per index; calls for different indexes may run at the same time, so it
// writes only to what belongs to its own index. With one worker or one item it
// runs inline.
func forEachParallel(n int, fn func(i int)) {
	workers := min(max(runtime.NumCPU(), 1), 16, n)
	if workers <= 1 {
		for i := 0; i < n; i++ {
			fn(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				fn(i)
			}
		}()
	}
	wg.Wait()
}
