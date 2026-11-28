# Architecture notes

## Decisions

- This drill is only the `roam up` error text. The v0.1 product plan is kept at `docs/plan/plan-v0.1.md`.
- Every user-visible `roam up` error keeps the failure and adds one next action. No auth keys, pairing tokens, or account emails in the hint.
- Missing owner address: tell the user to pass `--owner` with the Tailscale login from the admin console, not the machine name.
- Listen address `:443` with an empty host: say the listener is inside the tailnet, and that phone-on-Wi-Fi testing is `roam up --lan --bind-lan`.
- Upstream `tsnet` HTTPS failure: name MagicDNS and HTTPS Certificates on the tailnet DNS page. A Let's Encrypt duplicate-certificate refusal says to wait, not to request again.
- One task, `task-001`, implemented on `merge/progress-till-now`. Do not merge to `main`.
