#!/usr/bin/env bash
# The master ruleset requires these checks, and Dependabot's auto-merge waits
# for them alone. A required check behind a `paths:` filter never reports on the
# pull requests it skips, which then can't merge. So each has to live in a
# workflow whose pull_request trigger takes every pull request. The ruleset is a
# repository setting: keep this list the same as it.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
required="api api-security audit codeql commits container goreleaser image integration json lint mechanics prose reports secrets style test"

failed=0
fail() {
  echo "FAIL: $1"
  failed=1
}

for check in $required; do
  workflow=$(grep -l "^  $check:$" "$root"/.github/workflows/*.yml | head -n1) || true
  if [ -z "$workflow" ]; then
    fail "no workflow defines the required check $check"
    continue
  fi
  grep -q '^  pull_request:' "$workflow" ||
    fail "$check is required, but ${workflow#"$root"/} has no pull_request trigger"
  trigger=$(awk '/^ *#/ { next } /^  pull_request:/ { on = 1; next } /^  [^ ]|^[^ #]/ { on = 0 } on' "$workflow")
  ! grep -Eq '^    (paths|branches)(-ignore)?:|^    types:' <<<"$trigger" ||
    fail "$check is required, but ${workflow#"$root"/} filters pull requests"
done

exit "$failed"
