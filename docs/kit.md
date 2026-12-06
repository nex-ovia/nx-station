# Scan hooks and kit

Two features keep secrets, personal data and company terms off the Claude Code (and Cursor) prompt path, and let you share chosen rules, skills, tools and settings between your devices through a private git repo.

## What leaves a device

| Item | Leaves the device? |
|---|---|
| Items you pick with `kit publish <item> --scope personal\|work\|local`, after the scan passes | Yes, committed and pushed to your private kit repo |
| Subscribed items from the kit | Pulled in by `kit sync`, installed on this device |
| Prompts and files that hooks check | No. The scan runs locally; text is never printed or logged |
| `~/.claude.json`, credentials, memory, sessions and transcripts | Never synced |
| `~/.claude/settings.json` | Never synced (named-key sharing is not wired yet) |
| `denylist.toml` | Never synced |

## Scan and hooks

`nx-station scan [file]` reads a file, or stdin when there is no file or the argument is `-`. It checks for:

- secrets (gitleaks)
- PII: email, phone, SSN, card numbers (checked with Luhn), IPv4 addresses
- device deny-list terms

It prints one `blocked: <rule> on line <n>` line per finding and never prints the text itself. It exits **2** on a finding and also when it cannot run (for example, gitleaks is missing). Hooks treat 2 as a block, so a scan that cannot run stops the action.

```sh
nx-station hooks install   # adds UserPromptSubmit and PreToolUse (Write|Edit) hooks to ~/.claude/settings.json
nx-station hooks remove    # removes them
```

`hooks install` writes a `settings.json.bak-<UTC stamp>` copy before every write. It also writes fail-closed hooks to `~/.cursor/hooks.json` when `targets` includes `cursor` (see below).

gitleaks is a Homebrew dependency. `nx-station doctor` shows a warning when it is missing; `scan` will block until it is installed (`brew install gitleaks`).

## Device files

### `~/.config/nx-station/config.toml`

```toml
[kit]
repo      = "git@github.com:you/nx-kit.git"
publish   = ["code-review"]          # item names this device publishes
subscribe = ["personal"]             # scope words ("personal", "work") or item names to receive
targets   = ["claude", "cursor"]     # tools to render for; default ["claude"]
```

The `[kit]` table is optional. Without it, nothing is shared in either direction.

### `~/.config/nx-station/denylist.toml`

```toml
# Terms that must never leave this device. Matched by the scan.
terms = [
  "Acme Corp",
  "Project Falcon",
  "internal-hostname.acme.local",
]

# Known-safe strings that must not block, e.g. your GitHub noreply address.
allow = [
  "12345678+you@users.noreply.github.com",
]
```

Unknown keys are an error, so a typo cannot silently turn the deny-list off.

## First device

```sh
gh repo create <owner>/nx-kit --private
nx-station kit init --repo git@github.com:<owner>/nx-kit.git   # clones to ~/.local/share/nx-station/kit, branch dev
nx-station kit publish <item> --scope personal                 # scans, copies, commits and pushes
```

`kit publish` is all or nothing: if the scan finds anything, nothing is copied, committed or pushed.

## Second device

```sh
nx-station kit init --repo git@github.com:<owner>/nx-kit.git
# add to ~/.config/nx-station/config.toml:  [kit] subscribe = ["personal"]
nx-station kit sync
```

`kit sync` pulls the kit, installs subscribed items, and re-publishes this device's own items through the scan. When an install replaces a file, the old copy goes to `~/.claude/.nx-kit-backup/<stamp>`. Files that exist only on this device are kept.

Check the result any time with `nx-station kit status`. States: `local`, `published`, `subscribed`, `drifted`, `held`, `available`.

## Cursor

Set `targets = ["claude", "cursor"]` under `[kit]`, then run `nx-station hooks install`. Cursor imports the Claude-format hooks from `~/.claude/settings.json`.

- Cursor's setting **"Include Third-Party Plugins, Skills, and Other Configs"** must stay on, or Cursor ignores the Claude-format hooks.
- The hooks in `~/.cursor/hooks.json` are fail-closed: a crash or timeout blocks the action instead of letting data through.

## Turning it off

```sh
nx-station hooks remove      # removes scan hooks from settings.json and, if present, ~/.cursor/hooks.json
```

To stop receiving items, remove their entries from `subscribe` under `[kit]` in `config.toml`. There is no `kit unsubscribe` command. Items already installed are not removed by `kit sync`; delete them yourself if you want them gone.
