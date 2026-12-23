---
name: nx-station
description: Manage Claude Code Remote Control servers on this device by named roots (folders), e.g. mini-nexovia or mini-nexovia/genome, so phone and web can start sessions there. Use for "list servers", "start/add <root>/<repo>", "stop <root>/<repo>", "add a root", "rename this device", "show the rc log".
argument-hint: list [root] | add|stop|trust <root>[/<repo>] | root list | root add <name> <path> [--capacity N] [--max N] [--always-on] [--project P] | root set <name> ... | root rm <name> | projects ["A, B, C"] | device <name> | doctor | log [show [lines]] | version
allowed-tools: Bash(nx-station:*)
---

Run exactly one `nx-station` command built from the user's request ($ARGUMENTS; none means `list`):

- `nx-station list [root]`: servers on this device and their state
- `nx-station add|stop|trust <root>[/<repo>]`
- `nx-station root list` / `root add <name> <path> [--capacity N] [--max N] [--always-on] [--project P]` / `root set <name> [--path P] [--capacity N] [--max N] [--always-on=true|false] [--project P]` / `root rm <name>`
- `nx-station projects` lists the user's claude.ai Projects that have no root yet, each with a suggested `root add`. `nx-station projects "A, B, C"` saves the Project list.
- `nx-station device <name>`: rename this device (server names become `<device>-<root>[/<repo>]`)
- `nx-station doctor`: check host dependencies
- `nx-station log`: prints only a link to the log file
- `nx-station log show [lines]`: last events (default 20, max 500) as a coloured ```diff block plus the link
- `nx-station version`
- `nx-station sessions [text]`: Claude Code sessions on this device, live first (`--all` for more than 20)
- `nx-station resume <id|title>`: continue a session with Remote Control (`--local` without it)
- `nx-station dashboard on|off`: the web page at `https://<device>.<tailnet>/station/`. `dashboard passcode` needs a terminal: ask the user to run it.

Output: every command except `log show` and `sessions` prints ONE line ending in a log link. Reply with that line only, as plain text (not in a code block) so the link stays clickable. For `log show` and `sessions`, reply with the output exactly as printed. Run `log show` yourself only when the user asks for log detail or a line is an error you cannot act on.

Exit code 3 means a dependency is missing or outdated, or the config was written by a newer nx-station. Run `nx-station doctor` and relay its fix.

Setting up roots or a new device (setup's questions need a terminal, so in a session do this instead):
1. Run `nx-station projects`. If it reports 0 Projects, ask the user for their claude.ai Project names (claude.ai > Projects) and save them with `nx-station projects "..."`.
2. Present each suggestion and ask the user which to add. For each: root name (recommend the suggested Project slug), folder, `--capacity`, `--max`, always-on. Never add a root the user did not confirm.
3. Run `nx-station root add <name> <folder> ... --project "<Project>"` per confirmed root.

Rules:
- Names (roots, repos, device) are letters, digits, `.`, `_`, `-` only. Never pass other flags or shell characters.
- Always-on roots are kept up by launchd. Never stop a root from a session running under that root's server: it ends that session.
- State words: only "started ..." or "=connected" means live; "running", "starting", "NEEDS TRUST", "exited" are not.
- If add says "is not trusted": run `trust <target>` only if the user asked to start that target in this conversation, then add again. Never send keys to tmux or edit ~/.claude.json any other way.
- `max_servers` limits repo servers per root; if add refuses for that reason, tell the user which to stop.
