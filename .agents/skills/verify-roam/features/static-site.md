# Static landing page, Security docs, and Providers/Agents YAML docs (`site/`)

The `site/` workspace builds a multi-page, air-gapped static Vite + Tailwind CSS + TypeScript site for Roam (`dist/index.html`, `dist/security/index.html`, `dist/providers/index.html`). The landing opens with a draggable phone-and-stack scene and a short headline, then three copyable commands (download, `roam up`, QR). Longer differentiator copy sits in disclosures. Security documents the 3-layer zero-trust boundary. Providers documents custom agents, models, and local skills with copyable schema-valid YAML.

## Sub-features

- `site-build` runs TypeScript type-checking (`tsc --noEmit`) and multi-page `vite build` with relative asset paths (`base: './'`) emitting `site/dist/index.html`, `site/dist/security/index.html`, and `site/dist/providers/index.html`.
- `site-airgap` proves all built HTML routes and bundled assets contain zero external scripts, stylesheets, iframes, trackers, broken internal links, or runtime network/API calls.
- `site-a11y-layout` proves semantic landmarks (`header`, `nav`, `main`, `footer`), single `<h1>`, skip link, `:focus-visible`, responsive CSS rules, the differentiator phrases, and the download / `roam up` / QR quickstart copy.
- `site-copy-buttons` executes the real built JS bundle from `site/dist/` against all `[data-copy]` quickstart buttons (`install.sh`, `roam up`, `roam devices list`), verifying clipboard payload, `"Copied"` label + `[aria-live]` announcement, and 2000ms reset.
- `site-security-docs` proves `site/dist/security/index.html` documents the 3-layer zero-trust boundary and out-of-scope threats with zero real secrets or internal hostnames.
- `site-providers-docs` proves `site/dist/providers/index.html` documents custom agents, providers, and local skills with copyable `agents.yaml` and `providers.yaml` examples that validate strictly against the `internal/config` schema.

## How to get to it (user POV)

- Run `npm --prefix site run build` to type-check and build `site/dist/` (`index.html`, `security/index.html`, `providers/index.html`).
- Run `node --test site/tests/*.test.mjs` to verify the built multi-page output, docs content/YAML schema, and interactive copy-button bundle.
- Optionally preview locally with `npm --prefix site run preview -- --host 127.0.0.1 --port 4173`.

## Driving it with control-roam.sh

Preconditions:

- `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH`, and `ROAM_VERIFY_EVIDENCE` are exported.
- `node` and `npm` are on `PATH`, and `site/node_modules/` is installed (run `npm ci --prefix site` on a fresh checkout if absent).
- `.agents/skills/verify-roam/scripts/control-roam.sh doctor` reports `status=OK` (after `launch`).

- **Type-check and multi-page static build.** Build the static bundle. Run `.agents/skills/verify-roam/scripts/control-roam.sh site --evidence "$ROAM_VERIFY_EVIDENCE/static-site/build.txt" -- build`. Exit code is `0`, `tsc --noEmit && vite build` succeeds with zero errors, and `site/dist/index.html`, `site/dist/security/index.html`, `site/dist/providers/index.html`, plus `site/dist/assets/*` are emitted.
- **Automated bundle, docs & copy-button tests.** Run `.agents/skills/verify-roam/scripts/control-roam.sh site --evidence "$ROAM_VERIFY_EVIDENCE/static-site/test.txt" -- test`. Exit code is `0` and all six Node test cases across `site/tests/docs.test.mjs` and `site/tests/site.test.mjs` pass (`pass 6`, `fail 0`).

## Gotchas

- `site/` is separate from the root `Makefile`; `make test` does not build or test `site/`.
- Both `site/node_modules/` and `site/dist/` are gitignored; `npm --prefix site run build` and `node --test site/tests/*.test.mjs` overwrite `site/dist/` without dirtying `git status`.
- On a fresh clone without `site/node_modules/`, run `npm ci --prefix site` before driving `control-roam.sh site`.
- `web/` (the future Roam Web UI) is still an empty placeholder directory and is distinct from `site/`.
