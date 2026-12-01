# Roam — Active Plan (Real ACP Discovery & Live Browser UI Verification)

See [plan-real-acp-discovery.md](plan-real-acp-discovery.md) for the full architecture and root-cause analysis.

## Dependency Graph

- `task-001` (`issue-075`): Configure ACP subcommand args, realistic ACP probe timeout, and args refresh in discovery
- `task-002` (`issue-076`, depends on `issue-075`): Use realistic ACP scan budget in `roam up` startup and rescan
- `task-003` (`issue-077`, depends on `issue-076`): Drive real `bin/roam up --lan` daemon in browser UI E2E and verify populated Agent/Model selects
