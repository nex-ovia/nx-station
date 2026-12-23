# Architecture

## Packages

```mermaid
flowchart TD
  cmd["cmd/nx-station<br/>main"] --> cli["internal/cli<br/>cobra commands, output, exit codes"]
  cli --> station["internal/station<br/>Add, Stop, List, Ensure, Trust"]
  cli --> preflight["internal/preflight<br/>version and dependency checks"]
  cli --> skill["internal/skill<br/>embedded SKILL.md"]
  cli --> logx["internal/logx<br/>logfmt log, rotation, show"]
  cli --> host["internal/host<br/>ports and adapters"]
  station --> target["internal/target<br/>Resolve root[/repo]"]
  station --> config["internal/config<br/>Load, Save, Validate"]
  station --> trust["internal/trust<br/>~/.claude.json"]
  station --> host
  target --> config
  host --> target
  host --> config
  host --> tmux["tmux"]
  host --> pgrep["pgrep"]
  host --> launchd["launchctl"]
```

`internal/station` depends on interfaces; `internal/host` implements them. Tests inject fakes.

## Packages and side effects

| package | responsibility | side effects |
|---|---|---|
| `internal/cli` | parse commands, print the one-line output, map errors to exit codes | stdout/stderr; `setup` writes the skill and the launchd plist; prompts only on a TTY |
| `internal/station` | business rules for servers and roots | starts and stops tmux windows (session `rc`) through `host`; writes the trust backup via `trust` |
| `internal/host` | tmux, pgrep, launchctl and clock adapters | runs `tmux`, `pgrep`, `launchctl` |
| `internal/trust` | set one project's trust flag | reads and rewrites `~/.claude.json`, creates `.bak.<timestamp>` |
| `internal/config` | config types, validation, load and save | reads and atomically writes `~/.config/nx-station/config.toml` |
| `internal/logx` | run log setup, rotation at 1 MB, `log show` rendering | appends to `<first always-on root>/_logs/nx-station.log`, else `~/.local/state/nx-station/` |
| `internal/session` | index Claude Code sessions, resume, answer the trust prompt | reads `~/.claude/projects` and `~/.claude/sessions`; starts tmux windows in session `rc` |
| `internal/dashboard` | the web page: Tailscale login and passcode checks, list, search, resume, stations | listens on 127.0.0.1; writes `~/.config/nx-station/dashboard.pass`; `dashboard on` installs a launchd job and a `tailscale serve` path |

`internal/target` and `internal/preflight` are pure: no I/O.

## Exit codes

| code | meaning |
|---|---|
| 0 | success |
| 1 | any other error |
| 2 | host is not macOS; also `scan` found a secret or PII, or could not run (hooks block on 2) |
| 3 | dependency missing or too old, or config written by a newer nx-station |

## Scan and kit

- `internal/scan`: builds the gitleaks config and the PII rules (email, phone, SSN, card with Luhn, IPv4) plus the device deny-list, and maps gitleaks output to findings. Port: `scan.Runner`, `func(stdin []byte, args ...string) ([]byte, error)`. The CLI binds it to the `gitleaks` binary; tests replace it.
- `internal/kit`: the kit index (`kit.toml`), item status, install with backup, the Claude Code and Cursor hook settings, and publish staging. Ports: `kit.Git`, `func(dir string, args ...string) (string, error)`, for the kit checkout, and `kit.Scanner`, `func(data []byte) ([]string, error)`, which `kit.Stage` calls to scan an item before it is copied into the checkout. The CLI binds `kit.Git` to the `git` binary.
- `internal/cli` (`scan.go`, `hooks.go`, `kit*.go`): parses flags, wires the ports, and maps a scan that cannot run to exit 2, so hooks fail closed.
- Side effects: `hooks` writes `~/.claude/settings.json` and `~/.cursor/hooks.json` (only when `[kit] targets` includes `cursor`), each with a `.bak-<stamp>` copy first. `kit` writes the checkout under `~/.local/share/nx-station/kit` and runs `git` there; `kit sync` backs up replaced files to `~/.claude/.nx-kit-backup/<stamp>`.

## Tests

- Unit: every package under `go test -race`, with fakes for tmux, pgrep, launchctl and the clock. No tmux or claude needed.
- Integration: `go test -tags integration`. Real tmux, a stub `claude` on PATH, temp HOME. Never touches the real `~/.claude.json`.
- CI (`macos-latest`): race tests, integration tests, golangci-lint. The release workflow runs on push to `main`, repeats the tests, and releases the top CHANGELOG version unless its tag exists.
- Manual e2e: real Claude Code on a device, from phone and claude.ai. Run before each release.
