SHELL := /bin/sh
.DEFAULT_GOAL := help

GO ?= go
NPM ?= npm
BIN := bin/mailhelm

.PHONY: help init up up-local down build test race vet examples e2e demo docker checks package package-compose clean
help:
	@printf '%s\n' \
	  'make init   Generate the private PostgreSQL password in .env' \
	  'make up     Start the published image and PostgreSQL with Docker Compose' \
	  'make up-local  Build and start the gateway from this source tree' \
	  'make docker  Build the local Docker image without starting services' \
	  'make down   Stop the services without removing stored data' \
	  'make demo   Start a seeded, local-only offline demonstration' \
	  'make build  Build the Go server with the production console embedded' \
	  'make package  Create Linux amd64/arm64 tarballs and checksums under artifacts/' \
	  'make package-compose  Create a standalone Compose deployment archive' \
	  'make test   Run frontend unit tests and Go tests' \
	  'make examples  Test each client example against a local SMTP sink' \
	  'make e2e    Run real-browser setup and delivery tests (requires test PostgreSQL and Chromium)' \
	  'make race   Run race detection (integration tests require PostgreSQL)' \
	  'make vet    Run go vet'

init:
	@./scripts/init.sh

up:
	@./scripts/deploy.sh

up-local: init
	docker compose -f compose.yaml -f compose.build.yaml up -d --build --wait

down:
	docker compose down

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	$(NPM) ci --prefix web --no-audit --no-fund

build: web/node_modules/.package-lock.json
	$(NPM) --prefix web run build
	CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -o $(BIN) ./cmd/mailhelm
	$(BIN) version

docker:
	docker build --build-arg REVISION="$$(git rev-parse HEAD)" -t mailhelm:local .

test: web/node_modules/.package-lock.json
	$(NPM) --prefix web test
	$(NPM) --prefix web run typecheck
	$(GO) test ./...

race:
	$(GO) test -race -count=1 ./...

vet:
	$(GO) vet ./...

examples:
	MAILHELM_EXAMPLES=1 $(GO) test -count=1 -v ./internal/core -run '^TestClientExamples$$'

e2e: build
	@test -n "$$MAILHELM_TEST_DATABASE_URL" || (echo 'Set MAILHELM_TEST_DATABASE_URL to an isolated PostgreSQL database' >&2; exit 2)
	MAILHELM_E2E=1 $(GO) test -count=1 -v ./internal/core -run '^TestBrowserConsole$$'

demo: build
	@./scripts/demo.sh

package: build
	GO="$(GO)" ./scripts/package.sh

package-compose:
	@./scripts/package-compose.sh

checks: test vet

clean:
	rm -rf bin web/static/dist artifacts
