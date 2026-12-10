# Issue index

Project: Roam — welcome menu
Issues: 4  Layers: 4  Roots: issue-128

## Layers

| layer | issues |
|---|---|
| 0 | issue-128 |
| 1 | issue-129 |
| 2 | issue-130 |
| 3 | issue-131 |

## DAG

```mermaid
flowchart TB
  issue-128 --> issue-129
  issue-129 --> issue-130
  issue-130 --> issue-131
```

## Issues

| id | parent | branch | title | domain | deps | file |
|---|---|---|---|---|---|---|
| issue-128 | — | issue/issue-128 | Move Diff and Stop onto the open session | ui | — | [issue-128.md](./issue-128.md) |
| issue-129 | — | issue/issue-129 | Shape the menu as Welcome and open sessions | ui | issue-128 | [issue-129.md](./issue-129.md) |
| issue-130 | — | issue/issue-130 | Open create or update session in a modal | ui | issue-129 | [issue-130.md](./issue-130.md) |
| issue-131 | — | issue/issue-131 | Open Create project and Device from the menu | ui | issue-130 | [issue-131.md](./issue-131.md) |
