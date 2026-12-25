#!/usr/bin/env bash
# Move go.mod, and every golang: image pin on the same release, to the latest
# patch of go.mod's minor. Dependabot moves neither the `go` line nor an image
# named in a script. A new minor is a decision, so it isn't taken here.
# Prints the new version, or nothing when there's nothing to do.
set -euo pipefail

current=$(awk '$1 == "go" {print $2}' go.mod)
minor=${current%.*}
[[ $current == *.*.* ]] || minor=$current

latest=$(curl -fsSL 'https://go.dev/dl/?mode=json' |
	jq -r --arg p "go$minor." 'first(.[] | select(.stable and (.version | startswith($p))) | .version) // empty')
if [ -z "$latest" ]; then
	echo "Go $minor is no longer supported: move go.mod to a newer minor" >&2
	exit 1
fi
latest=${latest#go}
[ "$latest" != "$current" ] || exit 0

sed -i "s/^go $current\$/go $latest/" go.mod

# Any patch of the minor: images often run ahead of go.mod. A tag already on
# the new release is resolved again too, so no two pins of it differ.
tag="golang:${minor//./\\.}\\.[0-9]+"
literal="go-version: *[\"']?${minor//./\\.}\\.[0-9]+"
# The files check-image-pins.sh reads, so not prose, and not its own examples.
files=(. ':!*.md' ':!openspec' ':!scripts/test-*' ':!scripts/check-image-pins.sh')

# No match is fine: grep's exit 1 isn't a failure here.
matching() { git grep -lE "$1" -- "${files[@]}" || [ $? = 1 ]; }

pin="$tag(-[a-z0-9.-]+)?@sha256:[0-9a-f]{64}"
matching "$pin" | while read -r file; do
	grep -oE "$pin" "$file" | sort -u | while read -r ref; do
		name=${ref%@*}
		variant=${name#golang:}
		variant=${variant#"${variant%%-*}"}
		image="golang:$latest$variant"
		digest=$(docker buildx imagetools inspect "$image" --format '{{.Manifest.Digest}}')
		sed -i "s|$ref|$image@$digest|g" "$file"
	done
done

# Then what's written without a digest.
matching "$tag|$literal" | while read -r file; do
	sed -i -E "s/$tag/golang:$latest/g; s/(go-version: *[\"']?)${minor//./\\.}\\.[0-9]+/\\1$latest/g" "$file"
done

echo "$latest"
