#!/bin/sh
# Acts on a finished nightly run of a workflow: starts it again when no
# runner was free, opens or updates the issue when it failed or could not be
# started again, and closes the issue when it passed.
#
#   scripts/nightly-report.sh <jobs.json>
#
# Needs gh, Go, GH_REPO, ATTEMPT (from 1), RUN_URL, GITHUB_SHA and GITHUB_REF_NAME.
# WORKFLOW and TITLE name the workflow and its issue; without them, macos.yml's.
set -eu
jobs="${1:?usage: scripts/nightly-report.sh <jobs.json>}"
workflow=${WORKFLOW:-macos.yml}
title=${TITLE:-Nightly macOS and iOS run failed}
details=$(mktemp)
trap 'rm -f "$details"' EXIT

verdict=$(go run ./cmd/cadenza-check nightly -jobs "$jobs" -attempt "$ATTEMPT" -details "$details")
echo "$verdict"
cat "$details"

if [ "$verdict" = verdict=retry ]; then
  if gh workflow run "$workflow" --ref "$GITHUB_REF_NAME" -f attempt="$((ATTEMPT + 1))"; then exit 0; fi
  # No later attempt will report this night, so the issue has to.
  echo "- It could not be started again." >>"$details"
fi
issue=$(gh issue list --state open --search "in:title \"$title\"" --json number --jq '.[0].number // empty')
if [ "$verdict" = verdict=passed ]; then
  [ -z "$issue" ] || gh issue close "$issue" --comment "[This nightly run]($RUN_URL) passed on $GITHUB_SHA."
  exit 0
fi
body="$(printf '[Run](%s) on %s:\n\n' "$RUN_URL" "$GITHUB_SHA"; cat "$details")"
if [ -n "$issue" ]; then
  gh issue comment "$issue" --body "$body"
else
  gh issue create --title "$title" --body "$body"
fi
