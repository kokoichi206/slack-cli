package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kokoichi206/slack-cli/internal/config"
	"github.com/kokoichi206/slack-cli/internal/output"
	"github.com/kokoichi206/slack-cli/internal/slack"
)

// channelsListResult は list 出力のエンベロープ。
// トップレベルをオブジェクトにすることで、next_cursor など兄弟フィールドを
// 後方互換を保ったまま足せる(裸配列だと拡張が破壊的変更になる)。
// next_cursor は「次ページなし」を空文字で表す(null と区別しない)。
type channelsListResult struct {
	Channels   []slack.Channel `json:"channels"`
	NextCursor string          `json:"next_cursor"`
}

func (a *app) channelsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "channels",
		Aliases: []string{"channel"},
		Short:   "List and inspect channels, DMs, and group chats",
	}
	cmd.AddCommand(a.channelsListCmd(), a.channelsGetCmd(), a.channelsAliasesCmd())
	return cmd
}

// channelsAliasesCmd はプロジェクト設定(.config/slack-cli.json)の channels を表示する。
// agent がリポジトリに紐づくチャンネルを発見するための入口。
func (a *app) channelsAliasesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "aliases",
		Short: "Show channel aliases defined in .config/slack-cli.json",
		Args:  exactArgs(0, "sl channels aliases"),
		RunE: func(_ *cobra.Command, _ []string) error {
			proj, err := a.loadProject()
			if err != nil {
				return err
			}
			if proj == nil {
				return fmt.Errorf("no .config/%s found in this directory or its parents", config.ProjectConfigName)
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, struct {
					Dir      string            `json:"dir"`
					Channels map[string]string `json:"channels"`
				}{proj.Dir, proj.Channels})
			}
			rows := make([][]string, 0, len(proj.Channels))
			for _, alias := range proj.ChannelAliases() {
				rows = append(rows, []string{alias, proj.Channels[alias]})
			}
			return output.WriteTable(a.deps.Stdout, []string{"ALIAS", "CHANNEL_ID"}, rows)
		},
	}
}

func (a *app) channelsListCmd() *cobra.Command {
	var (
		types           []string
		filter          string
		limit           int
		all             bool
		excludeArchived bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List channels you can access (public and private by default)",
		Long: "List conversations. Defaults to public and private channels; pass --types to include DMs (im) " +
			"or group DMs (mpim). By default fetches one page; use --all to follow pagination.",
		Args: exactArgs(0, "sl channels list [--types ...] [--filter <substr>] [--limit N] [--all]"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := a.client()
			if err != nil {
				return err
			}

			// Slack の conversations.list は types 省略時 public_channel だけを返すため、
			// 既定として private も含める。DM(im)/group DM(mpim)は明示指定に委ねる。
			effectiveTypes := types
			if len(effectiveTypes) == 0 {
				effectiveTypes = []string{"public_channel", "private_channel"}
			}

			channels := []slack.Channel{}
			cursor := ""
			nextCursor := ""
			for {
				page, next, err := client.ConversationsList(cmd.Context(), slack.ConversationsParams{
					Types:           effectiveTypes,
					ExcludeArchived: excludeArchived,
					Limit:           limit,
					Cursor:          cursor,
				})
				if err != nil {
					return err
				}
				channels = append(channels, page...)
				nextCursor = next
				// next == "" は最終ページ。next == cursor は Slack 側が同じカーソルを
				// 返し続ける異常応答で、そのまま辿ると無限ループになるため打ち切る。
				if !all || next == "" || next == cursor {
					break
				}
				cursor = next
			}

			if filter != "" {
				kept := channels[:0]
				for _, c := range channels {
					if strings.Contains(strings.ToLower(c.Name), strings.ToLower(filter)) {
						kept = append(kept, c)
					}
				}
				channels = kept
			}

			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, channelsListResult{Channels: channels, NextCursor: nextCursor})
			}
			rows := make([][]string, 0, len(channels))
			for _, c := range channels {
				member := ""
				if c.IsMember {
					member = "*"
				}
				rows = append(rows, []string{c.ID, output.Truncate(c.Name, 40), c.Kind(), fmt.Sprint(c.NumMembers), member})
			}
			return output.WriteTable(a.deps.Stdout, []string{"CHANNEL_ID", "NAME", "TYPE", "MEMBERS", "JOINED"}, rows)
		},
	}
	cmd.Flags().StringSliceVar(&types, "types", nil, "conversation types (default public_channel,private_channel): public_channel,private_channel,mpim,im")
	cmd.Flags().StringVar(&filter, "filter", "", "filter by name substring (case-insensitive; applied client-side)")
	cmd.Flags().IntVar(&limit, "limit", 200, "page size per API call (max 1000)")
	cmd.Flags().BoolVar(&all, "all", false, "follow pagination and return every conversation")
	cmd.Flags().BoolVar(&excludeArchived, "exclude-archived", false, "omit archived conversations")
	return cmd
}

func (a *app) channelsGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <channel>",
		Short: "Show a conversation's details (accepts a channel ID or alias)",
		Args:  exactArgs(1, "sl channels get <channel>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			channel, err := a.resolveChannel(args[0])
			if err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			c, err := client.ConversationsInfo(cmd.Context(), channel)
			if err != nil {
				return err
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, c)
			}
			rows := [][]string{
				{"channel_id", c.ID},
				{"name", c.Name},
				{"type", c.Kind()},
				{"members", fmt.Sprint(c.NumMembers)},
				{"archived", fmt.Sprint(c.IsArchived)},
				{"topic", c.Topic.Value},
				{"purpose", c.Purpose.Value},
			}
			return output.WriteTable(a.deps.Stdout, []string{"FIELD", "VALUE"}, rows)
		},
	}
}
