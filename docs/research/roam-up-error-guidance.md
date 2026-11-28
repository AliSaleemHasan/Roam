# Roam up errors should name the next action

- Date: 2026-11-28
- Type: bug-postmortem
- Questions: What must a user do when `ListenTLS` says HTTPS is not enabled? Why does owner lookup fail with no remote address, and which command unblocks it? Why does listen address `:443` have no reachable host, and what should be printed instead? Which other `roam up` errors lack a next step? What must those messages not reveal?

## Recommendation

Every `roam up` error that reaches stderr should keep the failure and add one next action the user can take without reading the source. For the HTTPS line from `tsnet`, add that MagicDNS and HTTPS Certificates must both be on at the tailnet DNS page [S1][S4]. For the empty WhoIs address, tell the user to pass `--owner` with the Tailscale login from the admin console, not the machine name, because `lockOwner` calls `BootstrapOwner` with no `RemoteAddr` [S5]. For `:443` with an empty host, do not invent `127.0.0.1`; say the listener is inside the tailnet and that phone-on-Wi-Fi testing is `roam up --lan --bind-lan` [S2][S3][S5]. Do not print auth keys, cookie tokens, or the account email.

## Verdict table

| Option | User can act | Keeps tailnet private | Fits current code |
|---|---|---|---|
| Bare error only | No. The HTTPS line points at a URL, but Roam's own lines do not [S4][S5] | Yes | Current behavior |
| Message plus the next command or console step | Yes | Yes, if the text does not enable Funnel [S2] | One change in `cmd/roam` and `internal/transport` |
| Auto-fix every failure inside the process | Sometimes | Risk of guessing the wrong login | `WhoIs` still needs an address [S2][S5] |

## Findings

### HTTPS must be enabled, and MagicDNS too

`roam up` without `--lan` calls `tsnet` `ListenTLS` on `:443` [S5]. Tailscale documents that `ListenTLS` wraps connections with the Let's Encrypt certificate support that has to be turned on for the tailnet [S2]. The admin steps are: open the DNS page, enable MagicDNS, enable HTTPS Certificates, and accept that machine names and the tailnet DNS name go on the public certificate ledger [S1]. A Tailscale maintainer recorded that the error `you must enable HTTPS in the admin panel` is also what you get when HTTPS is on and MagicDNS is off, and that the point of a better message is that people can fix it without support [S4]. The ledger entry is the certificate DNS name, not a way to connect; access stays inside the tailnet [S1]. Funnel is a different listener and is what exposes a port to the public internet [S2].

### Owner lookup fails because no address is passed

`local.Client.WhoIs` takes the remote address of a connection [S2]. Roam's `BootstrapOwner` returns `remote address required for whois owner lookup` when `--owner` is empty and `RemoteAddr` is empty [S5]. `lockOwner` in `cmd/roam/up.go` calls that function with only `OwnerOverride` set [S5]. Passing `--owner` with the Tailscale login skips the lookup [S5]. The machine name is not that login.

### `:443` has no host because the listener address omits one

Go's `SplitHostPort` splits a `host:port` string into host and port [S3]. Roam treats an empty host, `0.0.0.0`, and `::` as not reachable and returns `listen address %q has no reachable host` [S5]. `ListenTLS("tcp", ":443")` is the documented tsnet call; the useful name is the node's MagicDNS name on the tailnet, not a blank host [S2]. `Server.TailscaleIPs` and `Server.Up` expose the node's own addresses after it has joined [S2]. Those addresses are not a browser URL by themselves. Phone-only testing already has another command: `roam up --lan --bind-lan` [S5].

### Other `roam up` lines

`--bind-lan requires --lan`, `--addr requires --lan`, and `roam up --lan requires --owner` name the missing flag but not the full command to run [S5]. `roam up --bind-lan found no private LAN IPv4 address` names the failure and not what to check [S5]. QR and discovery failures are printed as `roam up: qr:` and `roam up: discovery:` plus the underlying error [S5]. Upstream `tsnet` text is passed through `roam up: %v` with no extra step [S5].

### What not to print

Do not put `TS_AUTHKEY`, pairing tokens, or the account email into the hint. Certificate Transparency logs are public and append-only and record which domains a certificate was issued for [S7]. Tailscale says the published name is the machine name plus the tailnet DNS name, not an email address, and not to use a sensitive machine name [S1]. Repeating `ListenTLS` until Let's Encrypt refuses the same name hits the duplicate-certificate limit: 5 certificates for the exact same set of names per 7 days, and the error tells you when to retry [S6]. The hint for that case should say to wait, not to request another certificate.

## Trade-offs

A hint can become stale if a flag is renamed. Guessing a MagicDNS name when status has not arrived yet can print a wrong URL, so the hint should say how to find the name rather than invent one. Wrapping every unknown error with a generic "try --lan" would hide real bugs.

## Knowledge gaps

- Whether this repo's pinned `tailscale.com` build already includes the separate MagicDNS error from the June 2024 tsnet change [S4]. The user still saw the HTTPS sentence, so the wrapper must mention both switches either way.
- The exact `WhoIs` string that identifies the local tsnet node after `ListenTLS` returns. The docs show `WhoIs` on an incoming `RemoteAddr` and `TailscaleIPs` for the node's own addresses [S2]. They do not show one sample that locks the owner at startup.

## Sources

| id | tier | title | url | retrieved |
|---|---|---|---|---|
| S1 | 1 | Enabling HTTPS | https://tailscale.com/docs/how-to/set-up-https-certificates | 2026-11-28 |
| S2 | 1 | tsnet.Server | https://tailscale.com/docs/reference/tsnet-server-api | 2026-11-28 |
| S3 | 1 | net.SplitHostPort | https://pkg.go.dev/net#SplitHostPort | 2026-11-28 |
| S4 | 1 | tsnet HTTPS error also means MagicDNS is off | https://github.com/tailscale/tailscale/issues/12303 | 2026-11-28 |
| S5 | 1 | Roam `roam up` and owner lookup | https://github.com/AliSaleemHasan/roam/blob/merge/progress-till-now/cmd/roam/up.go | 2026-11-28 |
| S6 | 1 | Let's Encrypt rate limits | https://letsencrypt.org/docs/rate-limits/ | 2026-11-28 |
| S7 | 1 | Certificate Transparency | https://certificate.transparency.dev/ | 2026-11-28 |
