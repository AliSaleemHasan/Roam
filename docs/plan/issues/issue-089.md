---
id: issue-089
title: Rebuild embedded PWA and verify full MVP live with real agents
parent: null
branch: issue/issue-089
deps: [issue-085, issue-087, issue-088]
source_tasks: [task-006]
domain: test
---

# issue-089: Rebuild embedded PWA and verify full MVP live with real agents

## Intent

With live WebSocket streaming (`issue-082`/`083`), universal real-PTY bridging (`issue-084`), xterm.js + rich block rendering (`issue-085`), end-to-end voice input (`issue-086`/`087`), and mounted session controls (`issue-088`) in place, rebuild the embedded PWA binary (`make build-pwa`) and prove the entire MVP works end-to-end in a real browser against `./bin/roam up --lan` and real local agents (`grok` PTY and `agy` ACP).

## Inputs

- `Makefile` (`build-pwa`)
- `.agents/skills/verify-roam/scripts/ui-e2e.mjs`
- `.agents/skills/verify-roam/scripts/control-roam.sh`
- Real local binaries (`./bin/roam`, `grok`, `agy`)

## Outputs

- Rebuilt `web/dist` and embedded `./bin/roam` via `make build-pwa`.
- Updated `.agents/skills/verify-roam/scripts/ui-e2e.mjs` exercising the complete live MVP against real `./bin/roam up --lan`:
  1. Pair device and confirm Projects (git + non-git missing-folder creation) and discovered models (`grok` + `agy`).
  2. Start a real `grok` (PTY) session, verify live terminal output streams over `/ws` into the xterm.js `TerminalView`, send a prompt from the frontend `VoiceInputBar`, confirm the composer clears, and observe live output back from `grok`.
  3. Start a real `agy` (ACP) session, send a prompt from the frontend, and verify live streamed output arrives over `/ws`.
  4. Verify voice input controls (dictation button behavior + multipart audio endpoint validation), **Diff** drawer toggle, **Stop** session, and **Resume / Handoff** modal.
- Surviving desktop (1440×900) and mobile (390×844) screenshots visually inspected under `/tmp/roam-verify-*`.

## Sub-tasks

1. Run `make build-pwa` to compile `web/dist` and embed it into `./bin/roam`.
2. Extend `.agents/skills/verify-roam/scripts/ui-e2e.mjs` to test real `grok` (PTY) send/receive in `TerminalView`, real `agy` (ACP) send/receive over `/ws`, voice input UI & audio endpoint, Diff drawer, Stop, and Resume/Handoff controls.
3. Run the full verification suite (`npm --prefix web test`, `go test -tags embedweb -race -count=1 ./...`, and `.agents/skills/verify-roam/scripts/control-roam.sh ui -- all`) and visually inspect the captured desktop and mobile screenshots.

## Acceptance criteria

- [ ] In the real browser against `./bin/roam up --lan`, a live `grok` (PTY) session renders live terminal output over `/ws`, accepts a prompt sent from the frontend, clears the composer, and streams real `grok` output back.
- [ ] In the real browser against `./bin/roam up --lan`, a live `agy` (ACP) session accepts a prompt and streams live output over `/ws`.
- [ ] Voice input controls, Stop, Resume/Handoff modal, and Diff drawer all work in the real browser with zero console/page errors (connected features: Projects, Sessions, Device tabs).
- [ ] `npm --prefix web test`, `make build-pwa`, `go test -tags embedweb -race -count=1 ./...`, and `control-roam.sh ui -- all` all pass with visually verified screenshots.

## Test strategy

Run `make build-pwa`, `npm --prefix web test`, `PATH="/home/ash/.local/go/bin:$PATH" go test -tags embedweb -race -count=1 ./...`, and `.agents/skills/verify-roam/scripts/control-roam.sh ui -- all` against the real `./bin/roam up --lan` binary, visually reading the surviving desktop and mobile PNG screenshots in `/tmp/roam-verify-*`.
