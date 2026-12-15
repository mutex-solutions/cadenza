#!/bin/sh
# Copies Caddy's local root CA out of the running container and says how to
# trust it, so browsers and curl accept https://app.cadenza.localhost and
# https://api.cadenza.localhost. Run after `docker compose up -d --build`.
set -eu
cd "$(dirname "$0")"

docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt ./caddy-root.crt
echo "saved $(pwd)/caddy-root.crt"
cat <<EOF

Trust it (only on this machine; remove it when you're done rehearsing):

  Debian/Ubuntu:  sudo cp caddy-root.crt /usr/local/share/ca-certificates/cadenza-local.crt && sudo update-ca-certificates
  Fedora/Arch:    sudo trust anchor caddy-root.crt
  macOS:          sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain caddy-root.crt
  Chrome/Firefox on Linux (NSS):
                  certutil -d sql:\$HOME/.pki/nssdb -A -t C,, -n cadenza-local -i caddy-root.crt
                  (Firefox: Settings > Privacy & Security > Certificates > Import, "trust to identify websites")
  curl only:      curl --cacert caddy-root.crt https://api.cadenza.localhost/healthz
EOF
