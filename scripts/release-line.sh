#!/bin/sh
# Says where a release tag belongs among the releases that are out, as
# `key=value` lines for $GITHUB_OUTPUT:
#
#   TAG=v0.3.6 sh scripts/release-line.sh
#   branch=release/v0.3   the release branch the tag must be on
#   newest=false          no stable release is newer: testers get its phone builds
#   latest=false          newest, and stable: moves Latest, the `latest` images and the Homebrew tap
#
# A patch for an older line (v0.3.6 once v0.4.0 is out) is neither: it must not
# move anyone back. Needs gh, with GH_TOKEN and GITHUB_REPOSITORY.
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
	--jq '.[] | select((.draft or .prerelease) | not) | .tag_name') || {
	echo "::error::Could not list the releases of $repo." >&2
	exit 1
}
highest=$(printf '%s\n' "$published" | sed -n -E 's/^v([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' | sort -V | tail -n 1)

newest=false
if [ "$(printf '%s\n%s\n' "${highest:-0.0.0}" "$core" | sort -V | tail -n 1)" = "$core" ]; then
	newest=true
fi
latest=$newest
if [ "$version" != "$core" ]; then
	latest=false
	# A candidate comes before its own release.
	if [ "$core" = "$highest" ]; then newest=false; fi
fi
echo "branch=release/v${core%.*}"
echo "newest=$newest"
echo "latest=$latest"
