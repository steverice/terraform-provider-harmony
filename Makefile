BINARY  := terraform-provider-harmony
VERSION ?= 0.0.1-dev

.PHONY: default build lint format test testacc check tidy help

default: build

build: ## Build the provider binary
	go build -o $(BINARY)

lint: ## Run linters (gofmt check + go vet + golangci-lint when installed)
	@unformatted="$$(gofmt -l -s .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt: the following files need formatting (run 'make format'):"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	go vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		echo "golangci-lint not installed — skipping (install: https://golangci-lint.run/welcome/install/)"; \
	fi

format: ## Auto-fix formatting (gofmt -s -w)
	gofmt -s -w .

test: ## Run unit tests (no live cloud calls)
	go test ./... -count=1

# Acceptance tests hit the LIVE MyHarmony cloud and a real hub.
# NEVER run without a current config backup (MyHarmony export + Concordance snapshot).
testacc: ## Run acceptance tests (LIVE cloud + real hub — backup first!)
	TF_ACC=1 go test ./... -v -count=1 -timeout 30m

check: lint test ## Run all checks (lint + unit tests)

tidy: ## Tidy go.mod / go.sum
	go mod tidy

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-12s\033[0m %s\n", $$1, $$2}'
