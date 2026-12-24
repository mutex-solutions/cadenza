#!/bin/sh
# Prints true when a tag has a public GitHub release, false when it has none
# or only a draft, and fails when GitHub doesn't say.
#
#   sh scripts/release-is-public.sh v1.2.3
set -eu

tag=$1
repo=${GITHUB_REPOSITORY:-mutex-solutions/cadenza}

# This lookup never finds a draft.
if answer=$(gh api "repos/$repo/releases/tags/$tag" --jq .id 2>&1); then
	echo true
	exit 0
fi
case "$answer" in
*"(HTTP 404)"*) echo false ;;
*)
	echo "::error::Could not ask GitHub about a release of $tag: $answer" >&2
	exit 1
	;;
esac
