# Roam — Real ACP Discovery & Live Browser UI Verification Plan

## Problem Statement

When running the real `./bin/roam up --lan` binary on a machine with `agy` installed on `PATH`, the Sessions view's Model `<select>` dropdown is empty:

1. `internal/discovery/probes.go` lists `agy`, `opencode`, `goose`, and `gemini` as `protocol: acp` with empty `args: nil`, so `probeACPAgentModels` launches bare `agy` (interactive TUI) instead of `agy acp` (ACP stdio server) and receives no JSON-RPC response.
2. `cmd/roam/up_discovery.go` and `internal/discovery/probes.go` enforce a `500ms` per-probe timeout (`1.5s` overall). A real `agy acp` `initialize` + `session/new` handshake takes ~`1.5s` (`0.22s` + `1.26s`), so `500ms` kills the probe before `models.availableModels` returns.
3. `internal/discovery/merge.go` (`MergeBundle`) never backfills `Args` on a previously saved ACP agent whose `args` is empty, so an existing `agents.yaml` with `args: []` stays broken across restarts.
4. `.agents/skills/verify-roam/scripts/ui-e2e.mjs` served `web/dist` on a static file server where `/api/v1/*` returned `404`, hiding the empty Model `<select>` during verification instead of driving the real `./bin/roam up --lan` daemon.

## Tasks

1. **task-001 (`issue-075`)**: Add real ACP subcommand `args` (`agy: ["acp"]`, `opencode: ["acp"]`, `goose: ["acp"]`, `gemini: ["--experimental-acp"]`), separate `ACPProbeTimeout` (`5s` default) from HTTP `ProbeTimeout` (`500ms`), and backfill empty `Args` on matching ACP agents in `MergeBundle`. Verify with a real-binary Go test against `agy` on `PATH`.
2. **task-002 (`issue-076`)**: Increase `roam up` startup and rescan discovery timeout budget (`6s` overall, `5s` ACP probe, `500ms` HTTP probe) in `cmd/roam/up_discovery.go`. Verify with a live `serveUp` integration test against the real host `PATH` confirming `agents.yaml` and `GET /api/v1/capabilities` contain real `agy` models.
3. **task-003 (`issue-077`)**: Update `.agents/skills/verify-roam/scripts/ui-e2e.mjs` to drive the real compiled `./bin/roam up --lan` daemon (`make build-pwa`), perform real pairing, project creation, real clicks on **Sessions** / **Connect / Scan** / **Scan again**, assert populated Agent and Model `<select>` dropdowns with zero `404` banners and zero console/page errors, and capture desktop & mobile screenshots for visual inspection.
