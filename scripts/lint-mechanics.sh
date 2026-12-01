#!/usr/bin/env bash
# Grammar, spelling and the phonetic article, over the prose this repository
# owns. The tier with a right answer, so it fails rather than advises.
#
# Runs ghcr.io/alrayyes/ltex-cli-plus, the same image in the pre-push hook as in
# CI. A machine needs docker and nothing else.
set -uo pipefail

cd "$(dirname "$0")/.."

# Where ltex-cli-plus is already on PATH, as inside its image, it runs as it is.
# Anywhere else the image runs under docker. It's pinned once, so the hook and
# CI can't drift apart, in .github/ltex/Dockerfile.
if command -v ltex-cli-plus >/dev/null 2>&1; then
  run_ltex() { ltex-cli-plus "$@"; }
elif command -v docker >/dev/null 2>&1; then
  image=$(grep -oE -m 1 'ghcr\.io/alrayyes/ltex-cli-plus:[^[:space:]]+@sha256:[0-9a-f]{64}' .github/ltex/Dockerfile)
  if [ -z "$image" ]; then
    echo "no ltex-cli-plus image in .github/ltex/Dockerfile" >&2
    exit 1
  fi
  # Pulled first, so a download that fails is named and never read as a prose
  # finding.
  if ! docker image inspect "$image" >/dev/null 2>&1 && ! docker pull "$image"; then
    echo "could not pull $image" >&2
    exit 1
  fi
  run_ltex() {
    docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work:ro" -w /work --entrypoint /usr/local/bin/ltex-cli-plus "$image" "$@"
  }
else
  echo "lint-mechanics needs docker, or ltex-cli-plus on PATH" >&2
  exit 1
fi


# CODE_OF_CONDUCT.md is the Contributor Covenant verbatim, CHANGELOG.md is
# written by the release job, and .claude/ is OpenSpec's own vendored docs;
# correcting any of them is not this script's business.
all=$(git ls-files '*.md' | grep -v '^CODE_OF_CONDUCT.md$' | grep -v '^CHANGELOG.md$' | grep -v '^\.claude/')

# Run bare (CI, `bun run lint:mechanics`), it checks all of them. The pre-push
# hook passes the files in the push: only the Markdown among them is checked,
# so a push that changed one document doesn't start a JVM over every one. A push
# that includes .ltex.json or this script, which can change the verdict on any
# file, checks them all, as CI would.
files=$all
if [ $# -gt 0 ]; then
  if printf '%s\n' "$@" | grep -Eq '^(\.ltex\.json|scripts/lint-mechanics\.sh|\.github/ltex/Dockerfile)$'; then
    files=$all
  else
    files=$(printf '%s\n' "$@" | grep -Fx -f <(printf '%s\n' "$all") || true)
    if [ -z "$files" ]; then
      echo "No prose in this push for ltex to check."
      exit 0
    fi
  fi
fi

echo "Checking:"
echo "$files"

# shellcheck disable=SC2086
run_ltex --client-configuration=.ltex.json $files
status=$?

# ltex-cli-plus exits 3 when it finds something, not 1. Testing for a specific
# code would pass a failing document, so this tests for non-zero.
if [ $status -ne 0 ]; then
  echo "ltex found grammar or spelling problems (exit $status)" >&2
  exit 1
fi
