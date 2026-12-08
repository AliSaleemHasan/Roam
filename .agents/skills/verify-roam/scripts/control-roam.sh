#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../../.." && pwd)"
BIN_PATH="$REPO_ROOT/bin/roam"

ROAM_VERIFY_RUN_ID="${ROAM_VERIFY_RUN_ID:-default}"
ROAM_VERIFY_SCRATCH="${ROAM_VERIFY_SCRATCH:-/tmp/roam-verify-$ROAM_VERIFY_RUN_ID}"
ROAM_VERIFY_EVIDENCE="${ROAM_VERIFY_EVIDENCE:-/tmp/roam-verify-evidence-$ROAM_VERIFY_RUN_ID}"

ensure_go_path() {
  if ! command -v go >/dev/null 2>&1; then
    if [ -x "/home/ash/.local/go/bin/go" ]; then
      export PATH="/home/ash/.local/go/bin:$PATH"
    fi
  fi
  if ! command -v go >/dev/null 2>&1; then
    echo "error: go not found on PATH or at /home/ash/.local/go/bin/go" >&2
    return 1
  fi
}

cmd_launch() {
  ensure_go_path
  mkdir -p "$ROAM_VERIFY_SCRATCH/home" "$ROAM_VERIFY_SCRATCH/config" "$ROAM_VERIFY_SCRATCH/tmp"
  mkdir -p "$ROAM_VERIFY_EVIDENCE"

  echo "[launch] building bin/roam via make build"
  (cd "$REPO_ROOT" && make build)

  if [ ! -x "$BIN_PATH" ]; then
    echo "error: expected executable binary at $BIN_PATH" >&2
    return 1
  fi

  local ver_out
  ver_out="$(HOME="$ROAM_VERIFY_SCRATCH/home" XDG_CONFIG_HOME="$ROAM_VERIFY_SCRATCH/config" TMPDIR="$ROAM_VERIFY_SCRATCH/tmp" "$BIN_PATH" version)"
  if [ "$ver_out" != "roam 0.1.0-dev" ]; then
    echo "error: unexpected version output: $ver_out" >&2
    return 1
  fi

  echo "[launch] ready: $BIN_PATH ($ver_out)"
  echo "[launch] scratch:  $ROAM_VERIFY_SCRATCH"
  echo "[launch] evidence: $ROAM_VERIFY_EVIDENCE"
}

cmd_doctor() {
  ensure_go_path
  local go_bin go_ver head_rev branch_name bin_size ver_out ver_err ver_code

  go_bin="$(command -v go)"
  go_ver="$(go version)"
  head_rev="$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
  branch_name="$(git -C "$REPO_ROOT" rev-parse --abbrev-ref HEAD 2>/dev/null || echo unknown)"

  echo "go_bin=$go_bin"
  echo "go_version=$go_ver"
  echo "git_branch=$branch_name"
  echo "git_head=$head_rev"
  echo "binary_path=$BIN_PATH"

  if [ ! -x "$BIN_PATH" ]; then
    echo "status=FAIL (binary missing or not executable; run launch first)" >&2
    return 1
  fi

  local stale=""
  for src in "$REPO_ROOT"/cmd/roam/*.go; do
    if [ "$src" -nt "$BIN_PATH" ]; then
      stale="$src"
      break
    fi
  done
  if [ -n "$stale" ]; then
    echo "status=FAIL (binary older than $stale; rerun launch)" >&2
    return 1
  fi

  bin_size="$(stat -c '%s' "$BIN_PATH")"
  echo "binary_bytes=$bin_size"

  local tmp_err
  tmp_err="$(mktemp)"
  set +e
  ver_out="$("$BIN_PATH" version 2>"$tmp_err")"
  ver_code=$?
  set -e
  ver_err="$(cat "$tmp_err")"
  rm -f "$tmp_err"

  echo "version_stdout=$ver_out"
  echo "version_stderr=$ver_err"
  echo "version_exit=$ver_code"

  if [ "$ver_code" -ne 0 ] || [ "$ver_out" != "roam 0.1.0-dev" ] || [ -n "$ver_err" ]; then
    echo "status=FAIL (unexpected version check result)" >&2
    return 1
  fi

  echo "status=OK"
}

write_evidence() {
  local path="$1"
  local label="$2"
  local exit_code="$3"
  local stdout_file="$4"
  local stderr_file="$5"

  mkdir -p "$(dirname "$path")"
  {
    echo "timestamp: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "command: $label"
    echo "exit_code: $exit_code"
    echo "--- stdout ---"
    cat "$stdout_file"
    echo "--- stderr ---"
    cat "$stderr_file"
  } >"$path"
}

cmd_cli() {
  local use_pty=0
  local evidence_path=""

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --pty)
        use_pty=1
        shift
        ;;
      --evidence)
        evidence_path="$2"
        shift 2
        ;;
      --)
        shift
        break
        ;;
      *)
        echo "error: unknown option '$1' (expected --pty, --evidence <path>, or --)" >&2
        return 2
        ;;
    esac
  done

  if [ ! -x "$BIN_PATH" ]; then
    echo "error: $BIN_PATH not found; run launch first" >&2
    return 1
  fi

  mkdir -p "$ROAM_VERIFY_SCRATCH/home" "$ROAM_VERIFY_SCRATCH/config" "$ROAM_VERIFY_SCRATCH/tmp"

  local out_file err_file code
  out_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/cli-out.XXXXXX")"
  err_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/cli-err.XXXXXX")"

  local quoted_cmd
  printf -v quoted_cmd '%q ' "$BIN_PATH" "$@"
  quoted_cmd="${quoted_cmd% }"

  set +e
  if [ "$use_pty" -eq 1 ]; then
    HOME="$ROAM_VERIFY_SCRATCH/home" \
    XDG_CONFIG_HOME="$ROAM_VERIFY_SCRATCH/config" \
    TMPDIR="$ROAM_VERIFY_SCRATCH/tmp" \
      script -q -e -c "$quoted_cmd" /dev/null >"$out_file" 2>"$err_file"
    code=$?
  else
    HOME="$ROAM_VERIFY_SCRATCH/home" \
    XDG_CONFIG_HOME="$ROAM_VERIFY_SCRATCH/config" \
    TMPDIR="$ROAM_VERIFY_SCRATCH/tmp" \
      "$BIN_PATH" "$@" >"$out_file" 2>"$err_file"
    code=$?
  fi
  set -e

  if [ -n "$evidence_path" ]; then
    write_evidence "$evidence_path" "$quoted_cmd" "$code" "$out_file" "$err_file"
  fi

  cat "$out_file"
  if [ -s "$err_file" ]; then
    cat "$err_file" >&2
  fi

  rm -f "$out_file" "$err_file"
  return "$code"
}

cmd_make() {
  ensure_go_path
  local evidence_path=""

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --evidence)
        evidence_path="$2"
        shift 2
        ;;
      --)
        shift
        break
        ;;
      *)
        echo "error: unknown option '$1' (expected --evidence <path> or --)" >&2
        return 2
        ;;
    esac
  done

  if [ "$#" -eq 0 ]; then
    echo "error: specify at least one make target after --" >&2
    return 2
  fi

  mkdir -p "$ROAM_VERIFY_SCRATCH/tmp"
  local out_file err_file code
  out_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/make-out.XXXXXX")"
  err_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/make-err.XXXXXX")"

  local label="make $*"
  set +e
  (cd "$REPO_ROOT" && make "$@") >"$out_file" 2>"$err_file"
  code=$?
  set -e

  if [ -n "$evidence_path" ]; then
    write_evidence "$evidence_path" "$label" "$code" "$out_file" "$err_file"
  fi

  cat "$out_file"
  if [ -s "$err_file" ]; then
    cat "$err_file" >&2
  fi

  rm -f "$out_file" "$err_file"
  return "$code"
}

cmd_gotest() {
  ensure_go_path
  local evidence_path=""

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --evidence)
        evidence_path="$2"
        shift 2
        ;;
      --)
        shift
        break
        ;;
      *)
        echo "error: unknown option '$1' (expected --evidence <path> or --)" >&2
        return 2
        ;;
    esac
  done

  if [ "$#" -eq 0 ]; then
    echo "error: specify go test arguments after --" >&2
    return 2
  fi

  mkdir -p "$ROAM_VERIFY_SCRATCH/home" "$ROAM_VERIFY_SCRATCH/config" "$ROAM_VERIFY_SCRATCH/tmp"
  if [ ! -f "$ROAM_VERIFY_SCRATCH/home/.gitconfig" ]; then
    cat >"$ROAM_VERIFY_SCRATCH/home/.gitconfig" <<'EOF'
[user]
	name = Roam Verify
	email = verify@roam.local
EOF
  fi
  local out_file err_file code
  out_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/gotest-out.XXXXXX")"
  err_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/gotest-err.XXXXXX")"

  local label="go test $*"
  local host_gopath host_gomodcache host_gocache
  host_gopath="$(go env GOPATH)"
  host_gomodcache="$(go env GOMODCACHE)"
  host_gocache="$(go env GOCACHE)"

  set +e
  (
    cd "$REPO_ROOT" && \
    GOPATH="$host_gopath" \
    GOMODCACHE="$host_gomodcache" \
    GOCACHE="$host_gocache" \
    HOME="$ROAM_VERIFY_SCRATCH/home" \
    XDG_CONFIG_HOME="$ROAM_VERIFY_SCRATCH/config" \
    TMPDIR="$ROAM_VERIFY_SCRATCH/tmp" \
      go test "$@"
  ) >"$out_file" 2>"$err_file"
  code=$?
  set -e

  if [ -n "$evidence_path" ]; then
    write_evidence "$evidence_path" "$label" "$code" "$out_file" "$err_file"
  fi

  cat "$out_file"
  if [ -s "$err_file" ]; then
    cat "$err_file" >&2
  fi

  rm -f "$out_file" "$err_file"
  return "$code"
}

cmd_site() {
  local evidence_path=""

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --evidence)
        evidence_path="$2"
        shift 2
        ;;
      --)
        shift
        break
        ;;
      *)
        echo "error: unknown option '$1' (expected --evidence <path> or --)" >&2
        return 2
        ;;
    esac
  done

  local action="${1:-}"
  if [ -z "$action" ]; then
    echo "error: specify a site action after -- (build or test)" >&2
    return 2
  fi

  if ! command -v node >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
    echo "error: node and npm must be on PATH to verify site/" >&2
    return 1
  fi

  mkdir -p "$ROAM_VERIFY_SCRATCH/tmp"
  local out_file err_file code label
  out_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/site-out.XXXXXX")"
  err_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/site-err.XXXXXX")"

  set +e
  case "$action" in
    build)
      label="npm --prefix site run build"
      (cd "$REPO_ROOT" && npm --prefix site run build) >"$out_file" 2>"$err_file"
      code=$?
      ;;
    test)
      label="node --test site/tests/*.test.mjs"
      (cd "$REPO_ROOT" && node --test site/tests/*.test.mjs) >"$out_file" 2>"$err_file"
      code=$?
      ;;
    *)
      rm -f "$out_file" "$err_file"
      echo "error: unknown site action '$action' (expected build or test)" >&2
      return 2
      ;;
  esac
  set -e

  if [ -n "$evidence_path" ]; then
    write_evidence "$evidence_path" "$label" "$code" "$out_file" "$err_file"
  fi

  cat "$out_file"
  if [ -s "$err_file" ]; then
    cat "$err_file" >&2
  fi

  rm -f "$out_file" "$err_file"
  return "$code"
}

cmd_web() {
  local evidence_path=""

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --evidence)
        evidence_path="$2"
        shift 2
        ;;
      --)
        shift
        break
        ;;
      *)
        echo "error: unknown option '$1' (expected --evidence <path> or --)" >&2
        return 2
        ;;
    esac
  done

  local action="${1:-}"
  if [ -z "$action" ]; then
    echo "error: specify a web action after -- (build or test)" >&2
    return 2
  fi

  if ! command -v node >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
    echo "error: node and npm must be on PATH to verify web/" >&2
    return 1
  fi

  mkdir -p "$ROAM_VERIFY_SCRATCH/tmp"
  local out_file err_file code label
  out_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/web-out.XXXXXX")"
  err_file="$(mktemp "$ROAM_VERIFY_SCRATCH/tmp/web-err.XXXXXX")"

  set +e
  case "$action" in
    build)
      label="npm --prefix web run build"
      (cd "$REPO_ROOT" && npm --prefix web run build) >"$out_file" 2>"$err_file"
      code=$?
      ;;
    test)
      label="npm --prefix web test"
      (cd "$REPO_ROOT" && npm --prefix web test) >"$out_file" 2>"$err_file"
      code=$?
      ;;
    *)
      rm -f "$out_file" "$err_file"
      echo "error: unknown web action '$action' (expected build or test)" >&2
      return 2
      ;;
  esac
  set -e

  if [ -n "$evidence_path" ]; then
    write_evidence "$evidence_path" "$label" "$code" "$out_file" "$err_file"
  fi

  cat "$out_file"
  if [ -s "$err_file" ]; then
    cat "$err_file" >&2
  fi

  rm -f "$out_file" "$err_file"
  return "$code"
}

cmd_ui() {
  local evidence_dir="$ROAM_VERIFY_EVIDENCE/ui"

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --evidence-dir)
        evidence_dir="$2"
        shift 2
        ;;
      --)
        shift
        break
        ;;
      *)
        echo "error: unknown option '$1' (expected --evidence-dir <dir> or --)" >&2
        return 2
        ;;
    esac
  done

  local target="${1:-all}"
  if ! command -v node >/dev/null 2>&1; then
    echo "error: node must be on PATH to run UI E2E verification" >&2
    return 1
  fi

  if [ "$target" = "web" ] || [ "$target" = "all" ]; then
    ensure_go_path
    local pwa_stale=0
    if [ ! -x "$BIN_PATH" ] || [ ! -f "$REPO_ROOT/web/dist/index.html" ]; then
      pwa_stale=1
    elif [ "$REPO_ROOT/web/dist/index.html" -nt "$BIN_PATH" ]; then
      pwa_stale=1
    elif find "$REPO_ROOT/web/src" -type f -newer "$REPO_ROOT/web/dist/index.html" -print -quit | grep -q .; then
      pwa_stale=1
    fi
    if [ "$pwa_stale" -eq 1 ]; then
      echo "[ui] building bin/roam with -tags embedweb"
      (cd "$REPO_ROOT" && npm --prefix web run build && node web/scripts/precompress.mjs web/dist/assets)
      rm -rf "$REPO_ROOT/internal/webui/dist"
      mkdir -p "$REPO_ROOT/internal/webui/dist"
      cp -a "$REPO_ROOT/web/dist/." "$REPO_ROOT/internal/webui/dist/"
      (cd "$REPO_ROOT" && CGO_ENABLED=0 go build -tags embedweb -o bin/roam ./cmd/roam)
    fi
  fi

  mkdir -p "$ROAM_VERIFY_SCRATCH/ui" "$evidence_dir"
  node "$SCRIPT_DIR/ui-e2e.mjs" \
    --target "$target" \
    --evidence-dir "$evidence_dir" \
    --scratch-dir "$ROAM_VERIFY_SCRATCH/ui"
}

cmd_cleanup() {
  if [ -f "$ROAM_VERIFY_SCRATCH/pids" ]; then
    while IFS= read -r pid; do
      [ -n "$pid" ] || continue
      if kill -0 "$pid" 2>/dev/null; then
        kill "$pid" 2>/dev/null || true
      fi
    done <"$ROAM_VERIFY_SCRATCH/pids"
  fi

  if [ -d "$ROAM_VERIFY_SCRATCH" ]; then
    chmod -R u+w "$ROAM_VERIFY_SCRATCH" 2>/dev/null || true
    rm -rf "$ROAM_VERIFY_SCRATCH"
    echo "[cleanup] removed scratch: $ROAM_VERIFY_SCRATCH"
  else
    echo "[cleanup] scratch already absent: $ROAM_VERIFY_SCRATCH"
  fi

  if [ -d "$ROAM_VERIFY_EVIDENCE" ]; then
    local count
    count="$(find "$ROAM_VERIFY_EVIDENCE" -type f | wc -l)"
    echo "[cleanup] preserved evidence: $ROAM_VERIFY_EVIDENCE ($count files)"
  else
    echo "[cleanup] no evidence directory at: $ROAM_VERIFY_EVIDENCE"
  fi
}

usage() {
  cat <<'EOF'
Usage: control-roam.sh <command> [options]

Commands:
  launch                                     Build bin/roam and verify version readiness
  doctor                                     Read-only check of Go, bin/roam, freshness, and version
  cli [--pty] [--evidence <path>] -- <args>  Run bin/roam in isolated scratch env
  make [--evidence <path>] -- <targets...>   Run Makefile target(s) with Go PATH fallback
  gotest [--evidence <path>] -- <args...>    Run go test in isolated scratch env with Go PATH fallback
  site [--evidence <path>] -- <build|test>   Build or test the static site in site/
  web [--evidence <path>] -- <build|test>    Build or test the mobile PWA in web/
  ui [--evidence-dir <dir>] -- <site|web|all> Run headless Chrome/CDP UI E2E scenarios and capture PNG screenshots
  cleanup                                    Kill tracked PIDs and delete scratch, keeping evidence
EOF
}

case "${1:-}" in
  launch)  shift; cmd_launch "$@" ;;
  doctor)  shift; cmd_doctor "$@" ;;
  cli)     shift; cmd_cli "$@" ;;
  make)    shift; cmd_make "$@" ;;
  gotest)  shift; cmd_gotest "$@" ;;
  site)    shift; cmd_site "$@" ;;
  web)     shift; cmd_web "$@" ;;
  ui)      shift; cmd_ui "$@" ;;
  cleanup) shift; cmd_cleanup "$@" ;;
  -h|--help|help|"") usage ;;
  *)
    echo "error: unknown command '$1'" >&2
    usage >&2
    exit 2
    ;;
esac
