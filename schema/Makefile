unit: ## Run the unit tests
	@go test ./... -timeout=2m

lint: ## Run the linter and go vet
	@golangci-lint run
	@go vet ./...

test: unit ## Run the tests

ci: lint test ## The aggregate check a change has to pass before merge

.PHONY: unit lint test ci
.DEFAULT_GOAL := test
