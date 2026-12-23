# nx-station

Keeps Claude Code Remote Control servers running per named folder ("root") on a Mac, so phone and claude.ai can start sessions there.

## Why, on top of `claude rc`

`claude remote-control` (`claude rc`) does the remote part: it makes one folder startable from phone and claude.ai. nx-station runs it for you and keeps it up. It complements `claude rc`, it does not replace it.

| With `claude rc` alone | With nx-station |
|---|---|
| One server per terminal you leave open; it ends with the terminal, and exits after a long network outage | Servers live in a hidden tmux session; launchd restarts always-on roots within 5 minutes, after login or an outage |
| Start it by hand in each folder | Named roots per device (`mini-nexovia`), mapped to your claude.ai Projects |
| A folder of separate git repos is one server | On-demand server per repo (`mini-nexovia/genome`), one worktree per session, capped by `max_servers` |
| First start waits for a keypress on the trust prompt | `nx-station trust` sets the documented trust flag, after listing what the folder's settings pre-approve |
| No view of what runs where | `list`, `doctor`, and a log you can read from any Claude session (`/nx-station`) |

**For** people who drive Claude Code from phone or claude.ai and want it to run on their own Mac (often an always-on one) with their own tools and files, without the Desktop app; and for anyone whose projects are folders of many repos.

## Install

```sh
brew install nex-ovia/tap/nx-station
nx-station setup
```

`setup` runs `doctor`, asks for the device name and your claude.ai Projects, then installs the launchd job and the `/nx-station` skill.

## Use

```sh
nx-station list                                                       # servers on this device and their state
nx-station list --all                                                 # every candidate folder: trusted, state, why
nx-station root add nexovia ~/code --always-on --project "Nex-ovia"   # add a root folder
nx-station add nexovia/genome                                         # start a repo server (root/repo)
nx-station stop nexovia/genome                                        # stop a server
nx-station trust nexovia/genome                                       # mark the folder trusted in ~/.claude.json
nx-station doctor                                                     # check host dependencies
nx-station log show                                                   # last 20 log events
```

### Sessions and dashboard

```sh
nx-station sessions [text]                  # sessions from any folder on this device
nx-station resume <id|title> [--local]      # continue one in tmux, with Remote Control unless --local
nx-station attach <id|title>                # attach this terminal to it
nx-station dashboard on --ollama <model>    # publish https://<device>.<tailnet>/station/
nx-station dashboard passcode               # required: set what the page asks for
nx-station dashboard off
```

The page needs Tailscale with HTTPS enabled. Open it on a signed-in device and use "Add to Home Screen" to install it as "station". Only your Tailscale login is allowed (`--allow` changes that), and the page locks after 5 minutes without activity. "Ask" sends session titles, folders, dates and first/last prompts to the chosen model: `local` (Ollama) keeps them on the Mac, `claude` does not. A folder Claude Code has not been told to trust stops at its trust prompt; accept it with `attach`.

The session list comes from Claude Code's own files under `~/.claude`, whose format is not documented and can change.

### Guard and share

```sh
nx-station scan [file]                                    # block secrets, PII and deny-listed terms (stdin if no file); exit 2 on a finding
nx-station hooks install                                  # scan hooks in ~/.claude/settings.json (Cursor reads them too)
nx-station hooks remove                                   # take the scan hooks out
nx-station kit init --repo git@github.com:owner/nx-kit.git  # clone your private kit repo
nx-station kit status                                     # each item: local, published, subscribed, drifted, held, available
nx-station kit publish <item> --scope personal            # scan, copy into the kit, commit and push
nx-station kit subscribe personal                         # receive items published with scope personal
nx-station kit sync                                       # pull, install subscribed items, re-publish your own
```

Details, the deny-list and first-device setup: [docs/kit.md](docs/kit.md).

## Requirements

| Dependency | Version | Notes |
|---|---|---|
| macOS | arm64 or Intel, tested 27.2 | Linux and Windows are not supported |
| Claude Code | 2.1.x; `remote-control` accepts `--name --spawn --capacity` | claude.ai login |
| tmux | >= 3.6 | installed by the Homebrew formula |
| gitleaks | any recent release | needed by `scan`; `doctor` warns when missing. Installed by the Homebrew formula |
| github.com/BurntSushi/toml | v1.4.0 | Go build dependency only |
| github.com/spf13/cobra | v1.8.1 | Go build dependency only |

## Not supported

Linux/Windows, Claude Code API-key auth, agents other than Claude Code.
Security: any session started from your claude.ai account runs here with your user's permissions — protect the account with 2FA.

[Architecture](docs/architecture.md) · [Changelog](CHANGELOG.md) · Apache-2.0
