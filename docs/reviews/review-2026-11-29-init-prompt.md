# Code elevation — init prompt

- Date: 2026-11-29
- Mode: auto-apply
- Scope: `cmd/roam/init.go`, the empty-root hint in `cmd/roam/up.go`, and the direct `golang.org/x/term` line in `go.mod` (production diff after `2f13c95` on `issue/issue-057`)

## Summary
Reviewed the prompt that asks which folder holds projects. Liskov and interface segregation do not apply: there is no subtype and no interface. Open-closed does not apply: one command, not a switch over variants. Dependency inversion is not a blocker: `initStdin` and `initIsTerminal` are the seams `init_test.go` already replaces, and `term.IsTerminal` only answers whether `os.Stdin` is a terminal. Single responsibility holds: `chooseWorkspaceRoot` asks and resolves one path, `materializeWorkspaceRoot` stats or creates that one directory, and `writeEmptyRootHint` only prints. The suggestion is `filepath.Join(os.UserHomeDir(), "code")`. Enter keeps that suggestion. A typed `~` or `~/` is the home directory; any other typed path stays as typed and `filepath.Abs` resolves a relative path from the current directory. `--root` still does not read stdin and passes `create=false`. A missing chosen directory is created with `os.Mkdir`, not `MkdirAll`, and only after the parent `Stat`s as a directory. An existing `config.yaml` is left unchanged before the prompt. The YAML value is still one double-quoted `workspace_roots` entry. `os.Stat` follows a final symlink only to see that the path is a directory; the stored path is `filepath.Abs` of the path the user gave, not the symlink target. The `go.mod` edit only promotes `golang.org/x/term v0.48.0`, which was already required indirectly and which itself requires the `golang.org/x/sys v0.50.0` already in this module. No query, no list render, and no new network call. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 2 / 0

## Findings

### [NICE-TO-HAVE] Separation of concerns — a failed prompt still bootstraps the config directory
- File: `cmd/roam/init.go:61`
- Smell: `runInit` calls `resolveConfigDir`, which `MkdirAll`s the config directory mode `0700`, before `chooseWorkspaceRoot`. With no terminal and no `--root`, init then returns 1 and writes no `config.yaml`. The empty `~/.roam` directory is still created. `TestInitNoTerminalWithoutRootWritesNothing` locks the missing file, not the directory. The error is not swallowed.
- Change: Not applied. `roam up` creates that same directory. Skipping `Bootstrap` until the write would change a shared helper or duplicate path resolution in `runInit`.
- Status: deferred

### [NICE-TO-HAVE] Error encapsulation — the prompt widens the config replace window
- File: `cmd/roam/init.go:67`
- Smell: `runInit` uses `Lstat` and, only when the file is absent, later calls `writeYAMLBytes`. That helper writes a temp file and `rename`s it onto `config.yaml`. The interactive path now sits at the prompt between those two steps, so a config created while the question is open is replaced. Both calls can still print `Wrote` and exit 0. One process after another, with the file already present at start, is what `TestInitSecondRunLeavesConfigBytesUnchanged` and `TestInitExistingConfigIsLeftUnchanged` lock. The directory is mode `0700`.
- Change: Not applied. An exclusive create inside `runInit` would close the race. `writeYAMLBytes` stays shared with provider and agent updates, which must replace an existing file. This is not injection, a missing authz check, or a swallowed error on the path the tests run.
- Status: deferred

## Tests
`PATH="/home/ash/.local/go/bin:$PATH" go test ./cmd/roam/ -count=1 -run 'Init|init'`

```
ok  	github.com/AliSaleemHasan/roam/cmd/roam	0.012s
```

No production file was edited. `cmd/roam/init_test.go` was not modified.

## Follow-ups
- A symlink stored as the workspace root is still resolved later by `ValidateWorkspacePath` in `internal/config/paths.go`. That containment policy is outside this diff.
- `filepath.Join(home, rest)` drops `home` when `rest` is absolute, so a typed `~//code` becomes `/code`. A normal `~/code` stays inside the home directory. The plan asks for `filepath.Join`.
- The empty-root sentence in `writeEmptyRootHint` has no locked test in this diff. Adding one would edit tests, which this pass does not do.
