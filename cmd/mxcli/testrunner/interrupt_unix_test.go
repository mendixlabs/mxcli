// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package testrunner

import (
	"os"
	"syscall"
)

// interruptSelf sends this test process SIGINT, the signal the watch loop stops on.
func interruptSelf() error {
	return syscall.Kill(os.Getpid(), syscall.SIGINT)
}
