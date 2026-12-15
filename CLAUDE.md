# form-handler

A small Go service: it takes a contact-form POST, validates it against a
per-form schema, rate-limits by client IP and sends the mail through SMTP or
Mailgun. Read `README.md` for what it does and how it's configured, and
`CONTRIBUTING.md` for the full contributor setup. This file holds what you
can't get from the code.

The repository lives on GitHub (`github.com/alrayyes/form-handler`), so use
`gh`. The default branch is `master`.

## Run things through the wrappers

Go tooling runs in pinned containers, never the host's `go` or
`golangci-lint`. A host Go install and a host linter update independently, and
the two disagreeing breaks every hook with nothing to fix here.

```sh
./scripts/go-in-docker.sh 'go test ./...'
./scripts/go-in-docker.sh 'go test -race ./...'
./scripts/golangci-lint-in-docker.sh 'golangci-lint run --build-tags=integration,containertest ./...'
./scripts/hook-tool.sh gitleaks git --redact --no-banner
./scripts/hook-tool.sh goreleaser check
```

The argument is one quoted string. Lint with both build tags or the
integration and container tests skip linting locally and fail in CI.

Non-Go tooling (commitlint, Biome, markdownlint, Redocly, lefthook) is pinned
in `package.json`. Run `bun install` once; it installs the git hooks too.
`bun run lint:md`, `lint:json`, `lint:package-json`, `lint:api`,
`lint:api-security`, `lint:prose` and `lint:mechanics` are the commands the
hooks and CI run. There is no JavaScript here.

## Test layers

- Unit tests are in `package foo_test`, call `t.Parallel()`, and use fakes
  plus the shared `mailertest.Contract` for anything that sends mail.
- `//go:build integration` (`internal/server`) starts a real Mailpit through
  testcontainers. It needs a Docker daemon.
- `//go:build containertest` (`cmd/form-handler`) starts the image `ko` builds
  plus Mailpit. It needs Docker and `ko` v0.19.1.
- Both tagged suites are CI-only. The hooks run the untagged suite.
- The OpenAPI contract tests assert the handler answers what
  `api/openapi.yaml` says. Change the spec and the handler together.

Write the failing test first, at the lowest layer that can prove the change.

## Pins Dependabot can't see

Every image is pinned by tag and digest. Dependabot reads Dockerfiles, so
those pins sit in stub Dockerfiles under `.github/<tool>/` that nothing
builds. Four pins live elsewhere, and a bump has to touch every copy:

- The distroless base image in `.ko.yaml`.
- The Mailpit image in `README.md`, `ci.yml` (twice),
  `internal/server/server_integration_test.go` and
  `cmd/form-handler/container_test.go`.
- goreleaser: `.github/goreleaser/Dockerfile` and the version in `release.yml`.
- LTeX: `.github/ltex/Dockerfile` and `prose.yml`.

`.github/scripts/check-image-pins.sh` runs weekly and files an issue when a
tag has moved under its digest. The fix is a copy and paste of the digest into
the files it lists.

## Commits, pull requests and merging

- Conventional Commits, checked by commitlint, which allows a header of 100
  characters. Aim for 50, lowercase, with no full stop.
- `feat:`, `fix:` and `perf:` cut a release, so `.ci/check-release-type`
  rejects one that changes no logic path. Docs, tests and CI changes are
  `docs:`, `test:` or `ci:`.
- The pull request title is checked too. A squash commit takes the title for a
  multi-commit branch and the commit's own subject for a single commit, so both
  have to be conventional.
- Work lands through a pull request. Never push to `master`.
- Merge with `gh pr merge <n> --squash --delete-branch`.
- Don't hand-edit `CHANGELOG.md`, `.release-please-manifest.json` or the
  version in `api/openapi.yaml`. release-please owns them, and
  `scripts/check-openapi-version.sh` checks the spec's copy.

## Releases

release-please keeps a release pull request open. Merging it tags the release,
and the same workflow then builds the binaries with goreleaser (told to leave
the version and notes alone) and pushes the image with `ko`. It's one
workflow because a tag pushed with `GITHUB_TOKEN` starts no other run.

The workflows set `LEFTHOOK=0`, because `bun install` runs `lefthook install`
and no CI job should fire the repo's hooks.

## Gotchas

- The image has no `HEALTHCHECK`: `ko` can't set one. `form-handler
  --healthcheck` exists so a compose file can.
- markdownlint's config `globs` get added to any file arguments, so the hook
  passes `--no-globs`. CI keeps the globs.
- LTeX exits 3 on findings, not 1. Vale and LTeX keep separate dictionaries
  (`styles/config/vocabularies/` and `.ltex.json`); a new product name goes in
  both.
- The issue titled "Dependency advisories" and any "Dependency Dashboard" are
  rewritten by bots. Don't edit them.
