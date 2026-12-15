#!/usr/bin/env bash
# Puts the API reference page and the spec it renders under $1, at the same
# relative paths they have in the repo: the page loads ../api/openapi.yaml, so
# copying the page alone would leave it with nothing to show.
set -euo pipefail

out="${1:?usage: build-docs.sh <output directory>}"
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

mkdir -p "$out/docs" "$out/api"
cp "$root/docs/index.html" "$out/docs/index.html"
cp "$root/api/openapi.yaml" "$out/api/openapi.yaml"
