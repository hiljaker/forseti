.PHONY: build test test-integration test-e2e vet fmt fmt-check install-golangci-lint golangci-lint lint security ci run-api run-worker seed-demo tidy hooks sqlc migrate-up migrate-down migrate-status up down logs ps compose-config docker-build

GOLANGCI_LINT_VERSION ?= v2.15.0

build:
	go build ./...

test:
	go test ./...

test-integration:
	go test ./internal/repository -count=1

test-e2e:
	./scripts/e2e.sh

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

install-golangci-lint:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

golangci-lint:
	@command -v golangci-lint >/dev/null 2>&1 || { \
		echo "golangci-lint not found. Run: make install-golangci-lint"; \
		exit 1; \
	}
	golangci-lint run --timeout=5m

lint: fmt-check vet golangci-lint test

security:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

ci: fmt-check vet golangci-lint test build

run-api:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

seed-demo:
	go run ./cmd/seed

tidy:
	go mod tidy

sqlc:
	sqlc generate

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

migrate-status:
	go run ./cmd/migrate status

hooks:
	git config --local core.hooksPath .githooks
	chmod +x .githooks/*
	@echo "git hooks installed: .githooks"

up: docker-build
	docker compose up -d --no-build

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

ps:
	docker compose ps

compose-config:
	docker compose config

# Build sequentially so a small Docker VM (for example 2 GB) only compiles one
# image at a time. The shared build stage is reused from the layer cache.
docker-build:
	docker compose build migrate
	docker compose build api
	docker compose build worker
