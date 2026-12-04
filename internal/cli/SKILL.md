---
name: slack-cli
description: Operate Slack (read channels/threads, post & reply to messages, add reactions, search) via the `sl` CLI as the signed-in user's browser session. Use when asked to read or send Slack messages, reply in a thread, react, or search Slack.
---

# Slack CLI (`sl`)

`sl` operates Slack using the signed-in user's browser session (xoxc token + xoxd cookie) — everything you send appears as that user's own message. Be careful with wording; you are speaking as them.

For the complete reference, run:

    sl docs

## Essentials

- Always pass `--output json`; results include `channel` / `ts` / `user` for chaining.
- List outputs are wrapped in an object: `{"channels": [...], "next_cursor": ""}` / `{"messages": [...], "next_cursor": ""}`. Feed a non-empty `next_cursor` back via `--cursor` (or `--all` on `channels list`) to page further.
- Exit codes: 0 success, 1 API error, 2 usage error. Error text goes to stderr.
- Destructive commands (`messages edit`, `messages delete`, `auth remove`) require `--yes` in non-interactive mode.
- Switch workspaces with `--workspace <alias>` (`sl auth list` shows aliases).
- `ts` values are strings like "1700000000.123456" — keep them quoted.
- If no workspace is configured, tell the user to run `sl auth guide` — it walks through copying a Slack request as cURL and importing it.

## Core workflows

Check the repo's channel aliases first (defined in `.config/slack-cli.json`, usable anywhere a channel is accepted):

    sl channels aliases --output json
    sl messages send general "text" --output json    # alias instead of a channel ID

Find a channel, read messages (list defaults to public + private; add `--types im,mpim` for DMs):

    sl channels list --filter "<name substring>" --output json
    sl messages read <channel> --limit 20 --output json

App and incoming-webhook posts often leave `text` empty and put the body in `attachments`
(legacy cards) or `blocks` (Block Kit). Both are in the JSON, and table/text output falls
back to them — an empty `text` does not mean an empty message.

Read a thread, reply into it:

    sl messages read <channel> --thread <parent_ts> --output json
    sl messages reply <channel> <parent_ts> "text" --output json

Post a new message and react:

    sl messages send <channel> "text" --output json   # returns {"channel","ts"}
    sl messages react <channel> <ts> thumbsup

Edit or delete your own message (needs --yes when non-interactive):

    sl messages edit <channel> <ts> "new text" --yes --output json
    sl messages delete <channel> <ts> --yes --output json

Search (covers everything you can see, including DMs; narrow with --in / --from):

    sl search "query" --in general --from @alice --output json

Multiline body via stdin:

    sl messages send <channel> - <<'EOF'
    ...
    EOF

## Cautions

- The browser session can expire; if a call fails with an auth error, ask the user to re-run `sl auth guide`.
- Channel arguments accept a Slack ID (C.../D.../G...) or a `.config/slack-cli.json` alias, not a bare `#name`.
- Never echo or log the token/cookie; `sl auth list` output is safe (credentials are excluded).
