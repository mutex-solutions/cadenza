#!/bin/sh
# Deploys a Cadenza version on the hosted VM:  ./deploy.sh v0.2.4
#
# Only one server may use a database at a time: live updates are put in order
# inside the server process, and the server holds a Postgres advisory lock for
# as long as it runs. A new server started next to the old one would refuse to
# start, so this script stops the old one first and then starts the new one.
# Never use blue-green or overlapping rolling deploys. Apps reconnect and catch
# up on their own after the few seconds of downtime.
#
# Rollback is the same command with the previous tag.
set -eu

tag=${1:?usage: deploy.sh <image tag, e.g. v0.2.4>}
health_url=${CADENZA_HEALTH_URL:-https://cadenza-api.mutex.solutions/healthz}
wait_seconds=${CADENZA_HEALTH_WAIT:-90}

cd "$(dirname "$0")"
export CADENZA_IMAGE_TAG="$tag"

echo "pulling ghcr.io/mutex-solutions/cadenza:$tag"
docker compose pull cadenza

echo "stopping the running server (it finishes open requests first)"
docker compose stop cadenza

echo "starting $tag"
docker compose up -d --no-deps cadenza

echo "waiting up to ${wait_seconds}s for $health_url"
i=0
while [ "$i" -lt "$wait_seconds" ]; do
	if curl -fsS --max-time 5 "$health_url" >/dev/null 2>&1; then
		echo "healthy: $(curl -fsS --max-time 5 "$health_url")"
		docker compose ps cadenza
		exit 0
	fi
	i=$((i + 3))
	sleep 3
done

echo "not healthy after ${wait_seconds}s; last log lines:" >&2
docker compose logs --tail 50 cadenza >&2
echo "roll back with: $0 <previous tag>" >&2
exit 1
