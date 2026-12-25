# Contributing

Thanks for looking. This is a small service with a small job, so the bar for a
change is mostly "does it still do that job, and can someone tell from the
tests?"

The [README](README.md) is written for whoever runs this. This file is for
whoever changes it.

## Getting set up

- **Go 1.26 or newer**, for running the service itself
  (`go run ./cmd/form-handler`) and for an editor's own tooling.
- **Docker**, for the integration test, the container test, Vale, and every Go
  hook command. The first starts a real mail server in a container, the second
  starts the actual image `ko` builds, and the rest — `gofmt`, `golangci-lint`,
  `go test`, `go mod edit -fmt`, `go mod tidy` — run through a
  pinned `golang` or `golangci-lint` image (`scripts/go-in-docker.sh`,
  `scripts/golangci-lint-in-docker.sh`) rather than whatever your own machine's
  package manager happens to have installed. A host's `go` and `golangci-lint`
  update independently of each other and of these pins, and the two disagreeing
  is a broken hook with nothing to fix in this repository.
- **[ko](https://ko.build) v0.19.1**, for the container test — it builds the
  image the test runs. Install the version CI uses rather than whichever is
  current: when the two disagree, the hook passes and the pipeline fails, and
  the reason is not obvious from the failure.
- **[bun](https://bun.sh)** for the tooling that is not Go — commitlint,
  Biome, markdownlint, Biome, the [Redocly](https://redocly.com/docs/cli)
  that lints the API description, and the [lefthook](https://lefthook.dev) that
  runs the git hooks. There is a `package.json`, but nothing here is
  JavaScript; it exists only so those tools resolve and stay pinned.

- **[gitleaks](https://github.com/gitleaks/gitleaks)**, for the secret scan,
  needs nothing beyond Docker: the hooks and CI run the image
  `.ci/gitleaks/Dockerfile` pins. The pre-commit hook scans the staged
  changes and the pre-push hook scans the whole history. CI does the same on
  every pull request and every push to `master`, and is never path-filtered.

One command installs the linters and the git hooks:

```sh
bun install
```

An uninstalled hook silently does nothing, which is worse than not having one,
so the `prepare` script runs `lefthook install` for you. You find out at the
pipeline otherwise, not at the commit.

Nothing else needs installing. The Go dependencies come from `go.mod`, and
every other tool runs from a pinned container image or through `bunx`.

## Dead code

[`deadcode`](https://pkg.go.dev/golang.org/x/tools/cmd/deadcode) reports
functions no `main` can reach, including exported ones. Tests don't count as
callers. It's pinned as a tool in `go.mod` and is report-only: CI runs
`.ci/deadcode-report`, which prints what's new and passes either way. It runs
for `linux`, the only OS a release builds for.

```sh
.ci/deadcode-report        # what's new, report-only
.ci/test-deadcode-report   # the report's own cases
```

`.deadcode-allow` lists the findings to keep quiet about, one `<package>
<function>` per line. Rewrite it with `.ci/deadcode-report --list`, redirected
into the file.

## How it fits together

Ports and adapters, sized to a service this small rather than as a layer cake.

`internal/contact` is the middle. It holds the domain — `Submission`,
`Message`, `Validate` — and it declares the two things it needs from the
outside world as interfaces of its own: `Mailer` and `RateLimiter`. It imports
no adapter.

`internal/mail/smtp`, `internal/mail/mailgun` and `internal/ratelimit`
implement those interfaces and depend inward on `contact`, never the reverse.
`internal/config` is the only package that reads the environment.

`internal/server.Build` is the composition root. It is the one place that knows
both the ports and the adapters exist, and `mailerFor` in that file is the
whole of its knowledge about providers: adding a third means a case in that
switch and a package beside the other two, with nothing in `internal/contact`
changing.

The HTTP handler lives in `internal/contact` beside the domain rather than in a
transport package of its own. Splitting it out would divide the package by
pattern instead of by capability, and would cost more than it returns while
there is one transport.

## The contract

`api/openapi.yaml` describes the endpoint, and it is handwritten rather than
generated. Two tests hold the service to it, and both fail in either direction:

- `internal/server/openapi_test.go` provokes every documented response out of
  the real handler. A response the document describes that nothing produces
  fails just as loudly as a body that moved.
- `internal/server/openapi_request_test.go` reads the limits the request schema
  states and posts a field one character inside each bound and one character
  past it. Change a limit in the code without changing the document and it goes
  red.

The `redocly lint` command checks the document is valid OpenAPI, from the same
`package.json` script the pre-push hook and CI both run. That is the whole
point of the arrangement: the status table in the README quietly went years
missing three codes, because prose has no way of noticing.

The API reference page is `docs/index.html`, a static page that loads
Scalar from a CDN at a pinned version and reads `../api/openapi.yaml`. It sets
no proxy, so the "try it" requests go straight from the browser. CI publishes
it with the reports, which is why `scripts/build-docs.sh` copies the page and
the spec to the same relative paths they have in the repo. Preview it with any
static server from the repo root, for example `python3 -m http.server`, then
open `/docs/`. Raising the pinned version means loading the page and checking
the browser console is clean.

`bun run lint:api-security` runs Spectral with the OWASP API Security ruleset
over the same file, as its own CI job so a security finding and a validity
finding are told apart. Only the ruleset's errors fail it. A rule that is
switched off in `.spectral.yaml` carries a comment saying why, so a finding
that can't be fixed is a decision on the page rather than something nobody
noticed.

## The shape of a change

Write the test first, and write the outer one first.

```sh
go test ./...                     # unit, plus the adapters against local stubs
go test -tags=integration ./...   # the outer test, needs Docker
go test -tags=containertest ./... # the actual container, needs Docker and ko
```

The integration test starts Mailpit with testcontainers, posts real requests at
the real composition root, and asserts real messages arrived in the right
inboxes with the right `Reply-To`, subject and body. It is the one to trust.

Underneath it, every mail adapter is held to one shared contract in
[`internal/contact/mailertest`](internal/contact/mailertest). The `Mailer`
interface says a send returns an error; the contract says what that error is —
a typed `DeliveryError` naming the provider and the step it got to, with the
cause still reachable underneath. It runs against the SMTP adapter, the Mailgun
adapter, and the fake the handler tests use. Holding the fake to it is the
point: a fake that fails differently from the real thing makes tests pass for a
reason production does not reproduce.

The SMTP adapter is driven over a real socket against a stub that speaks the
protocol, so header encoding, the stripped line break and the lone dot in a
body are covered without Docker. What still needs Mailpit is the last claim,
and it is the one worth keeping: that a real mail server accepts what we
compose.

The code that reads what a stranger sends is fuzzed: the submission body and
its validation (`internal/contact`), the forwarding headers and trusted proxy
list (`internal/clientip`) and what reaches the log (`internal/logsafe`). A plain
`go test ./...` replays the seeds, the `f.Add` calls plus the files under each
package's `testdata/fuzz/`, so they run on every push. The fuzzing itself is a
separate pass that you run before a release or after touching one of those
parsers. Fuzzing takes one package and one target at a time:

```sh
scripts/go-in-docker.sh go test ./internal/contact -run='^$' -fuzz='^FuzzSubmissionBody$' -fuzztime=30s
```

The targets are `FuzzString`, `FuzzResolver`, `FuzzValidate` and
`FuzzSubmissionBody`. If it finds a crash, Go writes the input under
`testdata/fuzz/<target>/`. Fix the bug, then commit that file with the fix, so
the input stays a regression test.

Every new behaviour and every bug fix gets a test. Test behaviour at the
boundaries rather than private internals, and don't chase a coverage number.

If you already have a Mailpit running, point the test at it and it uses that
instead of starting one of its own:

```sh
MAILPIT_SMTP_ADDR=127.0.0.1:1025 MAILPIT_API_URL=http://127.0.0.1:8025 \
  go test -tags=integration ./...
```

That is how CI runs it, and the reason is worth knowing before you change it.
Testcontainers needs a Docker daemon _inside_ the job, and the only two ways to
give a job one are a privileged sidecar or a mount of the host's socket.
Neither is a trade worth making for a contact form, so the workflow runs
Mailpit as an ordinary service container and sets those two variables. The
assertions are the same either way. One difference to keep in mind: a shared
server keeps its messages between tests, so the test empties the mailbox first.

The integration test is behind a build tag so `go test ./...` stays fast. CI
runs both.

The container test, in `cmd/form-handler/container_test.go`, is a third and
thinner tier. Everything above proves the Go code works and never touches the
compiled binary — the shipped image has no Dockerfile, `ko` assembles it
(`.ko.yaml`), and this is the one test that runs it: builds it, starts it,
posts a real request, and runs `--healthcheck` against the real distroless
binary. It doesn't re-prove routing or header handling; the outer integration
test already does that, faster. It exists for what only the shipped artifact
can break — the entrypoint path (`/ko-app/form-handler`, not
`/form-handler`), whether the container still starts and answers when
configured purely by environment variables, and whether `--healthcheck` still
works inside the real image. Set `FORM_HANDLER_IMAGE` to point it at an
image already built, the same way `MAILPIT_SMTP_ADDR` points the integration
test at a Mailpit already running; left unset, it builds one itself with
`ko build --bare --local`.

## Decisions worth knowing

**A caught bot gets `202`, exactly like a real submission.** Same status, same
body. Telling it that the honeypot fired only teaches whoever wrote it which
field to leave alone next time. There is a test asserting the two responses are
byte-identical, because this is easy to break by adding a helpful error message.

**The visitor's address goes in `Reply-To`, never in `From`.** Sending as them
would fail SPF for their domain and land the whole thing in spam. The mail is
_from_ this service, _about_ them, and hitting reply still reaches them.

**Headers are stripped of line breaks before use.** A name containing `\r\n` is
someone trying to add their own headers — `Bcc:`, most likely — and a contact
form is a fine place to try it from.

**Origin is checked, not just answered.** Refusing the CORS header stops a
browser reading the response, but the request still arrived and would still have
sent mail. The check that matters is server-side.

**A form with no origins refuses everything.** Fail closed: an empty list is a
misconfiguration, and the safe reading of "nobody is allowed" is not "everybody
is". This is why `ALLOWED_ORIGINS` has no default.

**Each form gets its own mailer, not a shared one with a switch.** Choosing the
recipient per request would work right up until two forms were configured
alike, and then it would deliver somebody's job application to the marketing
inbox.

**The rate limiter is in memory and forgets on restart.** One instance, one job,
and per form. A shared store would be more moving parts than a contact form
justifies, and the worst case is that a restart forgives someone.

**`Validate` fails in exactly two ways, and the type says so.** `Rejection` is
an interface with an unexported method, so nothing outside `internal/contact`
can be one. The handler switches on both with no fallback branch — it used to
carry one for a third kind that could not happen, answering a status the spec
had no way to describe.

## Commits

[Conventional Commits](https://www.conventionalcommits.org), checked by
commitlint in the `commit-msg` hook and again over the whole branch in CI. This
is not fussiness for its own sake: those messages pick the next version number
and become the changelog. `feat:` takes the minor, `fix:` the patch, a
`BREAKING CHANGE:` footer the major, and a branch of only `docs:` and `chore:`
releases nothing.

Aim for one logical change per commit, each building and passing its tests on
its own. A refactor and the feature it made room for are two commits.

The body explains _why_. The diff already shows what.

## Pull requests

Branch, push, open a pull request, and let someone else merge it. Keep it small
enough that a human can actually read it — one reviewable change per pull
request. If you cannot say what it does in a sentence without "and", it is two
pull requests, and stacking them is fine: say in the description which one comes
first.

Link the issue it answers with `Closes #12` where there is one. If there is not
and the change is anything someone might later ask "why did this change?" about,
open the issue first — the issue says why and stays findable, while the pull
request only says how.

Tidy the history once CI is green and _before_ asking for a merge, never during
review: rewriting under a review in progress throws away the comments and the
reviewer's place in the diff. Squash fixups into what they were fixing, order
groundwork before the change it made room for, and push with
`--force-with-lease`.

## What CI checks

The same commands the hooks run, so a green pre-push means a green lint
stage: `gofmt` over the Go at commit, `golangci-lint` over the Go at push
(it type-checks whole packages, so scoping it to staged files would not
have made it any faster — the cost is the same whether it is paid once a
push or on every commit), Biome over the Markdown and the YAML and then
markdownlint over the Markdown, Biome over the JSON, `redocly lint` and
Spectral over the API description (at push only: they read the whole `apis`
list, so at commit they would judge files the commit doesn't contain), `go test`
with the
race detector, the integration test against a real Mailpit, a CodeQL pass, a
`ko build` to prove the image still assembles, and the container test running
that image for real.

Secret scanning is its own workflow, `gitleaks`, and the one that is never
skipped: no path filter, so a docs-only pull request is scanned like any other.
It builds the stub `Dockerfile` in `.ci/gitleaks/`, which pins the image by
tag and digest and exists so Dependabot can bump it, then scans the whole
history with `--redact` so a finding never reaches the log. The config is
`.gitleaks.toml`, which extends the upstream defaults. If a scan finds
something, treat it as leaked: revoke and rotate the credential before you do
anything to the history.

The dependency audit is CI's alone: `audit` runs `bun audit` and `govulncheck`
when a pull request touches the manifests, the lock file or Go code, and fails
only on advisories that pull request adds. No hook runs it, because a hook
can't compare against the base and would fail on advisories already on
`master`. To check by hand, run `bun audit` and `go tool govulncheck ./...`.

Prose gets two more jobs of its own. `mechanics` runs ltex-cli-plus for grammar
and spelling and fails the build, because those have a right answer. `style`
runs Vale for the house voice and mostly warns, because style advice that
blocks a merge teaches people to skip the hooks. Product names go in
`styles/config/vocabularies/House/accept.txt` and in `.ltex.json`, not in an
ignore comment — both files, because Vale and LTeX keep separate dictionaries
and neither reads the other.

`mechanics` is a required check, so it runs on every pull request. A required
check filtered by path never reports on the pull requests it skips, and they
can't merge. `scripts/test-required-checks.sh` guards that.

`scripts/vale.sh` runs Vale from a
[container image](https://github.com/alrayyes/vale) that carries both style
packages, so nothing downloads Vale or its styles. `.ci/vale/Dockerfile` is
the one place the image is pinned, and Dependabot bumps it there.

Both run at push as well, from the same scripts, so a pipeline should not be
the first place you learn about a misspelt product name. `mechanics` pulls
the image `.ci/ltex/Dockerfile` pins on first use, and a run takes about
ten seconds after that. At push, it checks only the Markdown in the
push, and all of it when `.ltex.json` or `scripts/lint-mechanics.sh` changed, so
a push with no prose never starts the JVM. CI, and `bun run lint:mechanics` by
hand, check every document. The pre-push jobs run in parallel, so it costs
roughly what the whole hook used to.

Biome decides Markdown layout and markdownlint judges what Biome
produced. If the two ever disagree, Biome wins and the markdownlint rule
comes off — two tools with an opinion about the same character is a hook that
fails twice and fixes nothing.

## Releases

Nobody picks a version, and you do not need to touch `CHANGELOG.md`.
[release-please](https://github.com/googleapis/release-please) reads the
Conventional Commits that land on `master` — `feat:` takes the minor, `fix:`
the patch, a `BREAKING CHANGE:` footer the major — and keeps a pull request
open carrying the next version and the changelog entry it would write. A batch
of only `docs:` and `chore:` releases nothing, which is the intent, and until
you merge that pull request nothing is released at all.

Merging it tags the release and publishes the notes.
[goreleaser](https://goreleaser.com) then builds the Linux binaries and
attaches them, and `ko` pushes the image. Neither does the other's job:
release-please owns the version, the notes and `CHANGELOG.md`, and goreleaser
is told to leave all three alone.

That happens in one workflow rather than two, because a tag pushed with
`GITHUB_TOKEN` starts no further workflow run — GitHub refuses, to stop
recursive runs. So the build is a second job in the same run, gated on
release-please saying it created a release.

**Merge with a squash.** The squash commit is what release-please reads. GitHub
titles it with the pull request title when the branch has several commits and
with the commit's own subject when it has one, so both have to be Conventional
Commits. commitlint checks the commits and the `pr-title` check the title.

```sh
gh pr merge <n> --squash --delete-branch
```

A merge commit would put the title into the commit body, and release-please
would then count that merge commit and the branch commits as separate changes,
writing every line of the changelog twice. A squash lands one commit, so one
entry. The commits inside a pull request still matter for review, since each
builds and passes on its own, but they do not reach `master`.

The current version lives in `.release-please-manifest.json`. That is the file
to correct by hand if a release goes wrong, not the tag. To release a version
nobody's commits add up to, put a `Release-As: 1.2.3` footer on a commit.

If duplicates do reach a release pull request, edit `CHANGELOG.md` on that
branch before merging it. release-please only appends, so a correction there
survives.

Two things this needs from repository settings, and both are easy to lose.
**GitHub Actions has to be allowed to create pull requests** (Settings →
Actions → General), or release-please has nowhere to put the release. And the
release pull request passes the same required checks as any other before anyone
can merge it.

Dependency updates come from Dependabot — Go modules, the actions, the
JavaScript tooling and the gitleaks image, grouped weekly — and merge
themselves once every required check is green. Two pins it cannot see are
updated by hand: the distroless base in `.ko.yaml` and the Mailpit image the
integration test uses.

## Security

Found a security problem? [Report it
privately](https://github.com/alrayyes/form-handler/security/advisories/new)
rather than as an issue. See [SECURITY.md](SECURITY.md).
