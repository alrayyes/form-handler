#!/usr/bin/env bash
# goreleaser and ltex are each pinned once, in a stub Dockerfile under .ci/ that
# Dependabot bumps. A second copy in a workflow would be left behind by that
# bump, so the workflows have to read the stub.
set -euo pipefail

# A hook run from a linked worktree exports GIT_DIR.
for var in $(git rev-parse --local-env-vars); do unset "$var"; done

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

failed=0
fail() {
  echo "FAIL: $1"
  failed=1
}

mkdir -p "$tmp/scripts" "$tmp/.ci/goreleaser"
cp "$root/scripts/goreleaser-version.sh" "$tmp/scripts/" 2>/dev/null || fail "scripts/goreleaser-version.sh is missing"
echo "FROM ghcr.io/goreleaser/goreleaser:v9.8.7@sha256:$(printf '%064d' 1)" >"$tmp/.ci/goreleaser/Dockerfile"

got=$("$tmp/scripts/goreleaser-version.sh" 2>&1) || true
[ "$got" = v9.8.7 ] || fail "the version is not read from the stub: $got"

echo 'FROM scratch' >"$tmp/.ci/goreleaser/Dockerfile"
! "$tmp/scripts/goreleaser-version.sh" >/dev/null 2>&1 || fail "passed with no goreleaser pin"

release=$root/.github/workflows/release.yml
grep -Fq 'scripts/goreleaser-version.sh' "$release" ||
  fail ".github/workflows/release.yml does not read the version from .ci/goreleaser/Dockerfile"
# shellcheck disable=SC2016 # the Actions expression is matched literally
step=$(grep -A3 'goreleaser/goreleaser-action@' "$release")
# shellcheck disable=SC2016 # as above
grep -Fq 'version: ${{ steps.goreleaser-pin.outputs.version }}' <<<"$step" ||
  fail ".github/workflows/release.yml writes its own goreleaser version beside .ci/goreleaser/Dockerfile"

copies=$(grep -lE 'goreleaser/goreleaser(:|@)[^[:space:]]' "$root"/.github/workflows/*.yml || true)
[ -z "$copies" ] || fail "a second goreleaser pin beside .ci/goreleaser/Dockerfile, in: $copies"

copies=$(grep -lE 'ltex-cli-plus(:|@)[^[:space:]]' "$root"/.github/workflows/*.yml || true)
[ -z "$copies" ] || fail "a second ltex pin beside .ci/ltex/Dockerfile, in: $copies"

exit "$failed"
