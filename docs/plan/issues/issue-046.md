---
id: issue-046
title: Print a path pair URL and a narrow QR
parent: null
branch: issue/issue-046
deps: [issue-045]
source_tasks: [task-002]
domain: api
---

# issue-046: Print a path pair URL and a narrow QR

## Intent

`roam up` must print and encode `{base}/pair/{token}` for the tailnet URL and the LAN phone URL. The QR must use one column per module so a level-M symbol with a four-module quiet zone is at most 80 columns wide. The page from issue-045 already accepts that path.

The user ordered this URL change on 2026-11-28. These existing tests lock `{base}/pair?code=` and the two-column `██` art, and they are updated for that reason: `cmd/roam/up_test.go`, `cmd/roam/up_lan_test.go`, `cmd/roam/startup_ux_test.go`. Do not edit `cmd/roam/up_error_guide_test.go`. Do not add an invented tailnet hostname.

## Inputs

- `docs/research/pairing-code-missing.md`
- `cmd/roam/qr.go`
- `cmd/roam/up.go`
- issue-045's path reader

## Outputs

- Printed pair URL `{base}/pair/{token}`.
- QR art whose lines are at most 80 columns for an 81-byte payload.
- Half-block cells that match the encoder modules, quiet zone 4, level M.

## Sub-tasks

1. Add a test that a level-M payload of at least 81 bytes renders at most 80 columns and matches the encoder modules.
2. Point the tailnet and LAN pair URL and QR at `{base}/pair/{token}`, and update the three listed tests that still require `/pair?code=`.

## Acceptance criteria

- [ ] A rendered level-M QR of an 81-byte URL has no line longer than 80 columns.
- [ ] The tailnet pair line and its QR payload are `{base}/pair/{token}`.
- [ ] The LAN phone pair line and its QR payload are `{phoneURL}/pair/{token}`, not the bare phone URL.
- [ ] `cmd/roam/up_error_guide_test.go` is unchanged.

## Test strategy

New QR test in `cmd/roam`, plus the allowed edits listed above. Run `go test` on `./cmd/roam/`. No live tailnet. Record the frozen-test allow reason as: the user ordered the pair URL to carry the token in the path, and the QR to fit an 80-column terminal.
