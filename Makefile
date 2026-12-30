.PHONY: build install clean test test-postgres lint lint-go lint-dead lint-web lint-repo size-baseline notices fmt gen check bench bench-server web ui ui-chromium ui-webkit ui-build web-perf web-perf-desktop web-perf-phone docs-check docs-screenshots

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-s -w -X main.Version=$(VERSION)"
SQLC    ?= sqlc
# nodynamic: never load a system libwebp; the binary stays self-contained.
GOTAGS  := -tags nodynamic
# The Postgres store registers its query parameters instead of every pgx array variant.
SERVERTAGS := $(GOTAGS),nopgxregisterdefaulttypes
# No build-machine paths in the binaries.
TRIM    := -trimpath
# Pinned linter; set GOLANGCI_LINT=golangci-lint to use an installed binary.
GOLANGCI_VERSION ?= v2.15.0
GOLANGCI_LINT    ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
# Compile-time dependency injection (internal/app/wire.go).
WIRE ?= go run github.com/google/wire/cmd/wire@v0.7.0

build:
	CGO_ENABLED=0 go build $(TRIM) $(GOTAGS) $(LDFLAGS) -o bin/cadenza ./cmd/cadenza/
	CGO_ENABLED=0 go build $(TRIM) $(SERVERTAGS) $(LDFLAGS) -o bin/cadenza-server ./cmd/cadenza-server/

install: build
	mkdir -p ~/.local/bin
	cp bin/cadenza ~/.local/bin/cadenza
	@echo "Installed cadenza $(VERSION) to ~/.local/bin/cadenza"

clean:
	rm -rf bin/ dist/

test:
	go test $(GOTAGS) -race ./...

# Run the store tests and route budgets against Postgres, e.g.
#   make test-postgres CADENZA_TEST_POSTGRES='postgres://postgres:cadenza@localhost:5432/cadenza?sslmode=disable'
test-postgres:
	CADENZA_TEST_POSTGRES='$(CADENZA_TEST_POSTGRES)' go test $(SERVERTAGS) -race -timeout 20m ./internal/infrastructure/persistence/sqlstore ./internal/infrastructure/persistence/sqlstore/postgres ./internal/infrastructure/backup/...
	CADENZA_TEST_POSTGRES='$(CADENZA_TEST_POSTGRES)' go test $(SERVERTAGS) -race -count=1 -run '^(TestSharedReadsBatchTheirQueriesPostgres|TestAnEndedSessionStoresNothingPostgres)$$' ./internal/bench/harness
	CADENZA_TEST_POSTGRES='$(CADENZA_TEST_POSTGRES)' go test $(SERVERTAGS) -race -count=1 -run 'AgentKey|RemoteAgentsGetNoToolForKeys' ./internal/app

# Every check of the code guidelines (CONTRIBUTING.md). CI runs the same in
# its first job. The web part needs `cd client && pnpm install` once.
lint: lint-go lint-repo lint-web

lint-go: lint-dead
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	go vet $(GOTAGS) ./...
	$(WIRE) check ./internal/app
	$(GOLANGCI_LINT) run ./...

# Functions no program reaches, with and without tests as roots
# (scripts/deadcode-allow.txt lists the few kept on purpose).
lint-dead:
	./scripts/deadcode.sh

# File and function sizes, file names, baselines that only shrink (compared with
# origin/main), dependency licences and the file that passes them on.
lint-repo:
	go run ./cmd/cadenza-check size
	go run ./cmd/cadenza-check names
	go run ./cmd/cadenza-check baselines -against origin/main
	go run ./cmd/cadenza-check licenses
	go run ./cmd/cadenza-check notices

# Write THIRD_PARTY_LICENSES and the phone app's list again after a dependency changed.
notices:
	go run ./cmd/cadenza-check notices -update

lint-web:
	cd client && pnpm lint

# Lower the size baseline after splitting a file or function. It never adds
# or raises an entry.
size-baseline:
	go run ./cmd/cadenza-check size -update

fmt:
	gofmt -w .

# Regenerate everything generated: sqlc output, Postgres's SQL, the
# server's wiring, the TypeScript API types, and the agent guide and skill.
gen:
	cd internal/infrastructure/persistence/sqlstore && $(SQLC) generate
	go run ./internal/infrastructure/persistence/sqlstore/pgstatements internal/infrastructure/persistence/sqlstore
	$(WIRE) gen ./internal/app
	go run ./cmd/cadenza-gen

check: lint
	go test $(GOTAGS) -race ./...

bench:
	go test $(GOTAGS) -run '^$$' -bench . -benchmem ./...

# Server benchmarks (docs/maintainers/benchmarks.md): the quick tier, as CI runs it on a PR.
bench-server:
	go run $(GOTAGS) ./cmd/cadenza-bench run

# Check docs/ and the README: relative links and anchors, names that match
# the code, and the generated reference. CI's Docs job runs the same.
docs-check:
	go test ./cmd/cadenza-gen -run 'TestDocs|TestGeneratedFilesAreUpToDate'

# Take the docs' web screenshots again from a seeded Local stack, into
# DOCS_IMAGES (the company site's docs/images folder, or any other).
DOCS_IMAGES ?= export/docs-for-web/images
docs-screenshots:
	./scripts/docs-screenshots.sh $(DOCS_IMAGES)

# Check the embedded app against the mock worlds at phone and desktop widths.
ui-build: web
	CGO_ENABLED=0 go build $(GOTAGS) -o bin/cadenza-mockdata ./tools/mockdata
	cd client/e2e && pnpm exec playwright install --only-shell chromium

ui: ui-build
	cd client/e2e && pnpm exec playwright install webkit
	cd client/e2e && pnpm exec playwright test -c src/ui

# The same suite by engine, which CI runs on two runners.
ui-chromium: ui-build
	cd client/e2e && pnpm exec playwright test -c src/ui --project=chromium

ui-webkit: ui-build
	cd client/e2e && pnpm exec playwright install webkit
	cd client/e2e && pnpm exec playwright test -c src/ui --project=webkit

web-perf: ui-build
	cd client/e2e && pnpm exec playwright test -c src/perf

# The same suite in two halves, which CI runs on two runners.
web-perf-desktop: ui-build
	cd client/e2e && pnpm exec playwright test -c src/perf --grep '1280px'

web-perf-phone: ui-build
	cd client/e2e && pnpm exec playwright test -c src/perf --grep-invert '1280px'

# Build the web app and copy it into the server binary's embedded files.
# The copy keeps only the .br and .gz of files the build compressed: the
# server sends those and inflates the .gz for clients that accept neither.
web:
	cd client && pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build
	rm -rf internal/adapters/webapp/dist && mkdir -p internal/adapters/webapp/dist
	cp -r client/apps/web/dist/. internal/adapters/webapp/dist/
	node client/tools/bundle-size/src/cli.ts prune internal/adapters/webapp/dist
	touch internal/adapters/webapp/dist/.gitkeep
