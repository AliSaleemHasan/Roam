GO ?= go
PWA_TAG := embedweb

.PHONY: build build-runner build-pwa test test-race vet dev dev-phone goreleaser-check

build:
	CGO_ENABLED=0 $(GO) build -o bin/roam ./cmd/roam

build-runner:
	CGO_ENABLED=0 $(GO) build -o bin/roam-runner ./cmd/roam-runner

build-pwa:
	npm --prefix web ci
	npm --prefix web run build
	node web/scripts/precompress.mjs web/dist/assets
	rm -rf internal/webui/dist
	mkdir -p internal/webui/dist
	cp -a web/dist/. internal/webui/dist/
	CGO_ENABLED=0 $(GO) build -tags $(PWA_TAG) -o bin/roam ./cmd/roam

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

dev: build-pwa
	./bin/roam up --lan

dev-phone: build-pwa
	./bin/roam up --lan --bind-lan

goreleaser-check:
	goreleaser check
