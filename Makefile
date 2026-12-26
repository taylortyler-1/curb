BINARY ?= curb
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@latest
GOLANGCI_LINT ?= golangci-lint

.DEFAULT_GOAL := help

.PHONY: help build vet curb lint test vuln check-fast check clean

help: ## Show available make targets
	@awk 'BEGIN {FS = ":.*##"; printf "Usage:\n  make <target>\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  %-14s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Build the curb binary
	go build -o $(BINARY) .

vet: ## Run go vet across all packages
	go vet ./...

curb: ## Validate curb.yaml and run curb self-checks
	go run . validate
	go run . check

lint: ## Run golangci-lint across all packages
	$(GOLANGCI_LINT) run ./...

test: ## Run unit tests with the race detector
	go test -race ./...

vuln: ## Run govulncheck vulnerability scan
	$(GOVULNCHECK) ./...

check-fast: curb vet lint test ## Run fast local checks (curb, vet, lint, test)

check: check-fast vuln ## Run full CI-equivalent check suite

clean: ## Remove built binaries
	rm -f $(BINARY)
