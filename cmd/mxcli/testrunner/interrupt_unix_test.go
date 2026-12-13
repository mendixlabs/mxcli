//go:build !windows

package testrunner

import (
	"os"
	"syscall"
)

// interruptSelf delivers SIGINT to the test process, which the watch loop is
// listening for.
func interruptSelf() error {
	return syscall.Kill(os.Getpid(), syscall.SIGINT)
}
