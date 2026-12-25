#!/usr/bin/env bash
# Runs a Go toolchain command inside the exact golang image go.mod's own `go`
# directive names, pinned by digest, rather than whatever `go` a host package
# manager happens to have installed.
#
# The reason: a host's `go` and golangci-lint (run through its own image,
# scripts/golangci-lint-in-docker.sh) update independently of each other and
# of this repository's pins. Hit live on a real machine: golangci-lint built
# against go1.26 failing to type-check the stdlib of go1.27, installed
# alongside it by the same package manager on the same day — every Go hook on
# that machine broken until one of the two packages caught up, with nothing
# to fix in any repo (rules/go-mod.md, account-wide Claude Code conventions).
#
# --user leaves HOME unset, and go's own defaults for GOCACHE and GOMODCACHE
# both resolve under /root, which a non-root UID cannot write to — go test
# fails outright, not slowly, without the two mounts below.
set -euo pipefail

cd "$(dirname "$0")/.."

# Written as one string: scripts/bump-go.sh moves a pin of this shape.
GO_IMAGE=golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0

# In a linked worktree .git is a file naming a directory in the main clone.
# Mount that clone's git directory at the same path, read-only, so git inside
# the container can follow it.
git_mount=()
if [ -f .git ]; then
  git_dir=$(git rev-parse --path-format=absolute --git-common-dir)
  git_mount=(-v "$git_dir:$git_dir:ro")
fi

# The ${a[@]+…} form keeps an empty array from tripping set -u on old bash.
# Docker would create a missing mount source as root, which --user can't write.
mkdir -p "$HOME/.cache/go-build-docker" "$HOME/.cache/go-mod-docker"

docker run --rm --user "$(id -u):$(id -g)" \
  ${git_mount[@]+"${git_mount[@]}"} \
  -v "$(pwd):/src" -w /src \
  -e GOCACHE=/gocache -v "$HOME/.cache/go-build-docker:/gocache" \
  -e GOMODCACHE=/gomod -v "$HOME/.cache/go-mod-docker:/gomod" \
  "$GO_IMAGE" \
  sh -c "$*"
