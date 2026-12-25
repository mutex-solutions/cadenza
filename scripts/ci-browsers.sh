#!/bin/sh
# ci-browsers.sh <browser…>: Playwright's browsers and their system packages for a CI job, from the folder of the
# package that has Playwright. The system packages come through apt, which is sometimes slow enough to use up the
# whole job: each try has a limit of its own, and a second try follows the first.
set -eu
limit=${BROWSERS_LIMIT:-150}
try=1
# As root, so that the limit also ends apt and not only the program that started it.
until sudo timeout "$limit" "$(command -v node)" node_modules/@playwright/test/cli.js install-deps "$@"; do
  if [ "$try" = 2 ]; then
    echo "The system packages for $* did not install in two tries of $limit seconds." >&2
    exit 1
  fi
  echo "::warning::The system packages for $* did not install in $limit seconds; trying once more."
  # A try that was ended can leave a package half set up.
  sudo dpkg --configure -a || true
  try=2
done
pnpm exec playwright install --only-shell "$@"
