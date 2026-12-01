#!/bin/sh
# Runs Vale from the image .github/vale/Dockerfile pins, with the repository
# mounted read-only. The image carries the Google and proselint styles, so the
# run needs no network once Docker has pulled it.
set -eu
cd "$(dirname "$0")/.."
image=$(sed -n 's/^FROM //p' .github/vale/Dockerfile)
exec docker run --rm --network=none --read-only --cap-drop=ALL \
  --security-opt=no-new-privileges --user "$(id -u):$(id -g)" \
  --volume "$PWD:/work:ro" --workdir /work "$image" "$@"
