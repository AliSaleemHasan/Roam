# Roam — Active Plan (Uniform Model Discovery, Missing Project Folders & Optional VCS)

See [plan-grok-and-non-git-projects.md](plan-grok-and-non-git-projects.md) for root causes and design.

## Dependency Graph

- `task-001` (`issue-078`): Unify agent model discovery across all CLI agents (generic ACP + universal `<command> models` probe) and forward `--model` in `PTYAdapter`
- `task-002` (`issue-079`): Handle missing project folders (`DIRECTORY_NOT_FOUND` vs `create_dir: true`) in `POST /api/v1/projects`
- `task-003` (`issue-080`): Make VCS (`.git`) optional in `SessionEngine` workspace acquisition and checkpoints
- `task-004` (`issue-081`, depends on `issue-078`, `issue-079`, `issue-080`): Add missing-folder UX in `ProjectsPanel`, rebuild embedded PWA, and verify all discovered agent models & non-git projects live in browser E2E
