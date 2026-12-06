# nx-station

Start Claude Code sessions on your own machines from your phone or claude.ai — no Desktop app.

nx-station keeps Claude Code Remote Control (`claude remote-control`) servers running on a device for the folders you choose ("roots"). Each server shows up in the Claude app and on claude.ai as `<device>-<root>` (e.g. `mini-nexovia`), and new sessions started there run on your machine with your local tools, config and files.

Part of the [nex-ovia](https://www.nex-ovia.com/tools/) toolset. **Supports Claude Code only. macOS only** (launchd + tmux).

## Install

```sh
brew install nex-ovia/tap/nx-station
nx-station setup
```

`setup` asks for the device name and your claude.ai Project names, suggests one root per Project (folder guessed from your home directory), then installs:

- a launchd agent that keeps `always_on` roots up (at login and every 5 minutes),
- the `/nx-station` skill in `~/.claude/skills/nx-station/` so you can manage it from any Claude session.

Requirements: [Claude Code](https://code.claude.com) logged in on a paid plan, `tmux`, `jq` (installed by the formula).

## Use

```sh
nx-station list                         # servers on this device and their state
nx-station root add nexovia ~/nex-ovia.com --always-on --project "Nex-ovia"
nx-station add nexovia/genome           # on-demand server for a repo inside a root (worktree per session)
nx-station stop nexovia/genome
nx-station trust nexovia/genome         # mark a folder trusted for Claude Code (backs up ~/.claude.json)
nx-station device mini                  # rename this device
nx-station log show                     # recent events
```

From a Claude session: `/nx-station list`, `/nx-station add nexovia/genome`.

## How it works

- Config: `~/.config/nx-station/config.toml` — device name, Project names, roots (`path`, `capacity` = concurrent sessions per server, `max_servers` = repo servers per root, `always_on`).
- Servers run `claude remote-control --name <device>-<root>[/<repo>]` in a hidden tmux session `rc`. Git roots and repos use `--spawn worktree`, so parallel sessions don't collide.
- Only `always_on` roots start automatically; repo servers start when you ask, keeping load on the machine bounded.
- Logs: logfmt in `<first always-on root>/_logs/nx-station.log` (readable from claude.ai sessions on that root), rotated at 1 MB.
- `trust` sets the documented `hasTrustDialogAccepted` key for that folder only, after warning about project allow-rules and hooks. Nothing else in `~/.claude.json` is touched.

## License

Apache-2.0
