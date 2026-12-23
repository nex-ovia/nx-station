# Changelog

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions: [SemVer](https://semver.org/). Before 1.0.0, a minor version may break config or CLI; such changes are marked **Breaking**.

## [Unreleased]

## [0.4.0] - 2026-12-22

### Changed

- The dashboard page: a lock screen, then three panes (sessions, the selected session, station switches), in nex-ovia colours. It installs on a phone's Home Screen as "station".
- The page locks after 5 minutes without activity; the server enforces it.
- "Open in Claude" opens the Claude app on a phone and claude.ai elsewhere, also right after a resume.

### Added

- A session's recent history on the page (tool names only, never their input).

## [0.3.0] - 2026-12-22

### Added

- `sessions [text]`: lists the Claude Code sessions on this device, from any folder, live ones first.
- `resume <id|title>`: continues a session in a tmux window with Remote Control (`--local` without it); `attach` connects a terminal to it.
- `dashboard on|off|serve`: a web page at `https://<device>.<tailnet>/station/` (via `tailscale serve`) to filter, search with a model, and resume. Installable from the browser. Only the allowed Tailscale logins can use it. A passcode (`dashboard passcode`) is required on top of the Tailscale login; the page also lists stations with start and stop.

## [0.2.0] - 2026-12-06

### Added

- `scan [file]`: blocks secrets (gitleaks), PII (email, phone, SSN, card numbers checked with Luhn, IPv4) and device deny-list terms. Exits 2 on a finding or when it cannot run.
- `hooks install|remove`: adds the scan hooks (UserPromptSubmit, PreToolUse Write|Edit) to `~/.claude/settings.json`, with a backup before every write. With `[kit] targets` including `cursor`, also writes fail-closed hooks to `~/.cursor/hooks.json`.
- `kit init --repo <ssh url>`: clones your private kit repo to `~/.local/share/nx-station/kit` on branch `dev`.
- `kit status`: a table of each item's kind, scope and state (local, published, subscribed, drifted, held, available).
- `kit publish <item> --scope personal|work|local`: scans the item, copies it into the kit, commits and pushes. All or nothing.
- `kit sync`: pulls the kit, installs subscribed items (the old copy is backed up to `~/.claude/.nx-kit-backup/<stamp>`), and re-publishes this device's own items through the scan.
- `kit subscribe|unsubscribe <scope|item>...`: choose what this device receives, by scope word or item name. Unsubscribing leaves installed copies in place.
- Device deny-list `~/.config/nx-station/denylist.toml`: `terms` (never leave the device) and `allow` (known-safe strings that do not block).

### Changed

- `gitleaks` is a Homebrew dependency. `doctor` shows it as a warning, not a blocker, when it is missing.
- The `[kit]` table in `config.toml` is optional. Existing configs load unchanged.

## [0.1.4] - 2026-12-06

### Added

- `list --all` (`-a`): a table of every candidate server (root and each git repo under it) with trusted, state, PIDs and path, so it is clear why a folder does or does not appear.

### Changed

- `log show` prints an aligned table (time, level, event, server, detail) instead of a diff block of raw log lines. Long events are cut at 40 characters.

### Fixed

- A server with no process now shows `idle`, not `running`. `running` now means a process is up but its state is not captured yet.

## [0.1.3] - 2026-12-06

### Changed

- Claude Code floor is now the 2.1 release line: any 2.1.x passes with no warning (Homebrew's cask trails Anthropic's releases by a few patches). The `remote-control` flag check stays the hard requirement.

## [0.1.2] - 2026-12-06

### Changed

- A Claude Code older than 2.1.337 is now a warning, not a failure. The hard requirement is that `claude remote-control` accepts `--name --spawn --capacity`, which `doctor` already checks.

### Fixed

- `doctor` and preflight errors show the version found and the version needed (e.g. `claude: found 2.1.332, need >= 2.1.337: claude update`).

## [0.1.1] - 2026-12-06

### Fixed

- Homebrew formula passes `brew audit --strict` (shorter description, version read from the URL).
- launchd job PATH now starts with the folder of the `claude` found at setup (e.g. `~/.local/bin` for the native installer), so `ensure` no longer picks up an older `claude` from Homebrew and fails preflight.

## [0.1.0] - 2026-12-05

### Added

- Per-device roots: named folders with `capacity`, `max_servers`, `always_on` and `project` settings.
- On-demand repo servers: `add <root>/<repo>` starts a server with a worktree per session, bounded by `max_servers`.
- Always-on roots kept up by a launchd job that runs `nx-station ensure` every 5 minutes.
- `doctor` and preflight checks; missing or outdated dependencies exit 3.
- Schema-versioned config (`schema_version = 1`). A config without `schema_version` is read as 1; a newer schema exits 3.
- `trust` sets `hasTrustDialogAccepted` for one folder in `~/.claude.json` via `encoding/json`, writes a `.bak.<timestamp>` copy first, and refuses writes that would halve the file. No jq.
- logfmt run log, rotated at 1 MB; `log` and `log show [lines]`.
- `/nx-station` skill, installed by `setup`.
- Homebrew tap formula that installs prebuilt darwin arm64 and amd64 binaries.
