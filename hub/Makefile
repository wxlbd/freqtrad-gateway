GOCACHE ?= /tmp/freqtrade-gocache
GO ?= go

.PHONY: help migrate run-hub run-backtest-worker run-data-worker test test-integration lint build

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "}; /^[a-zA-Z0-9_.-]+:.*## / {printf "%-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

migrate: ## Run database migrations
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/migrate

run-hub: ## Run the hub gateway
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/gateway

run-backtest-worker: ## Run the backtest worker
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/backtest-worker

run-data-worker: ## Run the data worker
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/data-worker

test: ## Run unit tests
	GOCACHE=$(GOCACHE) $(GO) test ./... -count=1

test-integration: ## Run integration tests
	GOCACHE=$(GOCACHE) $(GO) test -tags=integration ./... -count=1 -timeout 300s

lint: ## Run go vet
	GOCACHE=$(GOCACHE) $(GO) vet ./...

build: ## Build command binaries
	GOCACHE=$(GOCACHE) $(GO) build -o bin/ ./cmd/...
