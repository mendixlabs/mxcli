//go:build windows

package testrunner

import "errors"

// interruptSelf cannot signal the test process on Windows; the tests that call
// it skip there before reaching it.
func interruptSelf() error {
	return errors.New("SIGINT cannot be delivered to the test process on Windows")
}
