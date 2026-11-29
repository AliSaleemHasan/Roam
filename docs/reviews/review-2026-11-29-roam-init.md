# Code elevation — roam init

- Date: 2026-11-29
- Mode: auto-apply
- Scope: `cmd/roam/init.go`, the empty-root hint in `cmd/roam/up.go`, and the `init` command entry in `cmd/roam/cli.go` (diff `f5f5b2c..HEAD` on `issue/issue-054`)

## Summary
Reviewed `roam init` and the `roam up` empty-root hint against all 13 dimensions. Liskov and interface segregation do not apply: there is no new subtype and no interface. Open-closed does not apply: this is one command, not a switch over variants. Dependency inversion is not a blocker: `cmd/roam` tests call `run` with a temp `--config-dir`. Single responsibility holds: `runInit` parses flags, checks one directory, and writes one file; `writeEmptyRootHint` only prints. The root is passed through a double-quoted YAML string and reloaded with known fields before the file is written, so a quote, newline, or comment in the path does not add a second key. Invalid UTF-8 fails that encode and writes nothing. `os.Stat` follows a final symlink only to see that the path is a directory; the stored path is `filepath.Abs` of the path the user gave, not the symlink target. An existing `config.yaml` is left unchanged on the sequential path the tests lock, including when the path is a symlink (`Lstat`). The hint prints only when `workspace_roots` is empty and does not change the `serveUp` error. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] Error encapsulation — rename can replace a config.yaml created after the check
- File: `cmd/roam/init.go:49`
- Smell: `runInit` uses `Lstat` and, only when the file is absent, `writeYAMLBytes`. That helper writes a temp file and `rename`s it onto `config.yaml`, which replaces a destination that appeared after the check. Both calls can still print `Wrote` and exit 0. One process after another is safe, and that is what `TestInitSecondRunLeavesConfigBytesUnchanged` and `TestInitExistingConfigIsLeftUnchanged` lock. The race is the same user: `Bootstrap` creates the config directory mode `0700`.
- Change: Not applied. An exclusive create inside `runInit` would close the race. `writeYAMLBytes` stays shared with provider and agent updates, which must replace an existing file. This is not injection, a missing authz check, or a swallowed error on the path the tests run.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test ./cmd/roam/ -count=1 -run 'Init|init'`

```
ok  	github.com/AliSaleemHasan/roam/cmd/roam	0.007s
```

No production file was edited. `cmd/roam/init_test.go` was not modified.

## Follow-ups
- A symlink stored as the workspace root is still resolved later by `ValidateWorkspacePath` in `internal/config/paths.go`. That containment policy is outside this diff.
- The empty-root sentence in `writeEmptyRootHint` has no locked test. Adding one would edit tests, which this pass does not do.
