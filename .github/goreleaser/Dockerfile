# Not built into anything shipped. It exists so Dependabot's docker ecosystem,
# which reads Dockerfiles, can bump the goreleaser tag and digest, and so the
# hook and CI run `goreleaser check` from this one pin (scripts/hook-tool.sh).
# release.yml installs the same version through goreleaser-action; keep the two
# tags together when this moves.
FROM ghcr.io/goreleaser/goreleaser:v2.17.1@sha256:1098a0be4da1780f9616a85f4c5050447b53e3e74804d8017ec1e2bbb1fb697a
