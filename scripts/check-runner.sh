#!/usr/bin/env bash
# Builds the image of the ACK deployment runner and checks that its tools run
# and that check-job.sh lets through only this repository's deploys and
# releases.
# Usage: bash scripts/check-runner.sh [docker build option...]
set -euo pipefail
cd "$(dirname "$0")/.."

image=runner:check
docker build -t "$image" "$@" deploy/ack/runner
docker run --rm "$image" bash -ec 'helm version --short; crane version; id -un | grep -qx runner'

check() { # want ref
  local got=pass
  docker run --rm -e ALLOWED_REPOSITORY=acme/shop -e GITHUB_WORKFLOW_REF="$2" "$image" /opt/runner/check-job.sh >/dev/null || got=refuse
  [[ $got == "$1" ]] || { echo "FAIL: '$2': $got, want $1" >&2; exit 1; }
}
workflows=acme/shop/.github/workflows
check pass "$workflows/deploy.yml@refs/heads/main"
check pass "$workflows/release.yml@refs/tags/v1.2.3"
check refuse "$workflows/deploy.yml@refs/heads/other"
check refuse "$workflows/deploy.yml@refs/tags/v1.2.3"
check refuse "$workflows/release.yml@refs/heads/main"
check refuse "$workflows/ci.yml@refs/pull/1/merge"
check refuse "$workflows/ci.yml@refs/heads/main"
check refuse "evil/shop/.github/workflows/deploy.yml@refs/heads/main"
check refuse ""
echo "OK: the runner image"
