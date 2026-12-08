.PHONY: build test vet fmt lint run-api run-worker tidy hooks up down logs ps compose-config docker-build

build:
	go build ./...

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

lint: fmt vet test

run-api:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

tidy:
	go mod tidy

hooks:
	git config --local core.hooksPath .githooks
	chmod +x .githooks/*
	@echo "git hooks installed: .githooks"

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

ps:
	docker compose ps

compose-config:
	docker compose config

docker-build:
	docker compose build
