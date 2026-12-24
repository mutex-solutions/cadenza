#!/bin/sh
# Self-hosted Public mode test stack: cadenza-server from this checkout in
# Public mode on Postgres, with Keycloak for company SSO and Mailpit catching
# email (deploy/test-modes/public/compose.yml), seeded through the real CLI
# and API, with a second account (bob, through SSO) and an invite by email.
#
#   scripts/modes/public.sh [up]    build, start, seed, print the URLs
#   scripts/modes/public.sh start   start again on the kept data (after down)
#   scripts/modes/public.sh down    stop the server and the containers (keeps the data)
#   scripts/modes/public.sh clean   stop and delete the data and volumes
#
# Ports (127.0.0.1): server 18490, Postgres 15490, Keycloak 18491,
# SMTP 18493, Mailpit 18494. The Keycloak client is set up for port 18490.
set -eu
. "$(dirname "$0")/lib.sh"

mode=public
port=18490
kc="http://localhost:18491"
mailpit="http://localhost:18494"
compose="docker compose -f $root/deploy/test-modes/public/compose.yml"
state=$(state_dir $mode)

# verify_owner_email <state>: open the verification link Mailpit caught, as the owner would.
verify_owner_email() {
  token=""
  for _ in $(seq 1 30); do
    token=$(curl -sf "http://localhost:18494/api/v1/search?query=to:owner@acme.dev" | python3 -I -c '
import json, re, sys, urllib.request
d = json.load(sys.stdin)
for m in d.get("messages", []):
    if "Verify your email" not in m.get("Subject", ""):
        continue
    with urllib.request.urlopen("http://localhost:18494/api/v1/message/" + m["ID"]) as r:
        text = json.load(r).get("Text", "")
    hit = re.search(r"#token=([A-Za-z0-9_-]+)", text)
    if hit:
        print(hit.group(1))
        break
' 2>/dev/null || true)
    [ -n "$token" ] && break
    sleep 1
  done
  [ -n "$token" ] || die "no email verification link for owner@acme.dev in Mailpit"
  api "$1" POST /api/v1/auth/email/verify "{\"token\":\"$token\"}" >/dev/null
}

up() {
  [ ! -f "$state/stack.json" ] || die "already seeded: scripts/modes/public.sh clean first, or scripts/modes/public.sh start"
  build
  start
  token=$(setup_token <"$state/server.log")
  owner_setup "$state" "" "$token"
  say "Owner email, sign-in methods and company SSO (Keycloak realm cadenza)"
  api "$state" POST /api/v1/auth/email-address '{"email":"owner@acme.dev"}' >/dev/null
  verify_owner_email "$state"
  api "$state" POST /api/v1/auth/settings "$(sso_settings)" >/dev/null
  seed "$state"
  say "Second account: bob@acme.dev signs in through Keycloak"
  put_cred "$state" KEYCLOAK_ALICE_PASSWORD alice-harness-password
  put_cred "$state" KEYCLOAK_BOB_PASSWORD bob-harness-password
  printf 'bob-harness-password' >"$state/.bob"
  bob=$(python3 -I "$root/scripts/modes/sso-signin.py" "http://localhost:$port" bob "$state/.bob")
  rm -f "$state/.bob"
  put_cred "$state" BOB_TOKEN "$bob"
  say "Invite carol@acme.dev by email (lands in Mailpit)"
  api "$state" POST /api/v1/invites '{"email":"carol@acme.dev"}' >/dev/null
  summary "$state" $mode \
    "Mailpit      $mailpit   (every email the server sends)" \
    "Keycloak     $kc/realms/cadenza/account   (alice: admin group, bob: member)" \
    "Owner email  owner@acme.dev"
}

# start: the containers and the server on the kept data.
start() {
  say "Start Postgres, Keycloak and Mailpit"
  $compose up -d --wait postgres mailpit >/dev/null 2>&1
  $compose up -d keycloak >/dev/null 2>&1
  for _ in $(seq 1 120); do curl -sf http://localhost:18492/health/ready >/dev/null 2>&1 && break; sleep 1; done
  curl -sf http://localhost:18492/health/ready >/dev/null || die "Keycloak did not get ready"
  say "Start cadenza-server (Public mode, Postgres) on port $port"
  printf 'http://localhost:%s' "$port" >"$state/api_url"
  printf 'http://localhost:%s' "$port" >"$state/web_url"
  CADENZA_MODE=public CADENZA_ADDR="127.0.0.1:$port" CADENZA_PUBLIC_URL="http://localhost:$port" \
    CADENZA_DATA_DIR="$state/data" CADENZA_DATABASE='postgres://cadenza:harness@127.0.0.1:15490/cadenza?sslmode=disable' \
    CADENZA_SMTP_URL=smtp://127.0.0.1:18493 CADENZA_SMTP_FROM=cadenza@localhost CADENZA_SSO_ALLOW_HTTP=1 CADENZA_SSO_ALLOW_LOOPBACK=1 \
    start_server "$state" "$port"
}

# sso_settings: passkeys, email links and Keycloak; no passwords (Public mode).
sso_settings() {
  cat <<EOF
{"passkey":true,"email_link":true,"password":false,"sso":{"on":true,"name":"Acme SSO",
 "issuer":"$kc/realms/cadenza","client_id":"cadenza","client_secret":"cadenza-harness-secret",
 "domains":["acme.dev"],"admin_group":"cadenza-admins"}}
EOF
}

case "${1:-up}" in
up) up ;;
start) start && summary "$state" $mode ;;
down) stop_server "$state" && $compose stop >/dev/null 2>&1 && say "stopped (data kept)" ;;
clean) stop_server "$state" && $compose down -v >/dev/null 2>&1 && rm -rf "$state" && say "deleted $state and the volumes" ;;
*) die "usage: scripts/modes/public.sh [up|start|down|clean]" ;;
esac
