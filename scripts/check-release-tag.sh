#!/bin/sh
# Checks that a release workflow's tag is a real tag ref in this repository and,
# when given, resolves through annotated tags to the expected commit. Used by
# deploy-hosted and the Android release workflows before they trust a
# workflow_run's head_branch.
#
#   TAG=v0.2.4 EXPECTED_SHA=<commit> sh scripts/check-release-tag.sh
set -eu

tag=${TAG:?set TAG}
expected=${EXPECTED_SHA:-}
repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is not set}

case "$tag" in
v*) ;;
*) echo "::error::Expected a release tag like v0.2.4, got '$tag'."; exit 1 ;;
esac
if ! printf '%s' "$tag" | grep -Eq '^[A-Za-z0-9._-]+$'; then
	echo "::error::Refusing a tag with unexpected characters: $tag"
	exit 1
fi
ref=$(gh api "repos/$repo/git/ref/tags/$tag") || {
	echo "::error::Tag $tag does not exist in $repo." >&2
	exit 1
}
type=$(printf '%s' "$ref" | jq -r '.object.type')
sha=$(printf '%s' "$ref" | jq -r '.object.sha')
while [ "$type" = tag ]; do
	obj=$(gh api "repos/$repo/git/tags/$sha") || {
		echo "::error::Could not read the tag object for $tag." >&2
		exit 1
	}
	type=$(printf '%s' "$obj" | jq -r '.object.type')
	sha=$(printf '%s' "$obj" | jq -r '.object.sha')
done
if [ "$type" != commit ]; then
	echo "::error::Tag $tag does not point to a commit." >&2
	exit 1
fi
if [ -n "$expected" ] && [ "$sha" != "$expected" ]; then
	echo "::error::Tag $tag points to $sha, not the triggering commit $expected; refusing." >&2
	exit 1
fi
if [ -n "${GITHUB_OUTPUT:-}" ]; then
	echo "sha=$sha" >> "$GITHUB_OUTPUT"
fi
