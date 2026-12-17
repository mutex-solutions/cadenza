#!/bin/sh
# Checks that every third-party action in .github/workflows and
# .github/actions is pinned to a full 40-character commit SHA. Local actions
# (./.github/...) are allowed.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
bad=$(grep -RhoE 'uses:[[:space:]]+[^./][^[:space:]#]+@[^[:space:]#]+' "$root/.github/workflows" "$root/.github/actions" |
	grep -vE '@[0-9a-f]{40}$' || true)
if [ -n "$bad" ]; then
	echo "Actions not pinned to a commit SHA:" >&2
	printf '%s\n' "$bad" >&2
	exit 1
fi
echo "all workflow actions are pinned to commit SHAs"
