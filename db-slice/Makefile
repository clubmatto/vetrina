# Fast tests: no containers, no external services.
UNIT_PACKAGES?=$(shell go list ./... | grep -v /integration)
# Tests that need Docker and the built binary.
INTEGRATION_PACKAGES?=$(shell go list ./integration/...)
TEST_OPTIONS?=
TEST_PATTERN?=.
VERSION?=$(shell git describe --tags --match 'db-slice/v*' --always --dirty 2>/dev/null | sed 's|^db-slice/v||')

unit: ## Run the tests that do not need Docker
	@go test $(TEST_OPTIONS) $(UNIT_PACKAGES) -run $(TEST_PATTERN) -timeout=2m

integration: build-with-cover ## Run the tests that need Docker
	@go test $(TEST_OPTIONS) $(INTEGRATION_PACKAGES) -run $(TEST_PATTERN) -timeout=10m
	@go tool covdata percent -i=.coverdata

test: unit integration ## Run every test

bench: ## Measure one million rows through export and load
	@./bench/run.sh

lint: ## Run the linter
	@golangci-lint run
	@go vet ./...

build: ## Build db-slice
	@go build -ldflags "-s -w -X main.version=$(VERSION)" -o db-slice

build-with-cover: ## Build a cover version for the integration tests
	@rm -rf .coverdata
	@mkdir -p .coverdata bin
	@go build -cover -ldflags "-X main.version=main" -o bin/db-slice-with-cover

# The aggregate check a change has to pass before merge.
ci: lint test build

.PHONY: unit integration test bench lint build build-with-cover ci
.DEFAULT_GOAL := build
