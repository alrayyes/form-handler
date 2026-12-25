# Not built into anything shipped. It exists so Dependabot's docker ecosystem,
# which reads Dockerfiles, can bump the goreleaser tag and digest, and so the
# hook and CI run `goreleaser check` from this one pin (scripts/hook-tool.sh).
# release.yml installs the same version through goreleaser-action; keep the two
# tags together when this moves.
FROM ghcr.io/goreleaser/goreleaser:v2.20.7@sha256:c489b310547c51db587a9dee3650d5129b5a63ba10c11d61b96ec30e7d1b96e6
