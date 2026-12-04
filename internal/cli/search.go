package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kokoichi206/slack-cli/internal/output"
)

func (a *app) searchCmd() *cobra.Command {
	var (
		in    string
		from  string
		count int
		page  int
	)
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search messages across the workspace (Slack search operators supported)",
		Long: "Full-text search using search.messages. --in and --from add `in:` / `from:` operators to the query.\n" +
			"Scope: searches every conversation you can see, including DMs and group DMs. Narrow with --in / --from.",
		Args: rangeArgs(1, 32, "sl search <query> [--in <channel>] [--from <user>] [--count N] [--page N]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := strings.Join(args, " ")
			if in != "" {
				query += " in:" + in
			}
			if from != "" {
				query += " from:" + from
			}

			client, err := a.client()
			if err != nil {
				return err
			}
			res, err := client.SearchMessages(cmd.Context(), query, count, page)
			if err != nil {
				return err
			}

			f, err := a.format()
			if err != nil {
				return err
			}
			switch f {
			case output.FormatJSON:
				return output.WriteJSON(a.deps.Stdout, res)
			case output.FormatText:
				for _, m := range res.Matches {
					fmt.Fprintf(a.deps.Stdout, "--- #%s | %s | ts=%s\n%s\n%s\n",
						output.StripControl(m.Channel.Name), output.StripControl(displayName(m.Username, m.User)), m.TS,
						output.StripControl(m.DisplayText()), m.Permalink)
				}
				return nil
			default:
				rows := make([][]string, 0, len(res.Matches))
				for _, m := range res.Matches {
					rows = append(rows, []string{
						m.TS, output.Truncate(m.Channel.Name, 20),
						output.Truncate(displayName(m.Username, m.User), 16), output.Truncate(m.DisplayText(), 50),
					})
				}
				fmt.Fprintf(a.deps.Stderr, "%d matches (page %d/%d)\n", res.Total, res.Paging.Page, res.Paging.Pages)
				return output.WriteTable(a.deps.Stdout, []string{"TS", "CHANNEL", "FROM", "TEXT"}, rows)
			}
		},
	}
	cmd.Flags().StringVar(&in, "in", "", "restrict to a channel (adds `in:<value>` to the query)")
	cmd.Flags().StringVar(&from, "from", "", "restrict to a sender (adds `from:<value>` to the query)")
	cmd.Flags().IntVar(&count, "count", 20, "results per page")
	cmd.Flags().IntVar(&page, "page", 1, "result page (1-based)")
	return cmd
}

func displayName(username, user string) string {
	if username != "" {
		return username
	}
	if user != "" {
		return user
	}
	return "-"
}
