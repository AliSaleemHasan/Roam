# Static landing page and 3-step quickstart (`site/`)

The `site/` workspace builds an air-gapped static Vite + Tailwind CSS + TypeScript landing page for Roam with sticky anchor navigation, a 3-step quickstart with copy-to-clipboard buttons and live-region feedback, 4 architecture differentiators, security overview, and YAML config examples.

## Sub-features

- `site-build` runs TypeScript type-checking (`tsc --noEmit`) and `vite build` with relative asset paths (`base: './'`) into `site/dist/`.
- `site-airgap` proves `site/dist/index.html` and bundled assets contain zero external scripts, stylesheets, iframes, trackers, or runtime network/API calls.
- `site-a11y-layout` proves semantic landmarks (`header`, `nav`, `main`, `footer`), single `<h1>`, skip link, `:focus-visible`, responsive CSS rules, 4 differentiators, and 3-step quickstart copy.
- `site-copy-buttons` executes the real built JS bundle from `site/dist/` against all `[data-copy]` quickstart buttons (`install.sh`, `roam up`, `roam devices list`), verifying clipboard payload, `"Copied"` label + `[aria-live]` announcement, and 2000ms reset.

## How to get to it (user POV)

- Run `npm --prefix site run build` to type-check and build `site/dist/`.
- Run `node --test site/tests/site.test.mjs` to verify the built output and interactive copy-button bundle.
- Optionally preview locally with `npm --prefix site run preview -- --host 127.0.0.1 --port 4173`.

## Driving it with control-roam.sh

Preconditions:

- `ROAM_VERIFY_RUN_ID`, `ROAM_VERIFY_SCRATCH`, and `ROAM_VERIFY_EVIDENCE` are exported.
- `node` and `npm` are on `PATH`, and `site/node_modules/` is installed (run `npm ci --prefix site` on a fresh checkout if absent).
- `.agents/skills/verify-roam/scripts/control-roam.sh doctor` reports `status=OK` (after `launch`).

- **Type-check and static build.** Build the static bundle. Run `.agents/skills/verify-roam/scripts/control-roam.sh site --evidence "$ROAM_VERIFY_EVIDENCE/static-site/build.txt" -- build`. Exit code is `0`, `tsc --noEmit && vite build` succeeds with zero errors, and `site/dist/index.html` plus `site/dist/assets/*` are emitted.
- **Automated bundle & copy-button tests.** Run `.agents/skills/verify-roam/scripts/control-roam.sh site --evidence "$ROAM_VERIFY_EVIDENCE/static-site/test.txt" -- test`. Exit code is `0` and all three Node test cases pass (`pass 3`, `fail 0`).

## Gotchas

- `site/` is separate from the root `Makefile`; `make test` does not build or test `site/`.
- Both `site/node_modules/` and `site/dist/` are gitignored; `npm --prefix site run build` and `node --test site/tests/site.test.mjs` overwrite `site/dist/` without dirtying `git status`.
- On a fresh clone without `site/node_modules/`, run `npm ci --prefix site` before driving `control-roam.sh site`.
- `web/` (the future Roam Web UI) is still an empty placeholder directory and is distinct from `site/`.
