package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kokoichi206/slack-cli/internal/config"
	"github.com/kokoichi206/slack-cli/internal/curlparse"
	"github.com/kokoichi206/slack-cli/internal/output"
)

// authWorkspaceView は auth 系コマンドの JSON 出力。トークン・クッキーは決して含めない。
type authWorkspaceView struct {
	Alias     string `json:"alias"`
	TeamName  string `json:"team_name"`
	TeamID    string `json:"team_id"`
	UserID    string `json:"user_id"`
	URL       string `json:"url"`
	IsDefault bool   `json:"is_default"`
}

func (a *app) authCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage Slack workspaces (browser session tokens)",
	}
	cmd.AddCommand(a.authLoginCmd(), a.authListCmd(), a.authSetDefaultCmd(), a.authRemoveCmd(), a.authStatusCmd(), a.authGuideCmd())
	return cmd
}

func (a *app) authLoginCmd() *cobra.Command {
	var (
		name          string
		fromClipboard bool
	)
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Register a workspace from a copied cURL (validated via auth.test)",
		Long: "Register a Slack workspace using a browser session.\n" +
			"In a logged-in Slack tab, open DevTools > Network, right-click any request to /api/... and\n" +
			"\"Copy as cURL\", then either pipe it in or let sl read your clipboard:\n\n" +
			"    pbpaste | sl auth login --name work\n" +
			"    sl auth login --from-clipboard --name work\n\n" +
			"The xoxc token and xoxd cookie are extracted and validated before saving. See `sl auth guide`.",
		Args: exactArgs(0, "sl auth login [--from-clipboard] [--name <alias>]"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			curlText, err := a.readCurl(fromClipboard)
			if err != nil {
				return err
			}
			parsed, err := curlparse.Parse(curlText)
			if err != nil {
				return err
			}

			ws := config.Workspace{
				Token:  parsed.Token,
				Cookie: parsed.Cookie,
				URL:    parsed.WorkspaceURL,
			}
			auth, err := a.newClient(ws).AuthTest(cmd.Context())
			if err != nil {
				return fmt.Errorf("token validation failed (auth.test): %w", err)
			}
			ws.TeamID = auth.TeamID
			ws.TeamName = auth.Team
			ws.UserID = auth.UserID
			if auth.URL != "" {
				ws.URL = strings.TrimRight(auth.URL, "/")
			}

			alias := name
			if alias == "" {
				alias = parsed.WorkspaceName
			}

			cfg, path, err := a.loadConfig()
			if err != nil {
				return err
			}
			cfg.Workspaces[alias] = ws
			if cfg.Default == "" {
				cfg.Default = alias
			}
			if err := cfg.Save(path); err != nil {
				return err
			}

			view := authWorkspaceView{
				Alias:     alias,
				TeamName:  ws.TeamName,
				TeamID:    ws.TeamID,
				UserID:    ws.UserID,
				URL:       ws.URL,
				IsDefault: cfg.Default == alias,
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, view)
			}
			fmt.Fprintf(a.deps.Stdout, "Logged in to %s as %s (alias=%s)\n", ws.TeamName, auth.User, alias)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "alias for this workspace (default: the workspace subdomain)")
	cmd.Flags().BoolVar(&fromClipboard, "from-clipboard", false, "read the copied cURL from the system clipboard instead of stdin")
	return cmd
}

// readCurl は curl コマンド文字列を取得する。
// --from-clipboard 指定時、またはパイプ入力が無い対話実行時はクリップボードから読む。
// それ以外(パイプ経由)は stdin から読む。
func (a *app) readCurl(fromClipboard bool) (string, error) {
	if fromClipboard || a.deps.StdinIsTTY {
		text, err := a.clipboard()
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(text) == "" {
			return "", usagef("clipboard is empty; copy a Slack request as cURL first (see `sl auth guide`)")
		}
		return text, nil
	}
	// stdin は外部入力。curl 1 本には十分な上限を課し、巨大入力での枯渇を防ぐ。
	data, err := io.ReadAll(io.LimitReader(a.deps.Stdin, maxCurlBytes))
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", usagef("no input on stdin; pipe a copied cURL or use --from-clipboard (see `sl auth guide`)")
	}
	return string(data), nil
}

// maxCurlBytes は取り込む cURL 文字列の上限(Copy as cURL 1 本には十分な余裕)。
const maxCurlBytes = 1 << 20

func (a *app) authListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List registered workspaces",
		Args:  exactArgs(0, "sl auth list"),
		RunE: func(_ *cobra.Command, _ []string) error {
			cfg, _, err := a.loadConfig()
			if err != nil {
				return err
			}
			aliases := make([]string, 0, len(cfg.Workspaces))
			for alias := range cfg.Workspaces {
				aliases = append(aliases, alias)
			}
			sort.Strings(aliases)
			views := make([]authWorkspaceView, 0, len(aliases))
			for _, alias := range aliases {
				ws := cfg.Workspaces[alias]
				views = append(views, authWorkspaceView{
					Alias:     alias,
					TeamName:  ws.TeamName,
					TeamID:    ws.TeamID,
					UserID:    ws.UserID,
					URL:       ws.URL,
					IsDefault: alias == cfg.Default,
				})
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, struct {
					Workspaces []authWorkspaceView `json:"workspaces"`
				}{views})
			}
			rows := make([][]string, 0, len(views))
			for _, v := range views {
				def := ""
				if v.IsDefault {
					def = "*"
				}
				rows = append(rows, []string{v.Alias, v.TeamName, v.UserID, v.URL, def})
			}
			return output.WriteTable(a.deps.Stdout, []string{"ALIAS", "TEAM", "USER_ID", "URL", "DEFAULT"}, rows)
		},
	}
}

func (a *app) authSetDefaultCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set-default <alias>",
		Short: "Set the default workspace",
		Args:  exactArgs(1, "sl auth set-default <alias>"),
		RunE: func(_ *cobra.Command, args []string) error {
			cfg, path, err := a.loadConfig()
			if err != nil {
				return err
			}
			alias := args[0]
			if _, ok := cfg.Workspaces[alias]; !ok {
				return usagef("workspace %q not found; run `sl auth list`", alias)
			}
			cfg.Default = alias
			if err := cfg.Save(path); err != nil {
				return err
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, struct {
					Default string `json:"default"`
				}{alias})
			}
			fmt.Fprintf(a.deps.Stdout, "default workspace: %s\n", alias)
			return nil
		},
	}
}

func (a *app) authRemoveCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "remove <alias>",
		Short: "Remove a workspace from local config",
		Args:  exactArgs(1, "sl auth remove <alias>"),
		RunE: func(_ *cobra.Command, args []string) error {
			alias := args[0]
			cfg, path, err := a.loadConfig()
			if err != nil {
				return err
			}
			if _, ok := cfg.Workspaces[alias]; !ok {
				return usagef("workspace %q not found; run `sl auth list`", alias)
			}
			if err := a.confirm(fmt.Sprintf("remove workspace %q", alias), yes); err != nil {
				return err
			}
			delete(cfg.Workspaces, alias)
			if cfg.Default == alias {
				cfg.Default = ""
			}
			if err := cfg.Save(path); err != nil {
				return err
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, struct {
					Removed string `json:"removed"`
					Default string `json:"default,omitempty"`
				}{alias, cfg.Default})
			}
			fmt.Fprintf(a.deps.Stdout, "removed workspace: %s\n", alias)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}

func (a *app) authStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Verify the current workspace via auth.test",
		Args:  exactArgs(0, "sl auth status"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := a.client()
			if err != nil {
				return err
			}
			auth, err := client.AuthTest(cmd.Context())
			if err != nil {
				return err
			}
			f, err := a.format()
			if err != nil {
				return err
			}
			if f == output.FormatJSON {
				return output.WriteJSON(a.deps.Stdout, auth)
			}
			fmt.Fprintf(a.deps.Stdout, "authenticated as %s in %s (user_id=%s, team_id=%s)\n", auth.User, auth.Team, auth.UserID, auth.TeamID)
			return nil
		},
	}
}
