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
# YAML can also write a key on a line of its own: "? uses", its value after it;
# with a tag or an anchor before it; or in double quotes with \ for a letter.
# No workflow needs these, so none is read: each is refused.
mark="([&!][^[:space:]]*[[:space:]]+)*"
key="(^[[:space:]-]*|[{,][[:space:]]*)"
apart=$(grep -RhE "^[[:space:]-]*$mark[\"']?uses[\"']?[[:space:]]*(#.*)?\$|(^|[[:space:]{,])\?[[:space:]]+$mark[\"']?uses[\"']?([[:space:]:,}]|\$)|^[[:space:]-]*\?[[:space:]]*(#.*)?\$|$key$mark\"[^\"]*\\\\[^\"]*\"[[:space:]]*:|$key\?[[:space:]]+$mark\"[^\"]*\\\\" \
	"$root/.github/workflows" "$root/.github/actions" || true)
bad=$(printf '%s\n' "$uses" |
	grep -vE '^\./|^docker://[^@]+@sha256:[0-9a-f]{64}$|^[^:@]+@[0-9a-f]{40}$' || true)
if [ -n "$bad$apart" ]; then
	echo "Not pinned to a commit SHA or an image digest:" >&2
	printf '%s\n' "$bad" "$apart" | grep . >&2
	exit 1
fi
echo "all workflow actions are pinned"
