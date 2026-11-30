// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
)

// The mx a command runs to WRITE the user's project's model must be the
// project's own Mendix release (ako/mxcli#2681). docker.ResolveMxForVersion
// prefers that release but falls back to any mx it can find, which is right
// for reading and wrong for writing: another version's mx would write this
// project's model. git merge (#2644) and marketplace package (#2652) carry the
// same rule with an override flag; the marketplace post-install repairs and
// `install --allow-format-change`'s module-import have none, so they refuse.

// modelWriterResolveMx and modelWriterMxVersion are injected for tests.
var (
	modelWriterResolveMx = docker.ResolveMxForVersion
	modelWriterMxVersion = docker.MxBinaryVersion
)

// mxReleaseError is a refusal of an mx of another (or an unknown) release,
// told apart from "no mx at all", which callers report differently.
type mxReleaseError struct{ msg string }

func (e *mxReleaseError) Error() string { return e.msg }

// mxForModelWrite resolves the mx for mendixVer and refuses one of another
// release with an *mxReleaseError. An unknown project version is not checked:
// the resolver had nothing to prefer either.
func mxForModelWrite(mendixVer string) (string, error) {
	mxPath, err := modelWriterResolveMx("", mendixVer)
	if err != nil {
		return "", err
	}
	if problem := mxReleaseProblem(modelWriterMxVersion, mxPath, mendixVer); problem != "" {
		return "", &mxReleaseError{fmt.Sprintf("%s; another Mendix version's mx must not write this project's model\n"+
			"hint: run 'mxcli setup mxbuild --version %s' to install the matching mx", problem, mendixVer)}
	}
	return mxPath, nil
}

// mxReleaseProblem says why the mx at mxPath must not write a project of
// version, or "" when it may: it is the same Mendix release, build number
// aside. An unknown project version is not checked; an mx whose own version
// cannot be told is a problem. versionOf reads an mx's version.
func mxReleaseProblem(versionOf func(string) string, mxPath, version string) string {
	if version == "" {
		return ""
	}
	got := versionOf(mxPath)
	if docker.SameMendixRelease(got, version) {
		return ""
	}
	if got == "" {
		return fmt.Sprintf("cannot tell which Mendix version %s is, and the project is Mendix %s", mxPath, version)
	}
	return fmt.Sprintf("the mx found, %s, is Mendix %s, but the project is Mendix %s", mxPath, got, version)
}

// fixOverrideMx resolves the mx `fix --mx <path>` names. The resolver falls
// back to PATH when the folder holds no mx, which would run an mx nobody
// named, so an mx outside the path is refused. The path is the deliberate
// choice, so its version is not checked.
func fixOverrideMx(override, mendixVer string) (string, error) {
	mxPath, err := modelWriterResolveMx(override, mendixVer)
	if err != nil {
		return "", err
	}
	if !pathWithin(mxPath, override) {
		return "", fmt.Errorf("no mx in %s (the mx found instead, %s, was not named by --mx)", override, mxPath)
	}
	return mxPath, nil
}
