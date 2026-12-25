#!/usr/bin/env sh
# Runs a linter the hooks need from its pinned image, so no machine installs its
# own copy. Usage: <this script> <gitleaks|shellcheck|goreleaser> [args…]
set -eu

tool=${1:?name a tool}
shift
case $tool in
gitleaks) repo='ghcr\.io/gitleaks/gitleaks' ;;
shellcheck) repo='koalaman/shellcheck' ;;
goreleaser) repo='ghcr\.io/goreleaser/goreleaser' ;;
*)
  echo "unknown hook tool: $tool" >&2
  exit 1
  ;;
esac

if ! command -v docker >/dev/null 2>&1; then
  echo "$tool runs from its image, and docker is not on PATH" >&2
  exit 1
fi

top=$(git rev-parse --show-toplevel)
# The pin is wherever the forge's bot reads it: a workflow or a Dockerfile.
image=$(cd "$top" && grep -rhoE "$repo:[^[:space:]]+@sha256:[0-9a-f]{64}" .ci .forgejo .github 2>/dev/null | head -n 1) || true
if [ -z "$image" ]; then
  echo "no $tool image pinned by tag and digest under .ci, .forgejo or .github" >&2
  exit 1
fi

# A linked worktree keeps its git data outside the tree, and a commit hook names
# its own index, so both go in at the paths they have here.
common=$(cd "$(git rev-parse --git-common-dir)" && pwd -P)
set -- "$image" "$@"
for var in GIT_DIR GIT_INDEX_FILE; do
  if printenv "$var" >/dev/null; then
    set -- -e "$var" "$@"
  fi
done
exec docker run --rm --user "$(id -u):$(id -g)" \
  -v "$top:$top" -v "$common:$common" -w "$(pwd -P)" "$@"
