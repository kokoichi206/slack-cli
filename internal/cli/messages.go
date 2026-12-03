package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kokoichi206/slack-cli/internal/output"
	"github.com/kokoichi206/slack-cli/internal/slack"
)

// postResult は投稿系コマンドの JSON 出力。
// 後続コマンド(reply / reaction / edit / delete)へそのまま渡せるよう channel と ts を必ず含める。
type postResult struct {
	Channel string `json:"channel"`
	TS      string `json:"ts"`
}

// messagesReadResult は read 出力のエンベロープ。
// トップレベルをオブジェクトにして next_cursor を露出し、エージェントが続きを辿れるようにする。
// next_cursor は「次ページなし」を空文字で表す。
type messagesReadResult struct {
	Messages   []slack.Message `json:"messages"`
	NextCursor string          `json:"next_cursor"`
}

func (a *app) messagesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "messages",
		Aliases: []string{"msg"},
		Short:   "Read and post messages",
	}
	cmd.AddCommand(
		a.messagesReadCmd(),
		a.messagesSendCmd(),
		a.messagesReplyCmd(),
		a.reactionCmd(),
		a.messagesEditCmd(),
		a.messagesDeleteCmd(),
	)
	return cmd
}

func (a *app) messagesReadCmd() *cobra.Command {
	var (
		limit  int
		thread string
		cursor string
	)
	cmd := &cobra.Command{
		Use:   "read <channel>",
		Short: "Fetch recent messages (newest first), or a thread's replies with --thread",
		Long: "Fetch channel history (newest first), or a thread's replies with --thread.\n" +
			"JSON output includes next_cursor; pass it back via --cursor to page further (empty when no more).",
		Args: exactArgs(1, "sl messages read <channel> [--limit N] [--thread <ts>] [--cursor <c>]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			channel, err := a.resolveChannel(args[0])
			if err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}

			var (
				msgs       []slack.Message
				nextCursor string
			)
			if thread != "" {
				if err := validateTS(thread); err != nil {
					return err
				}
				msgs, nextCursor, err = client.ConversationsReplies(cmd.Context(), channel, thread, limit, cursor)
			} else {
				msgs, nextCursor, err = client.ConversationsHistory(cmd.Context(), slack.HistoryParams{Channel: channel, Limit: limit, Cursor: cursor})
			}
			if err != nil {
				return err
			}

			f, err := a.format()
			if err != nil {
				return err
			}
			switch f {
			case output.FormatJSON:
				return output.WriteJSON(a.deps.Stdout, messagesReadResult{Messages: msgs, NextCursor: nextCursor})
			case output.FormatText:
				for _, m := range msgs {
					fmt.Fprintf(a.deps.Stdout, "--- %s | %s | ts=%s\n%s\n",
						formatTS(m.TS), output.StripControl(m.Author()), m.TS, output.StripControl(m.DisplayText()))
				}
				return nil
			default:
				rows := make([][]string, 0, len(msgs))
				for _, m := range msgs {
					rows = append(rows, []string{m.TS, formatTS(m.TS), output.Truncate(m.Author(), 18), output.Truncate(m.DisplayText(), 60)})
				}
				return output.WriteTable(a.deps.Stdout, []string{"TS", "TIME", "FROM", "TEXT"}, rows)
			}
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "number of messages to fetch (max 1000)")
	cmd.Flags().StringVar(&thread, "thread", "", "fetch replies to this thread parent ts instead of channel history")
	cmd.Flags().StringVar(&cursor, "cursor", "", "pagination cursor from a previous call's next_cursor")
	return cmd
}

func (a *app) messagesSendCmd() *cobra.Command {
	var (
		file   string
		thread string
	)
	cmd := &cobra.Command{
		Use:   "send <channel> [text]",
		Short: "Post a message (text as argument, `-` for stdin, or --file)",
		Args:  rangeArgs(1, 2, "sl messages send <channel> [text|-] [--file <path>] [--thread <ts>]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			channel, err := a.resolveChannel(args[0])
			if err != nil {
				return err
			}
			text, err := a.readBody(args, 1, file)
			if err != nil {
				return err
			}
			if thread != "" {
				if err := validateTS(thread); err != nil {
					return err
				}
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			ch, ts, err := client.PostMessage(cmd.Context(), channel, text, thread)
			if err != nil {
				return err
			}
			return a.printPostResult(postResult{Channel: ch, TS: ts}, "sent")
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "read the message text from a file")
	cmd.Flags().StringVar(&thread, "thread", "", "post as a reply to this thread parent ts")
	return cmd
}

func (a *app) messagesReplyCmd() *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "reply <channel> <thread_ts> [text]",
		Short: "Reply in a thread (shortcut for send --thread)",
		Args:  rangeArgs(2, 3, "sl messages reply <channel> <thread_ts> [text|-] [--file <path>]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			channel, err := a.resolveChannel(args[0])
			if err != nil {
				return err
			}
			threadTS := args[1]
			if err := validateTS(threadTS); err != nil {
				return err
			}
			text, err := a.readBody(args, 2, file)
			if err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			ch, ts, err := client.PostMessage(cmd.Context(), channel, text, threadTS)
			if err != nil {
				return err
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, struct {
					postResult
					ThreadTS string `json:"thread_ts"`
				}{postResult{Channel: ch, TS: ts}, threadTS})
			}
			fmt.Fprintf(a.deps.Stdout, "replied: channel=%s ts=%s thread_ts=%s\n", ch, ts, threadTS)
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "read the message text from a file")
	return cmd
}

// reactionCmd は emoji リアクションを名詞グループにまとめる(add/remove)。
// リアクションはメッセージ(channel + ts)に属するため messages 配下に置く。
func (a *app) reactionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "reaction",
		Aliases: []string{"reactions"},
		Short:   "Add or remove emoji reactions on a message",
	}
	cmd.AddCommand(
		a.reactionOpCmd("add", "Add an emoji reaction (emoji name without colons)", "reacted",
			func(c *slack.Client, ctx context.Context, ch, ts, emoji string) error {
				return c.AddReaction(ctx, ch, ts, emoji)
			}),
		a.reactionOpCmd("remove", "Remove one of your emoji reactions", "unreacted",
			func(c *slack.Client, ctx context.Context, ch, ts, emoji string) error {
				return c.RemoveReaction(ctx, ch, ts, emoji)
			}),
	)
	return cmd
}

// reactionOpCmd は add / remove の共通実装。両者は API メソッドと表示動詞だけが異なる。
func (a *app) reactionOpCmd(op, short, verb string, call func(*slack.Client, context.Context, string, string, string) error) *cobra.Command {
	return &cobra.Command{
		Use:   op + " <channel> <ts> <emoji>",
		Short: short,
		Args:  exactArgs(3, "sl messages reaction "+op+" <channel> <ts> <emoji>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			channel, err := a.resolveChannel(args[0])
			if err != nil {
				return err
			}
			ts := args[1]
			if err := validateTS(ts); err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			if err := call(client, cmd.Context(), channel, ts, args[2]); err != nil {
				return err
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, struct {
					Channel string `json:"channel"`
					TS      string `json:"ts"`
					Emoji   string `json:"emoji"`
				}{channel, ts, args[2]})
			}
			fmt.Fprintf(a.deps.Stdout, "%s: channel=%s ts=%s emoji=%s\n", verb, channel, ts, args[2])
			return nil
		},
	}
}

func (a *app) messagesEditCmd() *cobra.Command {
	var (
		file string
		yes  bool
	)
	cmd := &cobra.Command{
		Use:   "edit <channel> <ts> [text]",
		Short: "Overwrite a message's text (own messages only)",
		Args:  rangeArgs(2, 3, "sl messages edit <channel> <ts> [text|-] [--file <path>]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			channel, err := a.resolveChannel(args[0])
			if err != nil {
				return err
			}
			ts := args[1]
			if err := validateTS(ts); err != nil {
				return err
			}
			text, err := a.readBody(args, 2, file)
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("overwrite message %s in %s", ts, channel), yes); err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			ch, updatedTS, err := client.UpdateMessage(cmd.Context(), channel, ts, text)
			if err != nil {
				return err
			}
			return a.printPostResult(postResult{Channel: ch, TS: updatedTS}, "edited")
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "read the message text from a file")
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}

func (a *app) messagesDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <channel> <ts>",
		Short: "Delete a message (own messages only)",
		Args:  exactArgs(2, "sl messages delete <channel> <ts>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			channel, err := a.resolveChannel(args[0])
			if err != nil {
				return err
			}
			ts := args[1]
			if err := validateTS(ts); err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("delete message %s in %s", ts, channel), yes); err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			ch, deletedTS, err := client.DeleteMessage(cmd.Context(), channel, ts)
			if err != nil {
				return err
			}
			return a.printPostResult(postResult{Channel: ch, TS: deletedTS}, "deleted")
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}

func (a *app) printPostResult(res postResult, verb string) error {
	f, err := a.format()
	if err != nil {
		return err
	}
	if f == output.FormatJSON {
		return output.WriteJSON(a.deps.Stdout, res)
	}
	fmt.Fprintf(a.deps.Stdout, "%s: channel=%s ts=%s\n", verb, res.Channel, res.TS)
	return nil
}
