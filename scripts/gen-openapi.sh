#!/bin/sh
# Usage: SWAG=<swag> OPENAPI3=<openapi3> OAPI_CODEGEN=<oapi-codegen> gen-openapi.sh
# Generates api/openapi.json from the annotations in internal/handler, and
# the client in sdk/ from that document. `make gen` runs it.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
# The directory of openapi.go first; the others hold types the annotations name.
"$SWAG" init --quiet -d internal/handler,internal/model -g openapi.go --requiredByDefault --outputTypes json -o "$tmp"
"$OPENAPI3" <"$tmp/swagger.json" >"$tmp/openapi.json"
"$OAPI_CODEGEN" -config sdk/oapi-codegen.yaml -o "$tmp/client.gen.go" "$tmp/openapi.json"
mkdir -p api
cp "$tmp/openapi.json" api/openapi.json
cp "$tmp/client.gen.go" sdk/client.gen.go
