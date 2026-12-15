#!/usr/bin/env sh
# hook-tool runs a hook's linter from the pinned image. A fake docker records
# what it was asked to run.
set -eu

# A hook run from a linked worktree exports GIT_DIR, and git obeys it over the
# directory it is told to work in.
for var in $(git rev-parse --local-env-vars); do unset "$var"; done

script=$(cd "$(dirname "$0")" && pwd)/hook-tool.sh
tmp=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$tmp"' EXIT

failed=0
fail() {
  echo "FAIL: $1"
  failed=1
}

mkdir -p "$tmp/bin" "$tmp/nodocker" "$tmp/repo/.github"
cat >"$tmp/bin/docker" <<FAKE
#!/usr/bin/env sh
printf '%s\n' "\$*" >"$tmp/args"
exit "\${FAKE_DOCKER_EXIT:-0}"
FAKE
chmod +x "$tmp/bin/docker"

image="koalaman/shellcheck:v0.0.0@sha256:$(printf '%064d' 1)"
cd "$tmp/repo"
git init -q
echo "FROM $image" >.github/Dockerfile
git add -A
git -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm pin

PATH="$tmp/bin:$PATH" "$script" shellcheck a.sh >"$tmp/log" 2>&1 || fail "the run failed: $(cat "$tmp/log")"
grep -Fq -- "-v $tmp/repo:$tmp/repo " "$tmp/args" || fail "the tree is not mounted: $(cat "$tmp/args")"
grep -Eq -- "$image a.sh\$" "$tmp/args" || fail "the pinned image did not get the arguments: $(cat "$tmp/args")"

# The container's exit code is the hook's: a linter that fails must fail it.
status=0
FAKE_DOCKER_EXIT=3 PATH="$tmp/bin:$PATH" "$script" shellcheck a.sh >"$tmp/log" 2>&1 || status=$?
[ "$status" -eq 3 ] || fail "the linter's exit code did not reach the hook: got $status"

# git names the tree by its real path, so from a symlinked checkout the container
# has to start there too, or the linter sees an empty directory and passes.
ln -s "$tmp/repo" "$tmp/link"
cd "$tmp/link"
PATH="$tmp/bin:$PATH" "$script" shellcheck a.sh >"$tmp/log" 2>&1 || fail "the run failed from a symlinked checkout: $(cat "$tmp/log")"
grep -Fq -- "-w $tmp/repo " "$tmp/args" || fail "a symlinked checkout does not start in the mounted tree: $(cat "$tmp/args")"
cd "$tmp/repo"

git worktree add -q "$tmp/linked" -b linked
cd "$tmp/linked"
PATH="$tmp/bin:$PATH" "$script" shellcheck a.sh >"$tmp/log" 2>&1 || fail "the run failed in a linked worktree: $(cat "$tmp/log")"
grep -Fq -- "-v $tmp/repo/.git:$tmp/repo/.git " "$tmp/args" || fail "a linked worktree's git data is not mounted: $(cat "$tmp/args")"
GIT_INDEX_FILE="$tmp/index" PATH="$tmp/bin:$PATH" "$script" shellcheck a.sh >"$tmp/log" 2>&1 || fail "the run failed under a hook: $(cat "$tmp/log")"
grep -Fq -- '-e GIT_INDEX_FILE ' "$tmp/args" || fail "a hook's index is not passed on"

# goreleaser reads its pin from the stub Dockerfile Dependabot tracks, and the
# image's entrypoint is goreleaser, so the arguments follow the image.
goreleaser="ghcr.io/goreleaser/goreleaser:v0.0.0@sha256:$(printf '%064d' 2)"
mkdir -p "$tmp/repo/.github/goreleaser"
echo "FROM $goreleaser" >"$tmp/repo/.github/goreleaser/Dockerfile"
cd "$tmp/repo"
PATH="$tmp/bin:$PATH" "$script" goreleaser check >"$tmp/log" 2>&1 || fail "the goreleaser run failed: $(cat "$tmp/log")"
grep -Eq -- "$goreleaser check\$" "$tmp/args" || fail "the pinned goreleaser image did not get its arguments: $(cat "$tmp/args")"

! PATH="$tmp/bin:$PATH" "$script" gitleaks >"$tmp/log" 2>&1 || fail "passed with no image pinned"
grep -Fq 'no gitleaks image pinned' "$tmp/log" || fail "the missing pin is not named: $(cat "$tmp/log")"

for t in sh dirname git; do ln -s "$(command -v "$t")" "$tmp/nodocker/$t"; done
! PATH="$tmp/nodocker" "$script" shellcheck >"$tmp/log" 2>&1 || fail "passed without docker"
grep -Fq 'docker is not on PATH' "$tmp/log" || fail "missing docker is not named: $(cat "$tmp/log")"

exit "$failed"
