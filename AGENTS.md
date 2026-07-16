# slack-cli — agent guide

This repo builds `sl`, a Slack CLI for humans and AI agents.

## Using the built CLI

Run `sl docs` for the complete self-contained reference (workflows, search, cautions).
Quick rules:

- Always pass `--output json`. Responses mirror the Slack Web API and include IDs for chaining.
- Exit codes: 0 = success, 1 = API error, 2 = usage error.
- Destructive commands (`messages edit`, `messages delete`, `auth remove`) need `--yes` in non-interactive mode.
- Channel arguments accept a Slack ID (C.../D.../G...) or a `.config/slack-cli.json` alias.
- `ts` values are strings like "1700000000.123456" — keep them quoted.
- The session (xoxc + xoxd) can expire; on an auth error, ask the user to re-run `sl auth guide`.

## Working on this codebase

- Layout: `internal/slack` (API contract layer, no CLI concerns) / `internal/cli` (thin cobra layer) /
  `internal/curlparse` (cURL token extraction, pure functions) / `internal/config` / `internal/output`.
- Auth is browser-session only: xoxc token in the POST body `token` field, xoxd as `Cookie: d=<url-encoded>`,
  posted to `{workspace_url}/api/{method}`. Slack returns HTTP 200 with `"ok":false` on errors — check both.
- API types in `internal/slack/types.go` must match https://api.slack.com/methods.
- Tests: `go test ./...` uses `httptest` mock servers only; never hits the real Slack API.
- If you change command behavior, update the embedded reference in `internal/cli/docs.go`
  and the skill. The canonical skill is `internal/cli/SKILL.md` (embedded into the binary for
  `sl agent init`); `.claude/skills/slack-cli/SKILL.md` must be an identical copy
  (enforced by TestRepoSkillMatchesEmbedded).
