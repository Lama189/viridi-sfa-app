.PHONY: help check fmt vet test proto-lint proto-gen py-lint py-test docker-up docker-down

GO_MODULES := backend gen/go

help: ## Show this help message
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

fmt: ## Format Go source code
	@echo "==> Formatting Go files..."
	@gofmt -w backend

vet: ## Run Go static analysis (go vet)
	@echo "==> Running go vet across Go modules..."
	@for mod in $(GO_MODULES); do (cd $$mod && go vet ./...) || exit 1; done

test: ## Run Go unit tests with race detection
	@echo "==> Running Go unit tests..."
	@cd backend && go test -race ./...

test-integration: ## Run Go Postgres integration tests (requires TEST_DATABASE_URL)
	@echo "==> Running Go Postgres integration tests..."
	@cd backend && go test -v -race -tags=integration ./internal/repository/postgres/...

proto-lint: ## Lint Protobuf schemas
	@echo "==> Linting Protobuf schemas..."
	@buf lint

proto-gen: ## Generate Go and Python code from Protobuf
	@echo "==> Generating Protobuf code..."
	@buf generate

py-lint: ## Run Ruff linter on Python services
	@echo "==> Running Ruff on clustering_worker and telegram_bot..."
	@uvx ruff check services/clustering_worker telegram_bot

py-test: ## Check Python clustering_worker syntax
	@echo "==> Checking clustering_worker..."
	@python3 -m py_compile services/clustering_worker/server.py

check: fmt proto-lint vet test py-lint py-test ## Run all pre-push checks (fmt, lint, vet, test)
	@echo "==> [OK] All pre-push checks passed successfully!"

docker-up: ## Start local platform containers via Docker Compose
	@docker compose up -d --build

docker-down: ## Stop local platform containers
	@docker compose down
