# The local stand-in for Cloudflare Pages: the web app as static files, served by
# Caddy with its own local CA, plus TLS for the API host. Build from the repo root
# (compose.yml does): docker build -f deploy/local-hosted/web.Dockerfile .

FROM node:24.11.1-alpine AS web
WORKDIR /src/client
RUN corepack enable
COPY client/ ./
RUN pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build
# What pages/build.sh does for the real deploy: tell the build where the API is.
ARG CADENZA_API_URL=https://api.cadenza.localhost
RUN printf 'window.cadenzaConfig = { apiUrl: "%s" };\n' "$CADENZA_API_URL" > apps/web/dist/config.js

FROM caddy:2.11.9-alpine
COPY deploy/local-hosted/Caddyfile /etc/caddy/Caddyfile
COPY --from=web /src/client/apps/web/dist/ /srv/web/
