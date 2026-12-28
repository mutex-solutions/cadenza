#!/bin/sh
# Checks that everything a workflow or an action of this repository "uses" is
# pinned: an action to a full 40-character commit SHA, a docker:// image to its
# sha256 digest. Local actions (./.github/...) are allowed.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
# The value of every "uses" outside a comment. One on the next line does not
# count as pinned.
uses=$(grep -RhvE '^[[:space:]]*#' "$root/.github/workflows" "$root/.github/actions" |
	grep -oE "(^|[[:space:]{,])[\"']?uses[\"']?[[:space:]]*:[[:space:]]*[^[:space:],}]*" |
	sed -E "s/^[^:]*:[[:space:]]*//; s/^[\"'](.*)[\"']\$/\\1/; s/^\$/uses: with its value on the next line/")
bad=$(printf '%s\n' "$uses" |
	grep -vE '^\./|^docker://[^@]+@sha256:[0-9a-f]{64}$|^[^:@]+@[0-9a-f]{40}$' || true)
if [ -n "$bad" ]; then
	echo "Not pinned to a commit SHA or an image digest:" >&2
	printf '%s\n' "$bad" >&2
	exit 1
fi
echo "all workflow actions are pinned"
