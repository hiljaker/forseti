.PHONY: build test test-coverage test-integration test-e2e test-migrations load-data load-test demo vet fmt fmt-check install-golangci-lint golangci-lint install-gitleaks gitleaks install-gosec gosec openapi-lint lint security ci run-api run-worker seed-demo tidy hooks sqlc migrate-up migrate-down migrate-status up down logs ps compose-config docker-build start

GOLANGCI_LINT_VERSION ?= v2.15.0
GITLEAKS_VERSION ?= v8.30.1
GOSEC_VERSION ?= v2.29.0
REDOCLY_VERSION ?= 2.91.0

build:
	go build ./...

test:
	go test ./...

test-coverage:
	./scripts/check-coverage.sh

test-integration:
	go test ./internal/repository -count=1

test-migrations:
	go test ./internal/platform/database -run TestMigrationsRoundTrip -count=1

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

install-gitleaks:
	go install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)

gitleaks:
	@command -v gitleaks >/dev/null 2>&1 || { \
		echo "gitleaks not found. Run: make install-gitleaks"; \
		exit 1; \
	}
	gitleaks detect --source . --no-git --redact --config .gitleaks.toml -v

install-gosec:
	go install github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION)

gosec:
	@command -v gosec >/dev/null 2>&1 || { \
		echo "gosec not found. Run: make install-gosec"; \
		exit 1; \
	}
	gosec -quiet -exclude-dir=internal/repository/sqlcgen ./...

openapi-lint:
	npx --yes @redocly/cli@$(REDOCLY_VERSION) lint api/openapi.yaml
	node scripts/check-openapi-coverage.mjs

lint: fmt-check vet golangci-lint test

security: gitleaks gosec
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

ci: fmt-check vet golangci-lint test build

run-api:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

seed-demo:
	go run ./cmd/seed

load-data:
	go run ./cmd/loadgen

load-test:
	./scripts/loadtest.sh

demo:
	./scripts/demo.sh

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

start:
	./scripts/start.sh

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
