// SPDX-License-Identifier: Apache-2.0

//go:build windows

package testrunner

import "errors"

// interruptSelf has no Windows form: a process cannot send itself the console
// interrupt the watch loop listens for. The tests that call it skip on Windows;
// this exists so the package's tests compile there (syscall.Kill does not).
func interruptSelf() error {
	return errors.New("interrupting the test process is not supported on Windows")
}
