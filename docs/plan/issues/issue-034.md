---
id: issue-034
title: Serve pre-compressed PWA via //go:embed with immutable and ETag
parent: null
branch: issue/issue-034
deps: [issue-028, issue-033]
source_tasks: [task-015]
domain: infra
---

# issue-034: Serve pre-compressed PWA via //go:embed with immutable and ETag

## Intent
Package the compiled React/Vite/Tailwind PWA inside the single Go binary using `//go:embed` with pre-compressed Brotli/Gzip serving, proper cache headers, SPA fallback routing, and a dev-mode Vite reverse proxy flag.

## Inputs
- `issue-028` (`internal/server/`), `issue-033` (`web/dist/`)

## Outputs
- `internal/webui/embed.go`, `internal/webui/handler.go`

## Sub-tasks
1. Add `//go:embed` package embedding `web/dist` (plus a build step/target that builds and pre-compresses `.br`/`.gz` assets).
2. Implement static HTTP handler negotiating `Accept-Encoding` (`br` -> `gzip` -> raw), setting `Cache-Control: public, max-age=31536000, immutable` on `/assets/*`, `ETag` on `index.html`, and SPA fallback for client routes (`/pair`, `/sessions/*`).
3. Add `--dev-web-proxy` reverse proxy option forwarding non-API routes to Vite HMR during local development.

## Acceptance criteria
- [ ] Single compiled `roam` binary serves the complete PWA with zero external files on disk.
- [ ] Requests with `Accept-Encoding: br` receive Brotli assets with `immutable` caching on hashed Vite bundles.
- [ ] Client-side routes (`/pair`, `/sessions/abc`) serve `index.html` with `ETag` support while unknown `/api/*` paths still return `404` RFC 9457 JSON.

## Test strategy
`httptest` unit tests in `internal/webui/handler_test.go` verifying Brotli/Gzip negotiation, `Cache-Control`, `ETag` `304`, and SPA fallback routing.
