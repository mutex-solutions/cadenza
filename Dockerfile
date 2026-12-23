# Cadenza server image. Build from the repository root:
#   docker build -t cadenza .
# The web app is built in the first stage and embedded in the binary.
# Multi-arch: both build stages run on the build machine and Go cross-compiles
# for TARGETARCH, so `docker buildx build --platform linux/amd64,linux/arm64`
# needs no emulation.

FROM --platform=$BUILDPLATFORM node:24.23.0-alpine AS web
WORKDIR /src/client
RUN corepack enable
COPY client/ ./
# Only the .br and .gz of compressed files are embedded (see `make web`).
RUN pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build \
    && node tools/bundle-size/src/cli.ts prune apps/web/dist

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/client/apps/web/dist/ internal/adapters/webapp/dist/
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

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /cadenza-server /cadenza-server
COPY --from=server /cadenza-updates /cadenza-updates
COPY --from=server --chown=65532:65532 /data /data
ENV CADENZA_ADDR=:8080 CADENZA_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
USER nonroot
HEALTHCHECK --interval=10s --timeout=6s --start-period=20s --retries=3 CMD ["/cadenza-server", "health"]
ENTRYPOINT ["/cadenza-server"]
