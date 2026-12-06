# nx-station

Keeps Claude Code Remote Control servers running per named folder ("root") on a Mac, so phone and claude.ai can start sessions there.

## Install

```sh
brew install nex-ovia/tap/nx-station
nx-station setup
```

`setup` runs `doctor`, asks for the device name and your claude.ai Projects, then installs the launchd job and the `/nx-station` skill.

## Use

```sh
nx-station list                                                       # servers on this device and their state
nx-station root add nexovia ~/code --always-on --project "Nex-ovia"   # add a root folder
nx-station add nexovia/genome                                         # start a repo server (root/repo)
nx-station stop nexovia/genome                                        # stop a server
nx-station trust nexovia/genome                                       # mark the folder trusted in ~/.claude.json
nx-station doctor                                                     # check host dependencies
nx-station log show                                                   # last 20 log events
```

## Requirements

| Dependency | Version | Notes |
|---|---|---|
| macOS | arm64 or Intel, tested 27.2 | Linux and Windows are not supported |
| Claude Code | >= 2.1.337 | claude.ai login; `remote-control` must accept `--name --spawn --capacity` |
| tmux | >= 3.6 | installed by the Homebrew formula |
| github.com/BurntSushi/toml | v1.4.0 | Go build dependency only |
| github.com/spf13/cobra | v1.8.1 | Go build dependency only |

## Not supported

Linux/Windows, Claude Code API-key auth, agents other than Claude Code.
Security: any session started from your claude.ai account runs here with your user's permissions — protect the account with 2FA.

[Architecture](docs/architecture.md) · [Changelog](CHANGELOG.md) · Apache-2.0
