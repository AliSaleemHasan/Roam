# Architecture notes

## Decisions

- This drill is only the `roam up` error text. The v0.1 product plan is kept at `docs/plan/plan-v0.1.md`.
- Every user-visible `roam up` error keeps the failure and adds one next action. No auth keys, pairing tokens, or account emails in the hint.
- Missing owner address: tell the user to pass `--owner` with the Tailscale login from the admin console, not the machine name.
- Listen address `:443` with an empty host: say the listener is inside the tailnet, and that phone-on-Wi-Fi testing is `roam up --lan --bind-lan`.
- Upstream `tsnet` HTTPS failure: name MagicDNS and HTTPS Certificates on the tailnet DNS page. A Let's Encrypt duplicate-certificate refusal says to wait, not to request again.
- One task, `task-001`, implemented on `merge/progress-till-now`. Do not merge to `main`.

## Pairing-code drill

- The active plan is the missing pairing code. The error-guidance plan is kept at `docs/plan/plan-up-errors.md`.
- The pair page reads only `location.search` `code`. The file server does not strip the query. A path token is invisible to the page.
- Measured with `rsc.io/qr` v0.2.0: an 81-byte level-M pair URL is 37 modules, 90 columns with the `██` renderer and a 4-module quiet zone.
- Ship `/pair/<token>`, still accept `?code=`, and draw a half-block QR of at most 80 columns.
- Do not edit the owner-mismatch guide test. Do not invent a tailnet hostname. Do not merge to `main`.
