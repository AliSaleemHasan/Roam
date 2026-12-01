# Pairing code survives the scan — implementation plan

## 1. Executive summary and problem statement

A person who scans the `roam up` QR, or opens the printed pair link, lands on the phone and sees "Missing pairing code" even though the terminal showed a code. The pair page reads only the `code` query parameter. The printed QR is 90 columns wide, so an 80-column terminal wraps it and the phone does not open the encoded URL. This slice makes the token part of the path, teaches the page to read that path and the old query, and draws a QR that fits in 80 columns.

- Do not change who may pair, how long a token lasts, or the single-use rule.
- Do not invent a tailnet hostname in an error string.
- Do not edit the owner-mismatch guide test that locks an example hostname.
- Do not merge to `main`. Land on `merge/progress-till-now`.
- Do not change the marketing site.

## 2. MVP scope vs later

| capability | MVP | Later | Reason |
|---|---|---|---|
| Read token from `/pair/<token>` and from `?code=` | yes | — | The page currently ignores the path, so a visible token still looks missing |
| Print and encode `/pair/<token>` | yes | — | The query form is what wraps, and scanners that drop the query keep the path |
| Half-block QR at most 80 columns | yes | — | The current symbol is 90 columns and wraps |
| PNG or browser QR | no | yes | The terminal is where `roam up` already prints the code |
| Shorter tokens | no | no | 32 bytes stays; the path form of the measured example already fits one line |

## 3. System architecture

`roam up` generates one token, prints `base + "/pair/" + token`, and renders that URL as a QR on stdout. The phone opens that URL. The static handler serves the PWA shell and leaves the path and query untouched. The shell treats `/pair` and `/pair/<token>` as the pair route, reads the token from the path segment or from `?code=`, and posts it once to `/api/v1/pair`.

```mermaid
flowchart LR
  up[roam up]
  term[terminal URL and QR]
  phone[phone browser]
  pwa[pair page]
  api["POST /api/v1/pair"]
  up --> term --> phone --> pwa --> api
```

Trust boundary: the token is a bearer secret for five minutes. It is already printed in the terminal. Moving it from the query to the path does not expose it to a new party. The tailnet or the LAN is still the network boundary. The browser origin check is unchanged.

## 4. Tech stack and trade-offs

| layer | choice | alternatives considered | why this one |
|---|---|---|---|
| Token placement | path segment `/pair/<token>` | query only; hash fragment | The page's search string is the only thing it reads today, and a hash is not sent in a way the current reader sees. The path survives a dropped query |
| QR drawing | half-blocks, one column per module, quiet zone 4, level M | keep `██`; drop the quiet zone; drop to level L | Tailscale fixed the same `██` overflow with half-blocks. The quiet zone is required by the QR spec. Level M stays |
| Reader | path first, then `code` query | path only | Old links and tests that open `?code=` still pair |

## 5. Data models

No new stored entity. The token remains a 32-byte random value, stored only as a SHA-256 hash, single-use, five-minute TTL. The path segment is that same raw-URL base64 string. It is not a row id.

```mermaid
erDiagram
  PAIRING_TOKEN {
    string hash
    datetime expires_at
  }
```

No new index. No migration. No client cache of the token.

## 6. API and event contracts

`POST /api/v1/pair` is unchanged.

- Body: `code` string, `device_name` string.
- Auth: Tailscale WhoIs or the LAN owner check already on that route. The body carries the token.
- Success: device id and tailscale user, and the device cookie.
- Empty code: 401, the existing no-code sentence.
- Used or expired code: 401, the existing five-minute sentence.
- Idempotency: the token is single-use. A second post gets the used-code 401.

The new URL is `GET {base}/pair/{token}`. `{token}` is one segment, `[A-Za-z0-9_-]+`. `GET {base}/pair?code={token}` still pairs.

## 7. Errors and resilience

No new retry loop. The page posts once. A 429 or a 5xx can retry, as it does now. A missing token still shows "Missing pairing code" and does not call the API. A wrapped QR is avoided by the width limit rather than by a second error channel. The user still has to open the new link once. Refresh spends the token. No guessed hostname is added to any message.

## 8. Testing

- Web: a new test renders the pair screen at `/pair/<token>` with an empty query, expects one post of that token, and expects the missing-code alert not to show. The existing `?code=` test stays green.
- CLI: a new test renders a level-M payload of at least 81 bytes and expects every QR line to be at most 80 columns, and expects the half-block cells to match the encoder's modules.
- The process tests that lock `{phone}/pair?code=` in the printed URL and the QR are updated because this plan changes that URL. The owner-mismatch guide test is not part of this slice.
- Not in this slice: a live phone camera, a live tailnet, or a screenshot of the marketing site.

## 9. Task breakdown

| id | title | deps | notes |
|---|---|---|---|
| task-001 | Read the pairing token from the path | — | `/pair/<token>` and `?code=` both post the token. `/pair/<token>` is the pair route. |
| task-002 | Print a path pair URL and a QR that fits | task-001 | Payload is `{base}/pair/{token}`. Half-block QR is at most 80 columns. |

## 10. Security and compliance

The token is still a bearer secret, still hashed at rest, still single-use, still five minutes. It will appear in the terminal and in the phone's address bar, which it already did in the query. Server logs that record the path will now include the token the same way query logs did. Do not add the token, an account email, or an auth key to an error hint. Out of scope: Funnel, public exposure, and changing the owner lock.

## 11. Rollout and operations

No migration and no flag. After the commits land, rebuild with `make build-pwa` and start `roam up` again. An older binary still has the 90-column QR and the query-only page. Rollback is reverting the two tasks. There is no feature flag. The signal that it worked is a pair URL whose path contains the token, a QR no wider than 80 columns, and a phone that posts that token instead of showing the missing-code alert.
