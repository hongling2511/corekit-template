#!/usr/bin/env bash
# Renames the program: bootstrap.Name, and the prefix of its environment
# variables wherever it is written out (tests, configs, docs, the Helm chart
# and the manifests).
# Usage: bash scripts/rename.sh <name>   such as shop, or order-service
set -euo pipefail
cd "$(dirname "$0")/.."

new=${1:-}
[[ $new =~ ^[a-z][a-z0-9]*(-[a-z0-9]+)*$ ]] || { echo "usage: rename.sh <name>: lower-case letters, digits and single hyphens" >&2; exit 1; }
options=internal/bootstrap/options.go
old=$(sed -n 's/^const Name = "\(.*\)"$/\1/p' "$options")
[[ -n $old ]] || { echo "no const Name in $options" >&2; exit 1; }

prefix() { tr 'a-z-' 'A-Z_' <<<"$1"; } # as corekit's app.New derives it
from=$(prefix "$old") to=$(prefix "$new")
# -i.bak and [[:<:]]-free patterns: GNU and BSD sed alike.
edit() { sed -i.bak "$1" "$2" && rm "$2.bak"; }

edit "s/^const Name = \"$old\"\$/const Name = \"$new\"/" "$options"
edit "s/^envPrefix: $from\$/envPrefix: $to/" deploy/helm/app/values.yaml
grep -rlE "(^|[^A-Za-z0-9_])${from}_" --exclude-dir=.git --exclude-dir=bin . | while IFS= read -r f; do
  edit "s/^${from}_/${to}_/; s/\([^A-Za-z0-9_]\)${from}_/\1${to}_/g" "$f"
done
echo "renamed $old to $new: environment variables start with ${to}_"
