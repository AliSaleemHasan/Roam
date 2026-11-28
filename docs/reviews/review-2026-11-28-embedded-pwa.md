# Code elevation — embedded PWA

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `internal/webui/handler.go`, `internal/webui/embed.go`, `internal/webui/embed_dist.go`, `cmd/roam/webui_embed.go`, `web/scripts/precompress.mjs`, `Makefile`

## Summary
Reviewed the embedded PWA handler, the `embedweb` filesystem, the precompress script, and the `build-pwa` target against all 13 dimensions. Liskov and interface segregation do not apply: nothing subtypes `http.Handler`, and `Config` is only `FS` plus `DevProxy`. Open-closed does not apply: Brotli and gzip are a fixed pair, not a variant hierarchy. The handler stays on `fs.FS`, so tests pass an in-memory tree and do not need `web/dist`. `//go:embed` stays behind `-tags embedweb`. Unknown `/api/*` is a `WriteProblem` 404 and is not forwarded. Hashed files under `assets/` keep `Cache-Control: public, max-age=31536000, immutable` when the precompressed body is served, including `Vary: Accept-Encoding`. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 4 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — a rejected identity is still a 200
- File: `internal/webui/handler.go:260`
- Smell: `chooseEncoding` returns an empty string when every candidate has `q <= 0`, and the caller serves the raw file with 200. `Accept-Encoding: identity;q=0` therefore returns uncompressed bytes. `br;q=NaN` parses as a number and selects Brotli. Browsers send a normal `br`/`gzip` list, which the four handler tests cover.
- Change: Not applied. Return 406 when identity is excluded and no compressed sibling is acceptable, and ignore `q` values outside `0..1`.
- Status: deferred

### [NICE-TO-HAVE] Performance & data access — a negotiated shell omits Vary
- File: `internal/webui/handler.go:133`
- Smell: `Vary: Accept-Encoding` is set only for `assets/`. A precompressed `index.html.br` is served with `Content-Encoding: br` and `Cache-Control: no-cache` but no `Vary`, so a shared cache can replay that body after revalidation to a client that did not ask for Brotli. `build-pwa` compresses `web/dist/assets` only, so the shipped shell has no sibling and this path stays idle. Asset responses already vary.
- Change: Not applied. Set `Vary` whenever `Content-Encoding` is set.
- Status: deferred

### [NICE-TO-HAVE] Naming — the manifest content type is a generic byte stream
- File: `internal/webui/handler.go:203`
- Smell: `mime.TypeByExtension` has no `.webmanifest` entry, so `/manifest.webmanifest` is `application/octet-stream`. The shell links that file as the install manifest. HTML, JavaScript, CSS, and SVG types are already right.
- Change: Not applied. Serve `.webmanifest` as `application/manifest+json`.
- Status: deferred

### [NICE-TO-HAVE] KISS — the dev proxy keeps client forwarding headers
- File: `internal/webui/handler.go:55`
- Smell: `httputil.NewSingleHostReverseProxy` uses `Director`, so a client `X-Forwarded-Host` is forwarded and `X-Forwarded-For` is appended. The TCP target stays the configured Vite origin. `/api/*` still returns the problem document and is not proxied. Preserving `Host` is what the phone's Vite HMR needs; replacing the whole helper with `SetURL` alone would point HMR at the Vite host.
- Change: Not applied. Build the proxy with `Rewrite`, keep the inbound `Host`, and let `SetXForwarded` replace client forwarding headers.
- Status: deferred

## Tests
`go test -count=1 ./internal/webui/`

`ok github.com/AliSaleemHasan/roam/internal/webui 0.010s`

A second run with `-v` passed all four tests: `TestAssetBrotliEncodingAndImmutableCache`, `TestAssetGzipAndRawEncoding`, `TestSPAFallbackETagAndAPIProblem`, `TestDevProxyForwardsNonAPIOnly`.

No production code changed, so there was no follow-up test run.

## Follow-ups
None of the deferred notes need a new plan. `issue-035` still owns mounting `Dist` from `roam up` and parsing `--dev-web-proxy`.
