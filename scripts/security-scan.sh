#!/bin/sh
# Looks for known vulnerabilities with Trivy, the way the Security scan
# workflow does. Needs trivy, jq and, for images, docker.
#   security-scan.sh lockfiles [image ...]
# "lockfiles" is every lockfile in the repository, with development
# dependencies; an image is one in the local Docker. The pnpm that
# client/package.json pins is always scanned too.
# Fails on a high or critical finding that has a fix, on an operating system
# past its end of life, and when a scan could not run. Shows the rest.
# Exceptions: .trivyignore.yaml (CONTRIBUTING.md "Vulnerability scan").
set -eu
cd "$(dirname "$0")/.."

export TRIVY_SCANNERS=vuln TRIVY_IGNOREFILE=.trivyignore.yaml TRIVY_QUIET=true
export TRIVY_DISABLE_TELEMETRY=true TRIVY_SKIP_VERSION_CHECK=true
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Trivy downloads the database when its own is a day old, but takes an old one
# from the registry without a word.
trivy image --config '' --download-db-only
trivy version --config '' --format json >"$tmp/version.json"
if ! jq -e '.VulnerabilityDB.UpdatedAt[:19] + "Z" | fromdate > now - 86400' "$tmp/version.json" >/dev/null; then
	echo "::error::The vulnerability database is missing or more than a day old."
	exit 1
fi

# Trivy passes over what it can't read, so check that it read it.
read_all() {
	if [ "$1" = lockfiles ]; then
		jq -r '.Results[]? | select(.Packages) | .Target' "$tmp/report.json" >"$tmp/read"
		git ls-files -- '*.lock' '*-lock.yaml' '*-lock.json' ':(glob)**/go.mod' >"$tmp/lockfiles"
		[ -s "$tmp/lockfiles" ] && ! grep -vxFf "$tmp/read" "$tmp/lockfiles"
	elif [ "$1" = pnpm ]; then
		jq -e 'any(.Results[]?.Packages[]?; .Name == "pnpm")' "$tmp/report.json" >/dev/null
	else
		jq -e '.Metadata.OS.Family and ([.Results[]? | select(.Packages) | .Class] | contains(["os-pkgs", "lang-pkgs"]))' \
			"$tmp/report.json" >/dev/null
	fi
}

# Trivy reads only the packages of pnpm-lock.yaml, not the pnpm that is pinned
# in the YAML document before them, so give it that one as an npm lockfile.
mkdir "$tmp/pnpm"
jq '.packageManager | capture("^pnpm@(?<version>[^+]+)") | {lockfileVersion: 3, packages: {"node_modules/pnpm": .}}' \
	client/package.json >"$tmp/pnpm/package-lock.json"

[ $# -gt 0 ] || set -- lockfiles
set -- pnpm "$@"
status=0
for target; do
	if [ "$target" = lockfiles ]; then
		set -- fs --include-dev-deps --skip-dirs '**/node_modules' .
	elif [ "$target" = pnpm ]; then
		set -- fs "$tmp/pnpm"
	else
		set -- image --image-src docker "$target"
	fi
	trivy "$@" --config '' --skip-db-update --show-suppressed --format json --output "$tmp/report.json"
	if ! read_all "$target"; then
		echo "::error::Trivy did not read all of $target."
		status=1
	fi
	{
		printf '### %s\n\n```\n' "$target"
		trivy convert --config '' --show-suppressed --format table "$tmp/report.json"
		printf '```\n'
	} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
	if ! TRIVY_EXIT_ON_EOL=1 trivy "$@" --config '' --skip-db-update --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 >"$tmp/blocking"; then
		cat "$tmp/blocking"
		echo "::error::$target: fix the findings above, or its operating system is past its end of life (CONTRIBUTING.md \"Vulnerability scan\")."
		status=1
	fi
done
exit "$status"
