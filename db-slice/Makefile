# Fast tests: no containers, no external services.
UNIT_PACKAGES?=$(shell go list ./...)
TEST_OPTIONS?=
TEST_PATTERN?=.
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0")

unit: ## Run the tests that do not need Docker
	@go test $(TEST_OPTIONS) $(UNIT_PACKAGES) -run $(TEST_PATTERN) -timeout=2m

test: unit ## Run every test

lint: ## Run the linter
	@golangci-lint run
	@go vet ./...

build: ## Build db-slice
	@go build -ldflags "-s -w -X main.version=$(VERSION)" -o db-slice

# The aggregate check a change has to pass before merge.
ci: lint test build

.PHONY: unit test lint build ci
.DEFAULT_GOAL := build
