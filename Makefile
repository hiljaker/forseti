.PHONY: build test vet fmt lint run-api run-worker tidy hooks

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
