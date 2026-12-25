#!/usr/bin/env bash
# Cases for bump-go.sh. curl and docker are stubs on PATH.
set -euo pipefail

# A pre-push hook in a linked worktree exports GIT_DIR, which would send every
# git command below into the real repository.
# shellcheck disable=SC2046
for var in $(git rev-parse --local-env-vars); do unset "$var"; done
script=$(cd "$(dirname "$0")" && pwd)/bump-go.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
old=sha256:$(printf 'a%.0s' {1..64})
new=sha256:$(printf 'b%.0s' {1..64})

mkdir "$tmp/bin"
cat >"$tmp/bin/curl" <<'STUB'
#!/bin/sh
echo '[{"version":"go1.27.5","stable":true},{"version":"go1.26.12","stable":true}]'
STUB
printf '#!/bin/sh\necho %s\n' "$new" >"$tmp/bin/docker"
chmod +x "$tmp/bin/"*

repo() { # go.mod version
	rm -rf "$tmp/repo"
	mkdir -p "$tmp/repo/scripts"
	cd "$tmp/repo"
	git init -q
	printf 'module x\n\ngo %s\n' "$1" >go.mod
	printf '  golang:%s-bookworm@%s \\\n' "$1" "$old" >scripts/go-docker.sh
	printf 'FROM golang:1.27.0-bookworm@%s AS build\n' "$old" >Dockerfile
	git add -A
}

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

repo 1.26.0
out=$(PATH="$tmp/bin:$PATH" "$script")
[ "$out" = 1.26.12 ] || fail "printed '$out', want 1.26.12"
grep -qx 'go 1.26.12' go.mod || fail "go.mod not bumped"
grep -q "golang:1.26.12-bookworm@$new" scripts/go-docker.sh || fail "image pin not moved"
grep -q "golang:1.27.0-bookworm@$old" Dockerfile || fail "another minor was touched"

repo 1.26.0
printf 'x golang:1.26.6-alpine@%s\ny golang:1.26-bookworm@%s\n' "$old" "$old" >compose.yml
git add -A
PATH="$tmp/bin:$PATH" "$script" >/dev/null
grep -q "golang:1.26.12-alpine@$new" compose.yml || fail "a pin on another patch of the minor was left behind"
grep -q "golang:1.26-bookworm@$old" compose.yml || fail "a minor-only tag was touched"

repo 1.26.0
mkdir -p .github/workflows
printf 'FROM golang:1.26.12-alpine@%s\n' "$old" >a.Dockerfile
printf 'x golang:1.26.6-alpine@%s\n' "$old" >compose.yml
printf 'FROM golang:1.26.4@%s\n' "$old" >b.Dockerfile
printf 'run: docker run golang:1.26.4 true\n' >lefthook.yml
printf '  go-version: "1.26.4"\n' >.github/workflows/ci.yml
printf 'built with golang:1.26.4\n' >CHANGELOG.md
git add -A
PATH="$tmp/bin:$PATH" "$script" >/dev/null
grep -q "@$new" a.Dockerfile || fail "a rebuilt tag kept its old digest"
grep -q "golang:1.26.12@$new" b.Dockerfile || fail "a pin with no variant was left behind"
grep -q 'golang:1.26.12 true' lefthook.yml || fail "a tag with no digest was left behind"
grep -q 'go-version: "1.26.12"' .github/workflows/ci.yml || fail "a literal go-version was left behind"
grep -q 'golang:1.26.4' CHANGELOG.md || fail "prose was rewritten"

repo 1.26.12
out=$(PATH="$tmp/bin:$PATH" "$script")
[ -z "$out" ] || fail "current release printed '$out'"
git diff --quiet || fail "current release changed files"

repo 1.26.0
rm scripts/go-docker.sh
git add -A
out=$(PATH="$tmp/bin:$PATH" "$script") || fail "a repo with no image pin failed"
[ "$out" = 1.26.12 ] || fail "no image pin: printed '$out'"

# The step has to fail when the script does: `echo "v=$(script)"` would not.
if grep -qE 'echo .*\$\(\./scripts/bump-go\.sh\)' "$(dirname "$script")/../.github/workflows/go-version.yml"; then
	fail "the workflow swallows the script's exit status"
fi

repo 1.24.3
if PATH="$tmp/bin:$PATH" "$script" 2>/dev/null; then
	fail "an unsupported minor passed silently"
fi

# A hook's GIT_DIR must not reach another repository.
if [ -z "${BUMP_GO_NESTED:-}" ]; then
	git init -q "$tmp/decoy"
	BUMP_GO_NESTED=1 GIT_DIR="$tmp/decoy/.git" "${script%/*}/test-bump-go.sh" >/dev/null
	[ -z "$(git -C "$tmp/decoy" ls-files)" ] || fail "the test wrote to GIT_DIR's repository"
fi

echo "bump-go: ok"
