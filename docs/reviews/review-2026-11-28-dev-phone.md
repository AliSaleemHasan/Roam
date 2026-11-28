# Code elevation — dev-phone Makefile targets

- Date: 2026-11-28
- Mode: auto-apply
- Scope: `Makefile` (diff `5725968..HEAD` on `issue/issue-043`)

## Summary
Reviewed the phony `dev` and `dev-phone` targets added after `5725968`. Each depends on `build-pwa` and runs one fixed command: `./bin/roam up --lan` or `./bin/roam up --lan --bind-lan`. Liskov, interface segregation, and open-closed do not apply: there are no types, interfaces, or variant switches. Dependency inversion does not apply: the Makefile is the composition root, and `TestMakefileDevAndDevPhoneTargets` already parses the recipe text. Single responsibility holds: the PWA embed stays in `build-pwa`, and each new target only selects the `roam up` flags. Recipes are one line, use real tabs, are not prefixed with `-`, and are not shell-concatenated with untrusted input. `.PHONY` lists both names, so a file named `dev` cannot skip the recipe. `dev` does not pass `--bind-lan`, so laptop startup stays on the loopback listener; phone startup passes both flags the CLI already requires together. The literal `./bin/roam` matches `build-pwa`'s `-o bin/roam` and the frozen parser, which treats a basename of `roam` as the command and does not expand Make variables. No secrets, no new write path, and no authz check belongs in the Makefile. No MUST-FIX.

## Counts
- MUST-FIX found / applied: 0 / 0
- NICE-TO-HAVE found / applied: 1 / 0

## Findings

### [NICE-TO-HAVE] Performance — every start runs a clean npm install
- File: `Makefile:27`
- Smell: `dev` and `dev-phone` list phony `build-pwa` as a prerequisite. That target always starts with `npm ci`, then a production web build, asset copy, and `go build -tags embedweb`. `make dev` and `make dev-phone` therefore delete `web/node_modules` and reinstall before the server listens, even when `web/` and the Go sources have not changed. This is not an N+1 query, an unbounded list, or a transaction held across IO. The issue sub-task names `build-pwa` as the prerequisite, and it is the only target that produces the embedded binary.
- Change: Not applied. A lighter incremental target would be a new plan, not a local edit of these two recipes, and it would drop the prerequisite the issue requires.
- Status: deferred

## Tests
`go test -count=1 -timeout 60s -run 'TestMakefileDevAndDevPhoneTargets$' ./cmd/roam`

```
ok  github.com/AliSaleemHasan/roam/cmd/roam  0.010s
```

`make -n dev` and `make -n dev-phone` print the `build-pwa` recipe and then `./bin/roam up --lan` or `./bin/roam up --lan --bind-lan`.

No Makefile change. `cmd/roam/startup_ux_test.go` was not edited.

## Follow-ups
- Faster laptop or phone startup than a clean `npm ci` needs its own target. It is outside this diff.
- `make dev-phone` inherits the issue-042 listener: `--bind-lan` binds `0.0.0.0`, and the device cookie stays `Secure`, so a phone on `http://<lan-ip>` can still drop the pairing cookie. Those are not Makefile defects.
