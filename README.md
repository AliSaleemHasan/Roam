# Roam

The agent stays on the desk. You take the phone.

Roam is the session screen for a coding agent that is already running on your computer. The model, the repo, and the process stay there. The phone is how you send the next prompt, watch the turn come in, allow a tool, and read the diff, from the other room or from the train.

`roam up` prints a QR code. Scan it. The session opens over your own Tailscale network. There is no Roam account and no server in the middle holding your code.

## A session, on a phone

One session is one conversation with one agent, in one project folder.

You can:

- Type, or talk. If the model accepts audio, it hears you. If it only accepts text, the phone's own dictation writes the prompt.
- Watch the reply arrive while the turn is still running.
- Allow or deny the tool call the agent just asked for.
- Open the git diff of what it changed on disk.
- Continue after a crash, a token limit, or a switch to another model. Every turn and a checkpoint are already in SQLite on the computer.
- Leave a second project running beside the first.

Roam is not the editor, and it is not GitHub. An agent that already reaches GitHub, GitLab, or Slack through MCP keeps doing that on its own.

## Three moves, then the QR code

1. `roam init` asks which folder may hold projects, and writes that root into `config.yaml`. A project path has to live inside one of those directories.
2. `roam up` looks for the agents and model servers already on the machine, then prints the pairing QR code.
3. The phone scans it. That phone is paired. `roam devices` lists paired phones and can revoke one.

## The private path

The listener sits inside your tailnet, on a name like `https://<host>.<tailnet>.ts.net`. Tailscale Funnel stays off. The path is WireGuard. You do not open a port on the router, and the address is not published to the public internet.

The first run stores the owner login. A shared node, a tagged node, or a different Tailscale login is turned away.

The QR code is a one-time link, `/pair/<token>`, good for five minutes and one scan. After that the phone holds an `HttpOnly` cookie.

`roam up --lan --bind-lan` is the same-Wi-Fi path, for development on a network you trust. It does not use Tailscale encryption.

## Agents it will actually find

Each `roam up` searches `PATH` for coding agents and searches for local OpenAI-compatible servers, including Ollama and LM Studio. Discoveries go into `~/.roam/agents.yaml` and `~/.roam/providers.yaml`. Lines you edited stay. API keys stay in the OS keychain or in the environment. They are not copied into those files.

Roam reaches an agent through one of three doors:

- ACP, when the agent speaks the Agent Client Protocol on stdin and stdout.
- A terminal, when the agent is only a CLI.
- HTTP, when the server speaks the OpenAI chat API.

## Commands

```text
roam up          Start the daemon and print the pairing QR
roam init        Set the folder that holds projects
roam agent       Add or inspect a local coding agent
roam provider    Add or inspect an OpenAI-compatible model server
roam devices     List or revoke paired phones
roam status      Show the daemon and sessions
roam project     Point a project at a new path
roam version     Print the version
```

`roam up` also accepts `--lan`, `--bind-lan`, `--owner`, `--config-dir`, `--no-pair`, and `--worktree=false`.

## Build it

Go 1.27 builds the daemon. Rebuilding the phone UI also needs Node 22.

```sh
make build
```

That writes `bin/roam`. To rebuild the phone UI and embed it:

```sh
make build-pwa
```

```sh
make test
```

## roam-runner

`roam-runner` is the headless twin. A script asks it who is installed, or hands it one prompt, and reads JSON back. No phone, no database, no open port. If the agent asks for permission, the default answer is deny, so an unattended run does not click Allow for you.

```sh
make build-runner
./bin/roam-runner --version
```

Exit codes, the JSON shapes, and a Python `subprocess` example are in [docs/roam-runner.md](docs/roam-runner.md).

## Where to look in the tree

```text
cmd/roam/            the daemon on the computer
cmd/roam-runner/     the one-shot CLI for scripts
internal/agent/      ACP, terminal, and OpenAI adapters
internal/session/    turns, checkpoints, and resume
internal/store/      SQLite
internal/transport/  Tailscale and the LAN listener
web/                 the phone UI
site/                the public landing page
```

Sessions, pairing, and config live under `~/.roam`. The files the agent edits stay in the project folder you named.

The tailnet checks stop other Tailscale users. They do not stop someone who can already log into the computer and read the disk.
