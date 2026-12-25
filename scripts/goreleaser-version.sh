#!/usr/bin/env sh
# The goreleaser version release.yml installs, read from the one place it is
# pinned: the stub Dockerfile Dependabot bumps.
set -eu
cd "$(dirname "$0")/.."
version=$(sed -n 's|^FROM ghcr\.io/goreleaser/goreleaser:\(v[^@]*\)@sha256:.*|\1|p' .ci/goreleaser/Dockerfile)
if [ -z "$version" ]; then
  echo "no goreleaser version pinned in .ci/goreleaser/Dockerfile" >&2
  exit 1
fi
echo "$version"
