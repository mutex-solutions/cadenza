#!/bin/sh
# Says where a release tag belongs among the releases that are out, as
# `key=value` lines for $GITHUB_OUTPUT:
#
#   TAG=v0.3.6 sh scripts/release-line.sh
#   branch=release/v0.3   the release branch the tag must be on
#   newest=false          no release is newer, candidates included: testers get its phone builds
#   latest=false          stable, and no stable release is newer: moves Latest, the `latest` images and Homebrew
#
# A patch for an older line (v0.3.6 once v0.4.0 is out) is neither: it must not
# move anyone back. While v0.4.0-rc.1 is out, v0.3.6 is latest but not newest. Needs gh, with GH_TOKEN and GITHUB_REPOSITORY.
set -eu
tag=${TAG:?set TAG}
repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is not set}
if ! printf '%s' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$'; then
	echo "::error::Expected a release tag like v0.4.0 or v0.4.0-rc.1, got '$tag'." >&2
	exit 1
fi
version=${tag#v}
core=${version%%-*}

published=$(gh api --paginate "repos/$repo/releases?per_page=100" \
	--jq '.[] | select(.draft | not) | .tag_name') || {
	echo "::error::Could not list the releases of $repo." >&2
	exit 1
}
stable=$(printf '%s\n' "$published" | sed -n -E 's/^v([0-9]+\.[0-9]+\.[0-9]+)$/\1/p')
all=$(printf '%s\n' "$published" | sed -n -E 's/^v([0-9]+\.[0-9]+\.[0-9]+)(-.*)?$/\1/p')
# highest <versions>: whether this tag's version is not before any of them.
highest() { [ "$(printf '%s\n%s\n' "$1" "$core" | sort -V | tail -n 1)" = "$core" ]; }

newest=false
latest=false
if highest "$all"; then newest=true; fi
if [ "$version" = "$core" ]; then
	if highest "$stable"; then latest=true; fi
elif printf '%s\n' "$stable" | grep -Fqx "$core"; then
	newest=false # a candidate comes before its own release
fi
echo "branch=release/v${core%.*}"
echo "newest=$newest"
echo "latest=$latest"
