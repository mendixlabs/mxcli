// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestForEachParallel_CallsEachIndexOnce(t *testing.T) {
	for _, n := range []int{0, 1, 2, 17, 1000} {
		seen := make([]atomic.Int32, n)
		forEachParallel(n, func(i int) { seen[i].Add(1) })
		for i := range seen {
			if got := seen[i].Load(); got != 1 {
				t.Fatalf("n=%d: index %d called %d times, want 1", n, i, got)
			}
		}
	}
}

// With cores to spare, calls overlap: two of them wait for each other, which a
// serial loop could never satisfy.
func TestForEachParallel_RunsCallsAtTheSameTime(t *testing.T) {
	if runtime.NumCPU() < 2 {
		t.Skip("one CPU: the pool runs inline")
	}
	var wg sync.WaitGroup
	wg.Add(2)
	done := make(chan struct{})
	go func() {
		forEachParallel(2, func(int) {
			wg.Done()
			wg.Wait()
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("two calls never ran at the same time")
	}
}
