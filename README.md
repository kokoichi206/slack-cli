# slack-cli

English | [日本語](README.ja.md)

`sl` is a command-line tool for [Slack](https://slack.com/), built for both humans and AI agents.

It uses your signed-in browser session (an `xoxc` token plus the `xoxd` cookie), so everything you read and post happens **as yourself** — no bot account, no app install, no admin approval. Point an AI agent at it and the agent can read channels, reply in threads, and search on your behalf.

- Read channels and threads, post messages, reply, and react
- Search across the workspace with Slack's search operators
- Register a workspace by pasting a request copied as cURL from your browser
- Multiple workspaces, switchable with `--workspace`
- Every command speaks JSON (`--output json`, and by default when piped) — ideal for scripts and AI agents
- Single binary (Go), nothing else to install

## Install

### macOS / Linux

```sh
curl -fsSL https://raw.githubusercontent.com/kokoichi206/slack-cli/main/scripts/install.sh | sh
sl --version
```

The binary goes to `~/.local/bin`. Set `SL_INSTALL_DIR` to install somewhere else:

```sh
curl -fsSL https://raw.githubusercontent.com/kokoichi206/slack-cli/main/scripts/install.sh | SL_INSTALL_DIR=/usr/local/bin sh
```

### Manual download

Grab an archive from [Releases](https://github.com/kokoichi206/slack-cli/releases) and put `sl` somewhere on your `PATH`. On Windows, extract `sl.exe` from the zip and add it to your `PATH`.

### From source

```sh
go install github.com/kokoichi206/slack-cli/cmd/sl@latest
```

### Update

```sh
sl update            # replace the running binary with the latest release
sl update --dry-run  # only check whether a newer release exists
```

Re-running the installer also works.

## Get started

`sl` authenticates with your browser session, not a bot token. In a logged-in Slack tab, open DevTools > Network, right-click any `/api/...` request, and choose "Copy as cURL". Then import it:

```sh
sl auth guide                          # step-by-step instructions
pbpaste | sl auth login --name work    # or: sl auth login --from-clipboard --name work
sl auth status                         # confirms who you are
```

The `xoxc` token and `xoxd` cookie are extracted from the cURL, validated via `auth.test`, and saved to `~/.config/slack-cli/workspaces.json` with `0600` permissions.

## Usage

```sh
sl channels list --filter "proj"                    # find channels
sl messages read <channel> --limit 20               # read recent messages
sl messages read <channel> --thread <ts>            # read a thread
sl messages send <channel> "hello"                  # post as yourself
sl messages reply <channel> <thread_ts> "will do"   # reply in a thread
sl messages reaction add <channel> <ts> thumbsup    # add a reaction (remove with `reaction remove`)
sl search "deploy failed" --in general --from @alice
```

Channels accept a Slack ID (`C...`/`D...`/`G...`) or a repo alias. Run `sl --help` for all commands.

## Channel aliases per repository

Put `.config/slack-cli.json` in a repository and its channel aliases work anywhere a channel is accepted. It contains only IDs and names, so commit it and share it with your team.

```json
{ "channels": { "general": "C0123ABCD", "alerts": "C0456EFGH" } }
```

```sh
sl messages send general "hello"
sl channels aliases
```

## For AI agents

```sh
sl agent init                # install the Claude Code skill into ./.claude/skills/
sl agent init --scope user   # or into ~/.claude/skills/ for all your projects
sl docs                      # self-contained Markdown reference an agent can read on the spot
```

Stable JSON schemas with IDs for command chaining, meaningful exit codes (0/1/2), and `--yes` guards on destructive commands in non-interactive mode.

## Note on authentication

`sl` relies on your browser session rather than Slack's official bot/app tokens. This mirrors what your browser already does, but the session can expire (on sign-out or after a while); when a call fails with an auth error, re-import a fresh cURL with `sl auth guide`. Keep `workspaces.json` private — it holds your live session credentials.

## License

[MIT](./LICENSE)
