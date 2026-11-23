# Phase 1 — Remote Access & Tailscale Security Notes

## 1. How Users Open the Website Remotely (v0.1)
- The Go daemon embeds the mobile Web UI / PWA inside the binary (`//go:embed`) — no cloud server, no port forwarding.
- User installs **Tailscale** (free plan) on their phone and runs `./daemon up` on their laptop.
- Embedded **`tsnet`** joins their private tailnet and calls `s.ListenTLS("tcp", ":443")`, getting an automatic Let's Encrypt HTTPS URL (`https://<hostname>.<tailnet>.ts.net`) — required for mobile mic access, `wss://` WebSockets, and PWA install.
- Terminal prints a **QR code** (`/pair?code=<one-time-token>`). Scanning it on 5G or any Wi-Fi opens the PWA directly over encrypted WireGuard.
- *(Optional `--lan` flag binds to local Wi-Fi IP for quick testing without Tailscale.)*

---

## 2. 3-Layer Security (Ensuring No One Else Can Connect)

1. **Zero Public Exposure (Network Layer)**
   - Bind *only* to the `tsnet` listener (never `0.0.0.0` public internet) and keep **Tailscale Funnel disabled**. The service does not exist on the public internet.

2. **Owner-Only Tailscale Identity Lock (`WhoIs` Middleware)**
   - Even if other people share the same tailnet, call `lc.WhoIs(r.Context(), r.RemoteAddr)` on every HTTP/WebSocket request.
   - Reject tagged/shared nodes and any caller whose `UserProfile.LoginName` does not match the owner (`403 Forbidden`).

3. **One-Time QR Pairing + Device Session Cookie (App Layer)**
   - `./daemon up` generates a 32-byte random pairing token (`crypto/rand`), stores its SHA-256 hash in SQLite (5-min TTL), and prints it as a QR code.
   - Scanning `/pair?code=...` verifies and **burns** the one-time code, creates a `device_id` in SQLite, and sets an `HttpOnly; Secure; SameSite=Strict` session cookie.
   - Validate `Origin` on WebSocket upgrades (`wss://`) to block CSWSH.
   - Terminal logs every paired device and supports instant revocation (`./daemon devices revoke <id>`) plus `--no-pair` mode to lock out new devices.

---

## Security Guarantee
To connect, a client must simultaneously:
1. Be inside the user's private encrypted WireGuard tailnet,
2. Match the exact Tailscale owner identity (`WhoIs`), **and**
3. Hold a valid paired-device session cookie created by scanning a 5-minute one-time QR code from the laptop terminal.
