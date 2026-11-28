# Site UI

The static site is the public front door for Roam: a private phone window onto a coding agent that stays on the desk. The page should feel like that desk, not like a SaaS template.

This note does not replace `docs/plan/plan.md`.

## What changes

The landing opens with a draggable scene: a phone whose screen is a session, cabled to a stack of work on the machine. The headline beside it is one short sentence. People who want the architecture open a disclosure, or follow Security and Providers.

Security and Providers keep every documented fact and every YAML sample. They lose the uppercase badges and the repeated card grid.

## Tokens

| Name | Light | Dark | Role |
| --- | --- | --- | --- |
| ground | `#ffffff` | `#000000` | page |
| ink | `#1a1a1a` | `#f2f2f2` | text and the filled button |
| quiet | `#4d4d4d` | `#b5b5b5` | secondary text |
| rule | `#767676` | `#8a8a8a` | rules between commands |
| command | `#1c1c1c` | `#141414` | the command chip |

Type is the system sans for everything, including the headline. No downloaded font, no display serif.

## Layout

Left aligned, one column, about 40rem wide. The hero is the headline. Under that, three commands in one list (download, `roam up`, scan the QR), each with a copy button. Long copy sits in native `<details>`.

```
Roam                 Overview   Security   Providers

The agent stays
on the desk.
The phone is only
the window.

A single binary…
[ Copy roam up ]  How it starts

download the single binary                 Copy
roam up                                    Copy
scan the QR over Tailscale                 Copy

▸ What the phone shows
▸ The private boundary
▸ Agents and models
```

## Refused

The mint page, the brass accent, the display serif, and the flat wireframe toy. Also refused: slate and sky cards, all-caps eyebrows, step badges, identical rounded cards, a cream page with a clay accent, and a neon line on black. The hero that replaced them is a lit model you can drag.
