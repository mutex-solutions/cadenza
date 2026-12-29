# Cadenza web app image (ghcr.io/mutex-solutions/cadenza-web): the web app
# alone, for running it on its own origin apart from the API (split).
# Build from the repository root:
#   docker build -f web.Dockerfile -t cadenza-web .
# Run with CADENZA_API_URL set (deploy/hosted/README.md lists every setting):
#   docker run -p 127.0.0.1:8080:8080 -e CADENZA_API_URL=https://cadenza-api.example.com cadenza-web
# It speaks plain HTTP, so the port is for an HTTPS proxy on the same machine.
# The API address is read when the container starts, so one image serves any
# API. It runs as a non-root user and writes nothing, so a read-only root
# file system works.
#
# Base images are pinned by digest, each a release at least 14 days old.

FROM --platform=$BUILDPLATFORM node:24.23.0-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS web
WORKDIR /src/client
RUN corepack enable
COPY client/ ./
# The web app shows it in Settings.
COPY THIRD_PARTY_LICENSES /src/
# Only the .br and .gz of compressed files are kept (see `make web`).
RUN pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build \
    && node tools/bundle-size/src/cli.ts prune apps/web/dist

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
WORKDIR /src
# The image's Go builds; go.mod's newer toolchain line is only a preference.
ENV GOTOOLCHAIN=local CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/cadenza-web/ cmd/cadenza-web/
COPY internal/ internal/
COPY --from=web /src/client/apps/web/dist/ internal/adapters/webapp/dist/
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" \
    -o /cadenza-web ./cmd/cadenza-web

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /cadenza-web /cadenza-web
COPY LICENSE NOTICE THIRD_PARTY_LICENSES /licenses/
ENV CADENZA_ADDR=:8080
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/cadenza-web"]
