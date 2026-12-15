#!/bin/sh
# Fails when deadcode finds a function no program reaches, either with tests
# as roots or without them (code only tests use is suspect too). The few
# kept on purpose are listed, with reasons, in scripts/deadcode-allow.txt.
set -eu
DEADCODE=${DEADCODE:-go run golang.org/x/tools/cmd/deadcode@v0.53.0}
allow=$(dirname "$0")/deadcode-allow.txt
patterns=$(mktemp)
trap 'rm -f "$patterns"' EXIT
grep -v -e '^#' -e '^$' "$allow" >"$patterns"
found=$({
	$DEADCODE -tags nodynamic -test ./...
	$DEADCODE -tags nodynamic ./...
} | sort -u | grep -v -E -f "$patterns" || true)
if [ -n "$found" ]; then
	echo "Unreachable code (delete it, or add a reasoned line to $allow):"
	echo "$found"
	exit 1
fi
