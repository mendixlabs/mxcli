// SPDX-License-Identifier: Apache-2.0

package main

// noTestsDeclaredError is the diagnosis for a .test.mdl / .test.md file that
// declares no @test block.
//
// It is NOT the #618 message, although the two arrive at the same place. A test
// file is not top-level MDL: testrunner renders its blocks as microflows and
// `check` parses the RENDERING, so a file with no @test block renders to nothing
// and yields zero statements with the parser never having seen a line of the
// author's text. Saying "the parser could not begin reading it" there, and
// quoting a source line the parser was never given, would be false.
//
// Found by the #618 guard firing on mdl-examples/doctype-tests/
// 15-fragment-examples.test.mdl, which declares no tests, is 416 lines long, and
// had been reporting PASS in `make check-mdl` while nothing in it was checked —
// the same silent no-op #618 is about, one layer up. `mxcli test run` already
// refuses such a file ("no tests found"); this makes `check` agree.
func noTestsDeclaredError(path string) string {
	return "Error: " + path + " declares no tests, but it is not empty.\n" +
		"  A test file is checked as the microflows its @test blocks become, so " +
		"one with\n" +
		"  no @test block is checked by nothing and `mxcli test run` will not " +
		"run it.\n" +
		"  Add a /** @test name */ block, or name the file .mdl if it is ordinary MDL."
}
