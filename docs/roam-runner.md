# roam-runner

`roam-runner` is a local command-line program. It lists agents and providers, and it runs one prompt. A `batch-apply` caller starts it as a subprocess. It does not open a network API.

The machine-readable documents use schema_version "1".

## Install

Build it from a checkout of this repository with `make build-runner`. That target runs `CGO_ENABLED=0 go build -o bin/roam-runner ./cmd/roam-runner` and writes `bin/roam-runner`.

`go install` is not a published path for this binary. `cmd/roam-runner` is not set up for `go install`.

GitHub Releases publish an archive beside `roam`. The archive id is `roam-runner`. Download that archive and run the `roam-runner` binary inside it. It is the same program as `bin/roam-runner`.

## Commands

```
roam-runner discover [--config-dir dir] [--timeout 6s] [--json]
roam-runner run --agent id [--model id] [--workdir dir] [--config-dir dir] [--prompt text | --prompt-file path] [--timeout 10m] [--permission-mode deny|allow] [--stream] [--json]
roam-runner --version
```

`discover` lists configured and discovered agents and providers. `run` sends one prompt to one agent or provider. `--version` prints `roam-runner` and the version string, then stops. `help`, `-h`, and `--help` print usage.

`--config-dir` selects the configuration directory. When it is omitted, the directory is `~/.roam`. A missing directory does not by itself fail discovery. API keys are not written into the JSON. Userinfo is removed from provider `base_url` values.

## discover

`discover` writes one JSON object to stdout. `--json` is accepted and does not change that. The default `--timeout` is `6s` (a Go duration). Extra arguments are rejected.

```json
{
  "schema_version": "1",
  "agents": [
    {
      "id": "codex",
      "protocol": "acp",
      "command": "/usr/local/bin/codex",
      "args": [],
      "models": ["example-model"]
    }
  ],
  "providers": [
    {
      "id": "example",
      "base_url": "http://127.0.0.1:9/v1",
      "models": ["example-model"]
    }
  ]
}
```

`protocol` is `acp` or `pty`. `args` and `models` are string lists. An empty list may be JSON `null`.

On failure, stdout is `{"schema_version":"1","error":"..."}` and the same failure is also printed on stderr.

## run

`--agent` is required. `--model` selects a model id. `--workdir` is the workspace directory passed to the agent. The default `--timeout` is `10m`. A positive timeout is a Go duration.

The prompt comes from exactly one of `--prompt`, `--prompt-file`, or stdin. Pass `--prompt` with the text, or `--prompt-file` with a path, or omit both and write the prompt to stdin. Passing both `--prompt` and `--prompt-file` is rejected. An empty prompt is rejected.

`--permission-mode` is `deny` or `allow`. The default is `deny`. `deny` answers an agent permission prompt with deny. `allow` answers it with allow. Leave the default at `deny` for an unattended `batch-apply` run.

`--json` writes one JSON object. Omitting both `--json` and `--stream` also writes that one object. `--stream` writes NDJSON instead. Passing `--stream` and `--json` together is rejected.

A finished run object looks like this:

```json
{
  "schema_version": "1",
  "status": "completed",
  "agent": "example",
  "model": "example-model",
  "output": "assistant text",
  "duration_ms": 1200
}
```

`status` is `completed`, `failed`, or `timeout`. `output` is the assistant text. `duration_ms` is an integer number of milliseconds. On failure the object also includes `error`. When the failure is a classified agent error it also includes `error_kind`. `error_kind` is one of `PROTOCOL_ERROR`, `TOKEN_LIMIT`, `RATE_LIMITED_429`, `AUTH_ERROR`, `NETWORK_ERROR`, `PROCESS_CRASH`, `USER_STOPPED`, `CAPABILITY_UNSUPPORTED`, or `SESSION_GONE`. Empty `error` and `error_kind` fields are omitted.

`--stream` writes one JSON object per line. Event lines use `type` values `event.chunk`, `event.block`, `event.permission`, `event.status`, and `event.error`. An `event.chunk` line carries `chunk.stream` and `chunk.text`. Assistant text uses stream `assistant` or `agent`. The last line is the run object with `"type":"event.result"` added:

```json
{"type":"event.result","schema_version":"1","status":"completed","agent":"example","model":"example-model","output":"assistant text","duration_ms":1200}
```

## stdout and stderr

For `discover` and `run`, stdout is JSON or NDJSON only. Do not expect log lines on stdout. Diagnostics go to stderr. `--version` and top-level help are plain text on stdout, not JSON. Flag help for `discover` and `run` is printed on stderr.

## Exit codes

These are separate exit codes. Read the process exit status, not a substring of another number.

- exit 0 is success. `discover` listed agents, or `run` finished with status `completed`. `--version` and help also use exit 0.
- exit 1 is an agent or runtime failure. stdout is a JSON error object (the discover `error` object, or a run object with `status` `failed`). A diagnostic line is also written to stderr.
- exit 2 is invalid flags, an unknown command, a bad `--permission-mode`, a missing or conflicting prompt, or an unknown agent or model. The reason is on stderr. An unknown agent or model does not write a result object.
- exit 124 is a timeout. stdout is a run object with `status` `timeout`. A diagnostic line is also written to stderr.

`SIGINT` and `SIGTERM` cancel the in-flight run. That cancellation is exit 1 with `status` `failed`, not exit 124. exit 124 is only the timeout result.

## Python subprocess for batch-apply

`batch-apply` should call this binary with `subprocess.run`. Parse stdout only after a code other than exit 2. stderr is diagnostics, not a second JSON document.

```python
import json
import subprocess

def batch_apply_run(binary, agent, model, prompt, config_dir, workdir):
    completed = subprocess.run(
        [
            binary,
            "run",
            "--agent",
            agent,
            "--model",
            model,
            "--config-dir",
            config_dir,
            "--workdir",
            workdir,
            "--prompt",
            prompt,
            "--timeout",
            "10m",
            "--permission-mode",
            "deny",
            "--json",
        ],
        check=False,
        capture_output=True,
        text=True,
    )
    if completed.returncode == 2:
        raise RuntimeError(completed.stderr.strip())
    document = json.loads(completed.stdout)
    return completed.returncode, document
```

To pass the prompt on stdin, drop `--prompt` and set `input` to the prompt text. To pass a file, use `--prompt-file` and a path instead of `--prompt`. To list agents first, run `discover --config-dir <dir> --timeout 6s --json` with the same `subprocess.run` pattern and read the `agents` and `providers` arrays.
