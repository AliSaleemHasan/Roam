---
id: issue-127
title: Add clean approachable terminal-inspired semantic accent tokens
parent: null
branch: issue/issue-127
deps: [issue-125]
source_tasks: [task-004]
domain: ui
---

# issue-127: Add clean approachable terminal-inspired semantic accent tokens

## Intent

Give Roam subtle, terminal-inspired semantic color accents that look refined and approachable for all users—both technical and non-technical—implemented cleanly through CSS custom properties in `tokens.css` with zero code slop, zero hardcoded hex literals in components, and full light/dark WCAG-AA parity.

## Inputs

- `web/src/theme/tokens.css`, `web/src/theme/tokens.test.ts`, `web/src/theme/tokens.elevation.test.ts`.
- `web/src/components/MarkdownContent.tsx`, `web/src/components/SessionStream.tsx`, `web/src/components/CodeBlock.tsx`.

## Outputs

- Updated `web/src/theme/tokens.css` defining clean, restrained terminal-inspired semantic tokens in both dark and light modes (`--color-accent-code` soft cyan for inline code & file chips, `--color-status-working` calm emerald for active/working pulse, `--color-status-thinking` soft amber for thinking state, crisp readable `--color-link`, plus existing elevated charcoal `#111113`/`#18181b`/`#202024` surfaces).
- Clean token application in `MarkdownContent.tsx` (inline code, file chips, blockquote left accent, list markers) and `SessionStream.tsx` (working/thinking indicator accent).
- New test `web/src/theme/tokens.terminal.test.ts` locking the new semantic tokens and verifying both `tokens.test.ts` and `tokens.elevation.test.ts` remain green.
- Full `make build-pwa` + `verify-roam` browser screenshot verification.

## Sub-tasks

1. Add `--color-accent-code`, `--color-status-working`, and `--color-status-thinking` (light + dark + `@supports light-dark()` + `@theme inline`) in `web/src/theme/tokens.css` with WCAG-AA contrast and zero retired washes.
2. Apply those semantic utility classes cleanly to inline code/file chips/blockquote rules in `MarkdownContent.tsx` and the active indicator in `SessionStream.tsx`.
3. Add `web/src/theme/tokens.terminal.test.ts` and verify full `web` tests, `make build-pwa`, and `verify-roam` desktop/mobile browser screenshots.

## Acceptance criteria

- [ ] `web/src/theme/tokens.css` defines `--color-accent-code`, `--color-status-working`, and `--color-status-thinking` with full light/dark parity and `@theme inline` mappings, keeping `tokens.test.ts` and `tokens.elevation.test.ts` green. Evidence: `npm --prefix web test -- src/theme/`.
- [ ] `MarkdownContent.tsx` and `SessionStream.tsx` use only semantic token classes (zero hardcoded hex literals) for inline code, file chips, blockquote accents, and working/thinking cues. Evidence: `npm --prefix web run typecheck && npm --prefix web test`.
- [ ] `make build-pwa` embeds the updated PWA into `./bin/roam`, and `verify-roam` headless Chrome UI E2E passes across mobile (`390x844`) and desktop (`1440x900`) viewports with zero console/page errors and inspected screenshots. Evidence: `make build-pwa` + `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- web`.

## Test strategy

Run `npm --prefix web run typecheck`, `npm --prefix web test`, `make build-pwa`, `go test -race ./internal/session/... ./internal/server/...`, and `.agents/skills/verify-roam/scripts/control-roam.sh ui --evidence-dir "$ROAM_VERIFY_EVIDENCE/ui" -- web` (visually inspect surviving screenshots, then `cleanup`).
