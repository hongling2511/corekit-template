#!/bin/sh
# Usage: gen-errcodes.sh <output>
# Run from internal/errcode (go generate does). Exports the error codes as
# Markdown, replacing <output> only when the export succeeds.
set -eu
out=${1:?usage: gen-errcodes.sh <output>}
tmp=$(mktemp "$out.XXXXXX")
trap 'rm -f "$tmp"' EXIT
go run ../../cmd/app errcodes --log.level=warn >"$tmp"
chmod 644 "$tmp"
mv "$tmp" "$out"
