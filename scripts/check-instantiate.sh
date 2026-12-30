#!/usr/bin/env bash
# Makes a new project from the committed state of this template, as `gonew`
# does for a user, renames it, checks that generating its code changes
# nothing, and runs its lint, tests and build.
# Usage: scripts/check-instantiate.sh [target...]   (default: lint test build)
set -euo pipefail

gonew=golang.org/x/tools/cmd/gonew@v0.52.0
template=$(go list -m)
version=v0.0.0
new=example.com/acme/shop

root=$(git rev-parse --show-toplevel)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# A module proxy in a directory, holding HEAD as version $version.
at=$work/proxy/$template/@v
mkdir -p "$at"
git -C "$root" archive --format=zip --prefix="$template@$version/" -o "$at/$version.zip" HEAD
git -C "$root" show HEAD:go.mod >"$at/$version.mod"
echo "{\"Version\":\"$version\"}" >"$at/$version.info"

cd "$work"
# A module cache of its own: HEAD changes, $version does not.
env GOPROXY="file://$work/proxy,$(go env GOPROXY)" GONOSUMDB="$template" GOFLAGS=-modcacherw \
  GOMODCACHE="$work/modcache" go run "$gonew" "$template@$version" "$new" shop
cd shop

[[ $(go list -m) == "$new" ]] || { echo "go.mod still names $(go list -m)" >&2; exit 1; }
if grep -rn --include='*.go' --include=go.mod "\"$template" .; then
  echo "the template's module path is left in the new project" >&2
  exit 1
fi
bash scripts/rename.sh order-service
if grep -rn --exclude-dir=.git "\bAPP_" .; then
  echo "the template's environment prefix is left in the new project" >&2
  exit 1
fi
git init -q . # the linters and the build stamp expect a repository
if [[ -d $root/bin ]]; then ln -s "$root/bin" bin; fi # the tools already built
[[ $# -gt 0 ]] || set -- lint test build
git add -A # what `make gen` must leave as it is
make gen
if ! git diff --exit-code || [[ -n $(git ls-files --others --exclude-standard) ]]; then
  echo "make gen changes the new project" >&2
  git status --short >&2
  exit 1
fi
make "$@"
