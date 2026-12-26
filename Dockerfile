# Cadenza server image. Build from the repository root:
#   docker build -t cadenza .
# The web app is built in the first stage and embedded in the binary.
# Multi-arch: both build stages run on the build machine and Go cross-compiles
# for TARGETARCH, so `docker buildx build --platform linux/amd64,linux/arm64`
# needs no emulation.

FROM --platform=$BUILDPLATFORM node:24.23.0-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS web
WORKDIR /src/client
RUN corepack enable
COPY client/ ./
# The web app shows it in Settings.
COPY THIRD_PARTY_LICENSES /src/
# Only the .br and .gz of compressed files are embedded (see `make web`).
RUN pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build \
    && node tools/bundle-size/src/cli.ts prune apps/web/dist

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/client/apps/web/dist/ internal/adapters/webapp/dist/
# The build secret update_check_key (release.yml only) is this release's key
# for the daily update check. maskkey writes it into the source under random
# bytes, in this stage alone: it is in no build log and no layer of the image,
# and not readable in the binary (docs/update-check.md). Without it the build
# works and never asks for updates.
RUN --mount=type=secret,id=update_check_key go run ./internal/infrastructure/updatecheck/maskkey \
    /run/secrets/update_check_key internal/infrastructure/updatecheck/key_release.go
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -tags nodynamic,nopgxregisterdefaulttypes -ldflags "-s -w -X main.Version=${VERSION#v}" -o /cadenza-server ./cmd/cadenza-server
# The phone app's update service rides in the same image; run it with the
# command /cadenza-updates (docs/maintainers/ota-updates.md).
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" -o /cadenza-updates ./cmd/cadenza-updates
# An empty data folder owned by the distroless "nonroot" user (65532), so a
# fresh volume mounted at /data is writable.
RUN mkdir /data

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=server /cadenza-server /cadenza-server
COPY --from=server /cadenza-updates /cadenza-updates
COPY --from=server --chown=65532:65532 /data /data
COPY LICENSE NOTICE THIRD_PARTY_LICENSES /licenses/
ENV CADENZA_ADDR=:8080 CADENZA_DATA_DIR=/data CADENZA_AUTO_SECRET_KEY=1
VOLUME /data
EXPOSE 8080
USER nonroot
HEALTHCHECK --interval=10s --timeout=6s --start-period=20s --retries=3 CMD ["/cadenza-server", "health"]
ENTRYPOINT ["/cadenza-server"]
