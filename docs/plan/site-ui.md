# Site UI

The static site is the public front door for Roam: a private phone window onto a coding agent that stays on the desk. The page should feel like that desk, not like a SaaS template.

This note does not replace `docs/plan/plan.md`.

## What changes

The landing opens with one headline, one sentence, and one action. A single canvas scene is the only motion: a phone and a host on a desk, joined by a wire, turning slowly. People who want the architecture open a disclosure, or follow Security and Providers.

Security and Providers keep every documented fact and every YAML sample. They lose the uppercase badges and the repeated card grid.

## Tokens

| Name | Light | Dark | Role |
| --- | --- | --- | --- |
| paper | `#e7f2ec` | `#101916` | page |
| ink | `#102019` | `#e7f2ec` | text and object edges |
| mist | `#3c5348` | `#a9bdb4` | secondary text |
| filament | `#7a4e0c` | `#e4c56a` | the wire, focus, current nav |
| signal | `#0e5c48` | `#14614d` | the one filled button |
| stage | `#d7e7de` | `#0c1411` | the hero well |

Type is a serif display stack already on the machine (`Iowan Old Style`, Palatino, Georgia) for headlines, and the system sans for everything else. No downloaded fonts.

## Layout

Left aligned. The hero is two columns from 880px: words, then the stage. Under that, three commands in one list (download, `roam up`, scan the QR), each with a copy button. Long copy sits in native `<details>`.

```
Roam                 Overview   Security   Providers

The agent stays
on the desk.                 [ phone —— wire —— host ]
The phone is only
the window.                  [ Pause motion ]

A single binary…
[ Copy roam up ]  How it starts

download the single binary                 Copy
roam up                                    Copy
scan the QR over Tailscale                 Copy

▸ What the phone shows
▸ The private boundary
▸ Agents and models
```

## Scene

Y-up, camera on +z looking at the origin. A point at (1, 0, 0) with yaw 0 projects to the right of center. The loop pauses when the visitor asks, when the OS asks for less motion, when the tab is hidden, and when the stage is off-screen. Reduced motion draws one still frame and hides the pause control. No three.js, no network, no extra dependency.

## Refused

Slate and sky cards, all-caps eyebrows, step badges, identical rounded cards, a cream page with a clay accent, and a neon line on black. The brass wire is the only bright mark, and it lives in the scene.
