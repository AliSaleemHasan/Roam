---
id: issue-011
title: Define Forge interface and implement drone/go-scm adapter
parent: null
branch: issue/issue-011
deps: [issue-002]
source_tasks: [task-005]
domain: api
---

# issue-011: Define Forge interface and implement drone/go-scm adapter

## Intent
Abstract remote Git hosting behind a thin 6-method `Forge` interface and implement the multi-forge `drone/go-scm` driver covering GitHub, GitLab, Bitbucket, Gitea, and Forgejo.

## Inputs
- `docs/plan/plan.md` §4
- `issue-002` (`internal/logging`)

## Outputs
- `internal/forge/forge.go`, `internal/forge/goscm.go`

## Sub-tasks
1. Define the `Forge` interface (`ListPRs`, `GetPR`, `GetPRDiff`, `CommentPR`, `ListChecks`, `MergePR`) with normalized Go types.
2. Implement `GoSCMDriver` wrapping `github.com/drone/go-scm` for GitHub, GitLab, Bitbucket, and Gitea/Forgejo with 15s HTTP timeouts.
3. Add remote URL parser inferring `(forgeType, owner, repo)` from SSH and HTTPS `git remote` URLs.

## Acceptance criteria
- [ ] Remote URL parser handles SSH and HTTPS URLs for GitHub, GitLab, Bitbucket, and custom Gitea/Forgejo hosts.
- [ ] All 6 `Forge` methods succeed against recorded `httptest` fixtures without live network calls.
- [ ] Upstream 401/403/404/429 errors normalize to typed sentinel errors.

## Test strategy
Unit tests in `internal/forge/goscm_test.go` using `net/http/httptest` fixtures and URL parsing tables.
