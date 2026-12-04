package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func (a *app) docsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "docs",
		Short: "Print the full AI-agent oriented reference as Markdown",
		Args:  exactArgs(0, "sl docs"),
		RunE: func(_ *cobra.Command, _ []string) error {
			fmt.Fprint(a.deps.Stdout, agentDocs)
			return nil
		},
	}
}

// agentDocs は agent がその場で読み込む前提の自己完結リファレンス。
// コマンド仕様を変えたらここも更新すること(cli パッケージのテストで主要コマンドの存在を検証している)。
const agentDocs = `# sl — Slack CLI reference (for AI agents)

sl operates Slack using the signed-in user's browser session (xoxc token + xoxd cookie).
Everything you read and post happens as that user — there is no bot account.

## Conventions

- Output: pass ` + "`--output json`" + ` (or pipe stdout; piped output defaults to JSON).
  JSON mirrors the Slack Web API schema and contains IDs (channel, ts, user) for chaining commands.
  Exception: documentation commands (` + "`sl docs`" + `, ` + "`sl auth guide`" + `) always output Markdown.
  List commands wrap results in an object envelope, e.g. ` + "`{\"channels\": [...], \"next_cursor\": \"\"}`" + `.
  The array is always present (never null); ` + "`next_cursor`" + ` is empty when there are no more pages.
- Exit codes: 0 = success, 1 = API/runtime error, 2 = usage error. Errors go to stderr as text.
- Destructive commands (` + "`messages edit`" + `, ` + "`messages delete`" + `, ` + "`auth remove`" + `) require ` + "`--yes`" + ` when not on a TTY.
- Workspaces: ` + "`--workspace <alias>`" + ` switches between logged-in workspaces.
- Timestamps (ts) are strings like "1700000000.123456"; keep them quoted.
- Rate limits are enforced server-side; on HTTP 429 sl waits for Retry-After (max 30s) and retries once.

## Setup

sl uses your browser session, not a bot token. Register a workspace from a copied cURL:

    sl auth guide                       # step-by-step: DevTools > Network > Copy as cURL
    pbpaste | sl auth login --name work # or: sl auth login --from-clipboard --name work
    sl auth status                      # verify: prints your name and team
    sl auth list                        # list aliases; * marks the default
    sl auth set-default work

To make this reference permanently discoverable, install the bundled Claude Code skill:

    sl agent init                       # writes ./.claude/skills/slack-cli/SKILL.md (commit it)
    sl agent init --scope user          # or ~/.claude/skills/slack-cli/SKILL.md
    sl agent init --agents-md           # print a snippet to paste into AGENTS.md

Release binaries can update themselves:

    sl update                           # replace the running binary with the latest GitHub release
    sl update --dry-run                 # only check whether a newer release exists

## Project config (channel aliases)

If the repository has ` + "`.config/slack-cli.json`" + ` (searched upward from the current directory), its channel aliases can be used anywhere a channel is accepted:

    {"channels": {"general": "C0123ABCD", "alerts": "C0456EFGH"}}

    sl channels aliases --output json   # discover this repo's channels — check this FIRST
    sl messages send general "hello"    # alias instead of a channel ID

The file defines channels only (safe to commit; no tokens, no per-person values).

## Typical workflows

### Find a channel and read recent messages

    sl channels list --filter "proj" --output json
    # Defaults to public + private channels. Add DMs/group DMs explicitly:
    sl channels list --types public_channel,private_channel,mpim,im --output json
    sl messages read <channel> --limit 20 --output json
    # {"messages":[{"user","text","ts","thread_ts","reply_count","attachments","blocks"}, ...], "next_cursor":""}
    # page further by feeding next_cursor back:
    sl messages read <channel> --cursor "<next_cursor>" --output json

App and incoming-webhook posts often leave ` + "`text`" + ` empty and carry the body in
` + "`attachments`" + ` (legacy cards) or ` + "`blocks`" + ` (Block Kit). Both are returned in JSON,
and table/text output falls back to them, so an empty ` + "`text`" + ` is not an empty message.

### Read a thread

    sl messages read <channel> --thread <parent_ts> --output json

### Post a message / reply in a thread

    sl messages send <channel> "hello" --output json          # returns {"channel","ts"}
    sl messages send <channel> "in thread" --thread <ts> --output json
    sl messages reply <channel> <thread_ts> "reply text" --output json

### Multiline / long bodies

    sl messages send <channel> - <<'EOF'
    line 1
    line 2
    EOF
    # or: sl messages send <channel> --file body.txt

### React to a message

    sl messages react <channel> <ts> thumbsup    # emoji name without colons

### Edit or delete your own message

    sl messages edit <channel> <ts> "new text" --yes --output json
    sl messages delete <channel> <ts> --yes --output json
    # edit/delete only work on messages you posted; --yes is required off a TTY

### Search

    sl search "deploy failed" --output json
    sl search "release" --in general --from @alice --count 20 --output json
    # Scope: search covers every conversation you can see, including DMs and
    # group DMs (there is no channel-only default). Narrow with --in / --from.

## Cautions

- ts is a string; keep it quoted in scripts.
- Channel arguments accept a Slack ID (C.../D.../G...) or a ` + "`.config/slack-cli.json`" + ` alias.
- The session can expire; if auth.test fails, re-register with a fresh cURL (` + "`sl auth guide`" + `).
- Never echo or log the token/cookie; ` + "`sl auth list`" + ` output is safe (credentials are excluded).
`
