// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestSameRelease(t *testing.T) {
	for _, tc := range []struct {
		requested, created string
		want               bool
	}{
		{"11.17.0", "11.17.0", true},
		{"10.24.25", "10.24.25.122571", true}, // a Studio Pro 10 settled the request
		{"10.24.25.122571", "10.24.25.122571", true},
		{"11.17.0", "11.6.6", false},                  // the #808-era wrong binary
		{"10.24.25", "10.24.250.1", false},            // another release, same prefix
		{"10.24.25.122571", "10.24.25.122000", false}, // another build of an exact request
		{"11.17.0.99999", "11.17.0", false},
	} {
		if got := sameRelease(tc.requested, tc.created); got != tc.want {
			t.Errorf("sameRelease(%q, %q) = %v, want %v", tc.requested, tc.created, got, tc.want)
		}
	}
}
