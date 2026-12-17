# Each dev tool lives in its own module under tools/ so tool dependencies stay
# out of the app's go.mod and cannot conflict with each other.
LEFTHOOK      = go tool -modfile=tools/lefthook/go.mod lefthook
GOLANGCI_LINT = go tool -modfile=tools/golangci-lint/go.mod golangci-lint
GOVERSIONINFO = go tool -modfile=tools/goversioninfo/go.mod goversioninfo

.PHONY: setup
setup: ## Download modules and install git hooks
	go mod download
	$(LEFTHOOK) install
	@echo "✅ Development environment setup complete"

.PHONY: test
test: ## Run tests with race detector and coverage
	go test -race -cover ./...

.PHONY: lint
lint: ## Run golangci-lint
	$(GOLANGCI_LINT) run

.PHONY: versioninfo
versioninfo: ## Generate Windows resources (extra flags: GOVERSIONINFO_FLAGS="...")
	$(GOVERSIONINFO) -platform-specific $(GOVERSIONINFO_FLAGS) versioninfo.json

.PHONY: build
build: ## Build the production binary
	go generate ./...
	go build .
	@echo "✅ Production binary built (without dev tools)"

.PHONY: help
help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
