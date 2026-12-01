#!/usr/bin/env bash
# On a machine that has never run them, the Docker wrappers have to create their
# own cache directories: Docker creates a missing mount source as root, which
# the --user container then can't write to. Runs both wrappers for real with an
# empty HOME and writes into every cache they mount.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

failed=0

# expect <wrapper> <cache variable>… — each cache is writable inside the
# container and its host directory belongs to this user afterwards.
expect() {
  local wrapper=$1 home="$tmp/$1" command=true var dir
  shift
  mkdir "$home"
  for var in "$@"; do command="$command && touch \"\$$var/probe\""; done
  if ! HOME="$home" "$root/scripts/$wrapper" "$command" >"$tmp/out" 2>&1; then
    echo "FAIL: $wrapper with an empty HOME"
    cat "$tmp/out"
    failed=1
  fi
  for dir in "$home/.cache" "$home"/.cache/*; do
    if [ ! -O "$dir" ]; then
      echo "FAIL: $wrapper: ${dir#"$home/"} is not owned by this user"
      failed=1
    fi
  done
}

expect go-in-docker.sh GOCACHE GOMODCACHE
expect golangci-lint-in-docker.sh GOCACHE GOLANGCI_LINT_CACHE

exit "$failed"
