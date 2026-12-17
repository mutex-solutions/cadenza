.PHONY: build install clean test test-postgres lint lint-go lint-dead lint-web lint-repo size-baseline fmt gen check bench bench-server web docs docs-archive docs-screenshots

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-s -w -X main.Version=$(VERSION)"
SQLC    ?= sqlc
# nodynamic: never load a system libwebp; the binary stays self-contained.
GOTAGS  := -tags nodynamic
# Pinned linter; set GOLANGCI_LINT=golangci-lint to use an installed binary.
GOLANGCI_VERSION ?= v2.15.0
GOLANGCI_LINT    ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
# Compile-time dependency injection (internal/app/wire.go).
WIRE ?= go run github.com/google/wire/cmd/wire@v0.7.0

build:
	CGO_ENABLED=0 go build $(GOTAGS) $(LDFLAGS) -o bin/cadenza ./cmd/cadenza/
	CGO_ENABLED=0 go build $(GOTAGS) $(LDFLAGS) -o bin/cadenza-server ./cmd/cadenza-server/

install: build
	mkdir -p ~/.local/bin
	cp bin/cadenza ~/.local/bin/cadenza
	@echo "Installed cadenza $(VERSION) to ~/.local/bin/cadenza"

clean:
	rm -rf bin/ dist/

test:
	go test $(GOTAGS) -race ./...

# Runs the store tests against a real Postgres too, e.g.
#   make test-postgres CADENZA_TEST_POSTGRES='postgres://postgres:cadenza@localhost:5432/cadenza?sslmode=disable'
test-postgres:
	CADENZA_TEST_POSTGRES='$(CADENZA_TEST_POSTGRES)' go test -race ./internal/infrastructure/persistence/sqlstore/... ./internal/infrastructure/backup/...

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

# File and function sizes, baselines that only shrink (compared with
# origin/main) and dependency licences.
lint-repo:
	go run ./cmd/cadenza-check size
	go run ./cmd/cadenza-check baselines -against origin/main
	go run ./cmd/cadenza-check licenses

lint-web:
	cd client && pnpm lint

# Lower the size baseline after splitting a file or function. It never adds
# or raises an entry.
size-baseline:
	go run ./cmd/cadenza-check size -update

fmt:
	gofmt -w .

# Regenerate everything generated: sqlc output, the Postgres repository, the
# server's wiring, the TypeScript API types, and the agent guide and skill.
gen:
	cd internal/infrastructure/persistence/sqlstore && $(SQLC) generate
	sh scripts/gen-postgres-repo.sh
	$(WIRE) gen ./internal/app
	go run ./cmd/cadenza-gen

check: lint
	go test $(GOTAGS) -race ./...

bench:
	go test $(GOTAGS) -run '^$$' -bench . -benchmem ./...

# Server benchmarks (docs/benchmarks.md): the quick tier, as CI runs it on a PR.
bench-server:
	go run $(GOTAGS) ./cmd/cadenza-bench run

# Build the docs site (docs-site/, a static export in docs-site/out) from
# docs/, then check every internal link in docs/ and in the built pages.
docs:
	cd docs-site && pnpm install --frozen-lockfile && pnpm build && pnpm check-links

# The docs site as a release asset: bin/cadenza-docs.tar.gz holds the static
# export at its root (it goes in dist/cadenza/docs/ of the company site), with
# its SHA-256 beside it. The archive is unpacked under cadenza/docs/ and every
# link in it must resolve there.
docs-archive: docs
	mkdir -p bin
	tar -C docs-site/out -czf bin/cadenza-docs.tar.gz .
	cd bin && (sha256sum cadenza-docs.tar.gz 2>/dev/null || shasum -a 256 cadenza-docs.tar.gz) > cadenza-docs.tar.gz.sha256
	rm -rf bin/docs-check && mkdir -p bin/docs-check/cadenza/docs
	tar -C bin/docs-check/cadenza/docs -xzf bin/cadenza-docs.tar.gz
	cd docs-site && node scripts/check-links.mjs --site ../bin/docs-check/cadenza/docs
	rm -rf bin/docs-check

# Take the docs' web screenshots again from a seeded Local stack.
docs-screenshots:
	./scripts/docs-screenshots.sh

# Build the web app and copy it into the server binary's embedded files.
# The copy keeps only the .br and .gz of files the build compressed: the
# server sends those and inflates the .gz for clients that accept neither.
web:
	cd client && pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build
	rm -rf internal/adapters/webapp/dist && mkdir -p internal/adapters/webapp/dist
	cp -r client/apps/web/dist/. internal/adapters/webapp/dist/
	node client/tools/bundle-size/src/cli.ts prune internal/adapters/webapp/dist
	touch internal/adapters/webapp/dist/.gitkeep
