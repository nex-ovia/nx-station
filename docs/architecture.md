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

`internal/target` and `internal/preflight` are pure: no I/O.

## Exit codes

| code | meaning |
|---|---|
| 0 | success |
| 1 | any other error |
| 2 | host is not macOS |
| 3 | dependency missing or too old, or config written by a newer nx-station |

## Tests

- Unit: every package under `go test -race`, with fakes for tmux, pgrep, launchctl and the clock. No tmux or claude needed.
- Integration: `go test -tags integration`. Real tmux, a stub `claude` on PATH, temp HOME. Never touches the real `~/.claude.json`.
- CI (`macos-latest`): race tests, integration tests, golangci-lint. The release workflow runs on push to `main`, repeats the tests, and releases the top CHANGELOG version unless its tag exists.
- Manual e2e: real Claude Code on a device, from phone and claude.ai. Run before each release.
