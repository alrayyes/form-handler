#!/bin/sh
# pull_request_target holds secrets, and github.actor is whoever caused the
# event, so a fork's pull request can borrow Dependabot's. The job must take
# only Dependabot's own pull requests and never check out their code.
set -eu

workflow="$(dirname "$0")/../.github/workflows/dependabot-auto-merge.yml"

fail() {
	echo "$workflow: $1" >&2
	exit 1
}

has() {
	grep -qxF -- "$1" "$workflow" || fail "$2"
}

has "    if: github.event.pull_request.user.login == 'dependabot[bot]' && github.event.pull_request.head.repo.full_name == github.repository" \
	"isn't gated on a Dependabot pull request from this repository"
has 'permissions: {}' "gives every job GITHUB_TOKEN permissions"
if grep -v '^ *#' "$workflow" | grep -qE 'actions/checkout|github\.actor'; then
	fail "checks out code, or gates on the actor"
fi
