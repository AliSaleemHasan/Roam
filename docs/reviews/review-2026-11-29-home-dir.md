# Code elevation — home-directory config wording

- Date: 2026-11-29
- Mode: auto-apply
- Scope: production diff after `54f0764` (commit `3b743ea`) in `site/providers/index.html`, `site/security/index.html`, and the `--config-dir` help string in `cmd/roam/init.go`. `DefaultDir` and the rest of the repo were not in scope.

## Summary
Reviewed the replacement of user-facing `~/.roam` paths with “the `.roam` directory in the home directory.” That matches `config.DefaultDir`, which still joins `os.UserHomeDir` and `.roam` and was not edited. Single responsibility holds: the flag usage string still describes one directory, and the HTML changes are captions and one security sentence. Open-closed, Liskov, and interface segregation do not apply: there is no variant switch, subtype, or interface. Dependency inversion does not apply: the pages are static markup, and `runInit` still calls `resolveConfigDir`, which still calls `config.DefaultDir` when `--config-dir` is empty. Repeating the home-directory phrase is the wording the issue requires, not a duplicated authz or path policy. The help string does not hide a different default. No new branch, catch, secret, user-controlled HTML, or fetch. YAML examples and their `data-copy` values are unchanged and still name environment variables and keychain keys, not secret values. Copy buttons stay `type="button"`. The lists on both pages were already fixed markup, so the frontend fetch and unbounded-list rules do not apply. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 0 / 0

## Findings
None. A leftover `~/` in these three locations, or a change to `DefaultDir`, would be MUST-FIX. `site/providers/index.html` and `site/security/index.html` do not contain `~/`. The `--config-dir` help string is `configuration directory (default: the .roam directory in the home directory)` and does not contain `~/`. `internal/config/loader.go` `DefaultDir` is unchanged. Wording preferences were not treated as findings. Production files were not edited.

## Tests
No production file was edited, so `node --test site/tests/*.test.mjs` and `go test ./cmd/roam/ -count=1 -run 'Init|Help|help'` were not re-run. The locked checks stay in `site/tests/home-directory.test.mjs` and `cmd/roam/init_help_test.go`. Those files were not modified.

## Follow-ups
None. `expandTypedRoot` still accepts a typed workspace root that starts with `~`. That code is outside the `--config-dir` help-string diff and was not changed.
