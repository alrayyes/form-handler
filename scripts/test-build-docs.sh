#!/usr/bin/env bash
# The API reference page loads the spec by a relative URL, so it only works if
# the page and the spec land at the same relative paths in the repo and in what
# gets published. This checks that, and that the page holds to the rules in the
# file itself: a pinned renderer and no third-party proxy.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

failed=0
fail() {
  echo "FAIL: $1"
  failed=1
}

page="$root/docs/index.html"
[ -s "$page" ] || fail "docs/index.html is missing"

if [ -s "$page" ]; then
  grep -Eq '@scalar/api-reference@[0-9]+\.[0-9]+\.[0-9]+/' "$page" ||
    fail "the renderer is not pinned to an exact version in the CDN URL"
  ! grep -q 'proxyUrl' "$page" ||
    fail "proxyUrl is set, which routes try-it requests through a third party"
  grep -q 'createApiReference("#app", { url: "../api/openapi.yaml" })' "$page" ||
    fail "the page does not load the spec from ../api/openapi.yaml"
fi

"$root/scripts/build-docs.sh" "$tmp/out" || fail "build-docs.sh failed"
[ -s "$tmp/out/docs/index.html" ] || fail "the page was not published"
cmp -s "$root/api/openapi.yaml" "$tmp/out/api/openapi.yaml" ||
  fail "the published spec differs from api/openapi.yaml"

if [ "$failed" -ne 0 ]; then exit 1; fi
echo "ok"
