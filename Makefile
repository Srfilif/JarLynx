# LinkDrop Makefile

.PHONY: help build test lint fmt migrate-up migrate-down dev-up dev-down dev-logs

# Default target
help:
	@echo "LinkDrop - Privacy-first URL shortener"
	@echo ""
	@echo "Available targets:"
	@echo "  build           Build all services"
	@echo "  test            Run all tests"
	@echo "  lint            Run linters"
	@echo "  fmt             Format code"
	@echo "  migrate-up      Run database migrations up"
	@echo "  migrate-down    Run database migrations down"
	@echo "  dev-up          Start development environment"
	@echo "  dev-down        Stop development environment"
	@echo "  dev-logs        View development logs"
	@echo "  generate-keys   Generate secure random keys for .env"
	@echo "  clean           Clean build artifacts"

# Build
build: build-api build-web

build-api:
	@echo "Building API..."
	@CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o bin/linkdrop-api ./cmd/api

build-web:
	@echo "Building Web..."
	@cd apps/web && npm run build

# Test
test: test-go test-web

test-go:
	@echo "Running Go tests..."
	@go test -v -race -coverprofile=coverage.out ./...

test-web:
	@echo "Running Web tests..."
	@cd apps/web && npm test

# Lint
lint: lint-go lint-web

lint-go:
	@echo "Running Go linters..."
	@go vet ./...
	@golangci-lint run ./... 2>/dev/null || echo "golangci-lint not installed"

lint-web:
	@echo "Running Web linters..."
	@cd apps/web && npm run lint

# Format
fmt: fmt-go fmt-web

fmt-go:
	@echo "Formatting Go code..."
	@gofmt -w .
	@goimports -w . 2>/dev/null || echo "goimports not installed"

fmt-web:
	@echo "Formatting Web code..."
	@cd apps/web && npm run format

# Database Migrations
migrate-up:
	@echo "Running migrations up..."
	@goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	@echo "Running migrations down..."
	@goose -dir migrations postgres "$(DATABASE_URL)" down

migrate-status:
	@goose -dir migrations postgres "$(DATABASE_URL)" status

migrate-create:
	@read -p "Migration name: " name; \
	goose -dir migrations create "$$name" sql

# Development
dev-up:
	@echo "Starting development environment..."
	@docker compose up -d

dev-down:
	@echo "Stopping development environment..."
	@docker compose down

dev-logs:
	@docker compose logs -f

dev-restart:
	@docker compose restart

# Generate secure keys
generate-keys:
	@echo "Generating secure keys..."
	@echo "SESSION_SECRET=$(shell openssl rand -base64 32)"
	@echo "QUICK_LINK_ENCRYPTION_KEY=$(shell openssl rand -base64 32)"

# Clean
clean:
	@echo "Cleaning build artifacts..."
	@rm -rf bin/
	@rm -rf apps/web/dist/
	@rm -rf apps/web/node_modules/.cache/
	@go clean -cache

# Database
db-shell:
	@docker compose exec db psql -U linkdrop -d linkdrop

db-backup:
	@docker compose exec db pg_dump -U linkdrop linkdrop > backup_$(shell date +%Y%m%d_%H%M%S).sql

db-restore:
	@read -p "Backup file: " file; \
	docker compose exec -T db psql -U linkdrop -d linkdrop < "$$file"

# Run API locally (with hot reload via air)
dev-api:
	@which air > /dev/null || (echo "Installing air..." && go install github.com/air-verse/air@latest)
	@air -c .air.toml

# Run Web locally
dev-web:
	@cd apps/web && npm run dev

# Security
security-scan:
	@echo "Running security scans..."
	@govulncheck ./...
	@cd apps/web && npm audit

# Docker
docker-build:
	@docker build -f deployments/docker/Dockerfile.api -t linkdrop-api:latest .
	@docker build -f deployments/docker/Dockerfile.web -t linkdrop-web:latest .

docker-push:
	@docker tag linkdrop-api:latest $(REGISTRY)/linkdrop-api:$(VERSION)
	@docker tag linkdrop-web:latest $(REGISTRY)/linkdrop-web:$(VERSION)
	@docker push $(REGISTRY)/linkdrop-api:$(VERSION)
	@docker push $(REGISTRY)/linkdrop-web:$(VERSION)

# Install tools
install-tools:
	@go install github.com/pressly/goose/v3/cmd/goose@latest
	@go install github.com/air-verse/air@latest
	@go install golang.org/x/tools/cmd/goimports@latest
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install golang.org/x/vuln/cmd/govulncheck@latest