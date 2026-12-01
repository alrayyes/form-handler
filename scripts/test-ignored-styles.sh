#!/usr/bin/env bash
# A clone that once ran `vale sync` still holds styles/Google/ and
# styles/proselint/. They are somebody else's files, so no linter or git status
# may see them, while the repository's own styles/config/ stays linted. Runs the
# real package.json scripts over a throwaway copy of the tracked tree. Needs
# `bun install` first.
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

failed=0
fail() {
  echo "FAIL: $1"
  [ ! -f "$tmp/out" ] || cat "$tmp/out"
  failed=1
}

mkdir "$tmp/repo"
(cd "$root" && git ls-files -z | xargs -0 cp --parents -t "$tmp/repo")
cd "$tmp/repo"
git init -q
git add -A
git -c user.name=test -c user.email=test@example.com -c core.hooksPath=/dev/null commit -qm tree
ln -s "$root/node_modules" node_modules

# Badly formatted for Prettier and too long for markdownlint.
for style in Google proselint; do
  mkdir -p "styles/$style"
  printf 'extends:    existence\n' >"styles/$style/Rule.yml"
  printf '# Package\n\n%s\n' "$(printf 'word %.0s' {1..40})" >"styles/$style/README.md"
done

bun run format:check >"$tmp/out" 2>&1 || fail "format:check saw the leftover styles"
bun run lint:md >"$tmp/out" 2>&1 || fail "lint:md saw the leftover styles"
status=$(git status --short -- styles)
[ -z "$status" ] || fail "git status lists the leftover styles: $status"

printf 'extends:    existence\n' >styles/config/Bad.yml
if bun run format:check >"$tmp/out" 2>&1; then
  fail "format:check no longer checks styles/config/"
fi

exit "$failed"
