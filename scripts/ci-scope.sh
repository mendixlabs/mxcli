#!/usr/bin/env bash
# Decide whether a change needs CI's heavy jobs: the integration suites and
# the Windows runners. Reads changed paths on stdin, one per line, and prints
# `heavy=true` or `heavy=false`.
#
# The heavy jobs are about 60 of a run's 85 runner-minutes, and they exercise
# Go code against Mendix projects. A change made only of the paths below
# cannot alter their result: prose, skills and editor files are not inputs to
# any integration test. What does read them still runs on every change --
# quick-checks (the findings files, the skill indexes) and build-and-test (the
# MDL blocks in the skills and in docs-site, the embedded skills).
#
# The list is an allow-list: anything not named here is code. A new directory
# is therefore tested in full until someone decides otherwise.
#
#   scripts/ci-scope.sh --self-test   checks the rule against known cases
set -euo pipefail

light_path() {
  case "$1" in
    docs/* | docs-site/* | docs-wiki/* | .claude/* | vscode-mdl/*) return 0 ;;
    */*) return 1 ;;
    *.md) return 0 ;;
  esac
  return 1
}

scope() {
  local seen=0 path
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    seen=1
    if ! light_path "$path"; then
      echo "heavy=true"
      return
    fi
  done
  # No paths at all is not "nothing to test": it is a diff that could not be
  # read. Test in full.
  if [ "$seen" = 0 ]; then
    echo "heavy=true"
  else
    echo "heavy=false"
  fi
}

if [ "${1:-}" = "--self-test" ]; then
  fail=0
  expect() {
    local want=$1 got
    shift
    got=$(printf '%s\n' "$@" | scope)
    if [ "$got" != "heavy=$want" ]; then
      echo "FAIL: [$*] gave $got, want heavy=$want"
      fail=1
    fi
  }
  expect false CHANGELOG.md
  expect false docs/11-proposals/X.md docs-site/src/a.md .claude/skills/fix-issue/findings/x/y.json
  expect false vscode-mdl/src/extension.ts README.md
  expect true mdl/executor/x.go
  expect true CHANGELOG.md mdl/executor/x.go
  expect true Makefile
  expect true go.mod
  expect true .github/workflows/push-test.yml
  expect true scripts/ci-scope.sh
  expect true mdl-examples/doctype-tests/01.mdl
  expect true testdata/pedapp/PedApp.mpr
  expect true sdk/widgets/templates/README.md
  expect true cmd/mxcli/skills/x.md
  expect true ''
  [ "$fail" = 0 ] && echo "ci-scope self-test: ok"
  exit "$fail"
fi

scope
