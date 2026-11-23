GO ?= go

.PHONY: build test test-race vet

build:
	CGO_ENABLED=0 $(GO) build -o bin/roam ./cmd/roam

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...
