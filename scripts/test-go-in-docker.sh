#!/usr/bin/env bash
# go-in-docker.sh has to work in a linked worktree, where .git is a file that
# points back into the main clone. Runs the pre-push go-mod-fmt command for
# real, in a throwaway clone and a worktree of it, against the pinned image.
set -euo pipefail

# A hook or `git rebase --exec` in a linked worktree exports GIT_DIR, which
# would send every git command below into the real repository. Drop it, and the
# caller's own git config with it.
# shellcheck disable=SC2046
unset $(git rev-parse --local-env-vars)
export GIT_CONFIG_GLOBAL=/dev/null

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Docker would create a missing mount source as root, which --user can't write.
mkdir -p "$HOME/.cache/go-build-docker" "$HOME/.cache/go-mod-docker"

failed=0
git_() { git -c user.name=test -c user.email=test@example.com -c core.hooksPath=/dev/null "$@"; }

git_ init -q "$tmp/clone"
mkdir "$tmp/clone/scripts"
cp "${SCRIPT:-$root/scripts/go-in-docker.sh}" "$tmp/clone/scripts/go-in-docker.sh"
printf 'module example.com/m\n\ngo 1.26\n' >"$tmp/clone/go.mod"
git_ -C "$tmp/clone" add -A
git_ -C "$tmp/clone" commit -qm formatted
git_ -C "$tmp/clone" worktree add -q "$tmp/worktree" -b linked

# expect <status> <checkout> <label>
expect() {
  local status=0
  "$2/scripts/go-in-docker.sh" 'go mod edit -fmt go.mod && git diff --exit-code go.mod' >"$tmp/out" 2>&1 || status=$?
  if [ "$status" != "$1" ]; then
    echo "FAIL: $3: exit $status, wanted $1"
    cat "$tmp/out"
    failed=1
  fi
}

expect 0 "$tmp/clone" "formatted go.mod in a clone"
expect 0 "$tmp/worktree" "formatted go.mod in a worktree"

for checkout in clone worktree; do
  printf 'module   example.com/m\ngo 1.26\n' >"$tmp/$checkout/go.mod"
  git_ -C "$tmp/$checkout" commit -qam unformatted
  expect 1 "$tmp/$checkout" "unformatted go.mod in a $checkout"
done

exit "$failed"
