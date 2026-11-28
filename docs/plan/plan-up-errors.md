# Roam up error guidance — implementation plan

## 1. Executive summary and problem statement

A person running `roam up` on their own machine hits failures that name an internal condition and stop. They cannot tell whether to open the Tailscale DNS page, pass `--owner` with their Tailscale login, or switch to `roam up --lan --bind-lan`. This slice changes every user-visible `roam up` error so the same line states the failure and the next action. Research is in `docs/research/roam-up-error-guidance.md`.

Non-goals:
- Changing who may connect, Funnel, or the owner lock.
- Printing account emails, auth keys, or pairing tokens.
- Rewriting the v0.1 product. That plan stays at `docs/plan/plan-v0.1.md`.
- Guessing a MagicDNS hostname when the node status is not known.

## 2. MVP scope vs later

| Capability | MVP | Later | Reason |
|---|---|---|---|
| `roam up` stderr | Every returned and wrapped error includes one next action | Localized messages | The user is blocked today |
| Tailscale HTTPS failure | Wrapper names MagicDNS and HTTPS Certificates | Parse every future tsnet sentence | The current sentence is the one people see |
| Empty WhoIs address | Tell the user to pass `--owner` with the Tailscale login | Look up the node IP automatically | The lookup has no address today |
| `:443` with no host | Say the listener is inside the tailnet and give the LAN command | Print a discovered MagicDNS URL | Inventing the name can be wrong |
| LAN flag errors | Keep the existing phrase and add the full command | None | An existing test matches `--bind-lan requires --lan` |

## 3. System architecture

`roam up` is one local process. Without `--lan` it listens with `tsnet` `ListenTLS` on `:443` and then locks an owner. With `--lan` it listens on loopback or, with `--bind-lan`, on a private IPv4 address. Errors are printed as `roam up: %v` on stderr. This change stays inside that process. It does not add a service, a database table, or a browser page.

```mermaid
flowchart LR
  User["Person at the terminal"] --> Up["roam up"]
  Up --> Tsnet["tsnet ListenTLS :443"]
  Up --> Lan["LAN listener"]
  Tsnet --> Err["stderr: failure plus next action"]
  Lan --> Err
```

Trust boundary: stderr is the operator's terminal. The tailnet stays private. Funnel stays off.

## 4. Tech stack and trade-offs

| Layer | Choice | Alternatives considered | Why this one |
|---|---|---|---|
| Language | Go, existing `cmd/roam` | A separate help binary | The error is already returned there |
| Copy | One sentence after the failure | A URL-only link | A link did not tell the user which switch to flip |
| Tests | New `cmd/roam` test file | Editing `up_lan_test.go` | Existing tests stay frozen |

## 5. Data models

No new stored data. `daemon_meta.owner_login` is unchanged. No new index, cache, or migration.

```mermaid
erDiagram
  DAEMON_META {
    string owner_login
  }
```

## 6. API and event contracts

No new HTTP route. The contract is stderr text from `roam up`.

| Condition | stderr must include |
|---|---|
| Owner lookup with no address | `remote address required` and `--owner` and that the value is the Tailscale login, not the machine name |
| Listen address with an empty host, including `:443` | `has no reachable host` and `roam up --lan --bind-lan` and that the listener is inside the tailnet |
| Upstream text `you must enable HTTPS in the admin panel` | `MagicDNS` and `HTTPS Certificates` |
| `--bind-lan` without `--lan` | `--bind-lan requires --lan` and `roam up --lan --bind-lan` |
| `--addr` without `--lan` | `--addr requires --lan` |
| `--lan` without an owner | `--owner` |
| No private IPv4 | `no private LAN IPv4` and what to check |

Auth is unchanged. Messages are not idempotent operations. No problem+json document; this is a CLI.

## 7. Errors and resilience

No retries and no new timeout. A Let's Encrypt duplicate-certificate error, when recognized, tells the user to wait rather than request again. Unknown errors still print, with a short next step only when the failure is one of the cases above. QR and discovery failures name the subsystem and say the server can still be running when the print fails.

## 8. Testing

New tests in one file under `cmd/roam/` call the public command or the exported helper and assert the substrings in section 6. No live tailnet and no live Let's Encrypt. Existing tests are not edited. Not tested: a real admin-console click, or a real certificate rate limit.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Make every roam up error name the next action | — | One issue. Messages only, plus the owner-address hint. |

## 10. Security and compliance

In scope: not leaking auth keys, pairing tokens, or the account email. The tailnet is not opened. Out of scope: changing WhoIs policy, Funnel, or the certificate ledger.

## 11. Rollout and operations

No migration and no flag. Rollback is reverting the message change. The binary the user already built does not pick this up until they rebuild.
