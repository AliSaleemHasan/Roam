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

## App shell drill

- The internal web app in `web/` should look like the site, not like a second product.
- The site tokens in `site/src/theme/tokens.css` are the colors: white and black, ink, quiet gray, hairline rule. No slate canvas and no sky accent.
- The site chrome is the template: wordmark, text nav with an underline on the current page, ink primary button, system font. The marketing 3D phone stays on the site.
- The phone is the main screen. A narrow window keeps one bottom nav with a safe area. A wide window uses the same nav as a top bar.
- Pairing, sessions, and the API stay as they are. This slice is presentation.
- Do not merge to `main`.

## Workspace-root drill

- A new install has no `~/.roam/config.yaml`, so every project path is rejected with "no workspace roots configured".
- `roam init` writes that file. The default root is the current directory. `roam init --root <path>` sets another existing directory. An existing file is left as it is.
- `roam up` still starts, and it prints that the user should run `roam init` when the list is empty.
- The site Start section shows `roam init` and a `config.yaml` example. A project path must be inside one of those roots.
- The phone form does not submit when no root is configured, and it rejects a path that is not inside a shown root. The server check stays.
- Do not merge to `main`.

## Cross-platform workspace root

- `roam init` must not assume Linux and must not use the current directory as the default root.
- On a terminal it asks for a folder. The suggestion is a `code` directory inside the home directory from `os.UserHomeDir`, joined with `filepath.Join`, so macOS, Windows, and Linux each get their own path.
- Enter accepts the suggestion. A typed path is the user's choice. A missing chosen directory is created only when its parent exists.
- `--root` stays non-interactive and does not create a missing directory.
- Without a terminal and without `--root`, init writes nothing and tells the user to pass `--root` or run it in a terminal.
- The site must not show `/home/you/code` as the path. It says the command asks, and the suggestion is inside the home directory.
- Do not merge to `main`.

## Install and home-directory wording

- The public install step must not be `curl | sh`. Windows cannot run that. The release already publishes a Windows zip and Unix tar.gz archives.
- The site shows the latest release page and names the archive for Windows, macOS, and Linux. It does not pipe a script into a shell.
- User-facing text must not say `~/.roam`. The directory is `.roam` inside the home directory, which the program already resolves with `os.UserHomeDir`.
- PTY agents and the Makefile stay out of this slice. They are not the install instructions.
- Do not merge to `main`.

## Session agent and model pickers

- The install-and-home plan is kept at `docs/plan/plan-install-home.md`.
- The session Agent and Model controls are dropdowns. The user cannot type an agent id or a model id.
- A session agent is a configured agent, or a configured provider whose id is not already an agent.
- The model list is the models that entry provides. An agent's own `models` win. If the agent lists none and a provider has the same id, that provider's models are the list. A provider-only entry uses its own models. Models from other providers are not offered.
- Create and handoff reject a model that is not in that configured list. An id that is not in the configured catalog still follows the existing engine check, so test doubles keep working.
- An empty catalog or an empty model list disables the controls and the submit button. There is no text fallback.
- Do not merge to `main`.
