// Package cli は cobra コマンド定義の薄い層。
// 入出力の整形とバリデーションのみを担い、API 呼び出しは internal/slack に委譲する。
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kokoichi206/slack-cli/internal/config"
	"github.com/kokoichi206/slack-cli/internal/output"
	"github.com/kokoichi206/slack-cli/internal/slack"
)

type Deps struct {
	Stdout     io.Writer
	Stderr     io.Writer
	Stdin      io.Reader
	ConfigPath string // 空なら config.Path()
	// TTY 判定は用途ごとに分ける: 出力形式の既定は stdout、対話(確認・トークン入力)は stdin で決める。
	StdoutIsTTY bool
	StdinIsTTY  bool
	Getenv      func(string) string
	Version     string
	Home        string // 空なら os.UserHomeDir()。agent init --scope user の書き込み先
	WorkDir     string // 空ならカレントディレクトリ。agent init --scope repo の書き込み先

	// ReadPassword は TTY での貼り付け入力に使う(エコーなし)。
	// nil の場合は Stdin からの読みにフォールバックする(テスト用)。
	ReadPassword func() ([]byte, error)

	// Clipboard は空なら pbpaste 等の OS クリップボードから読む。テストで差し替える。
	Clipboard func() (string, error)

	// NewClient は空なら slack.New。テストで httptest サーバーへ向けるための差し替え点。
	NewClient func(ws config.Workspace) *slack.Client
}

// UsageError は使い方の誤り(終了コード 2)を API エラー(終了コード 1)と区別する。
type UsageError struct{ Err error }

func (e *UsageError) Error() string { return e.Err.Error() }
func (e *UsageError) Unwrap() error { return e.Err }

func usagef(format string, a ...any) error {
	return &UsageError{Err: fmt.Errorf(format, a...)}
}

// ExitCode はエラーを終了コードに写像する: 1=API/実行時エラー, 2=使い方エラー。
// cobra は未知のサブコマンドを素のエラーで返すため、文字列前置きでも判定する。
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var usageErr *UsageError
	if errors.As(err, &usageErr) || strings.HasPrefix(err.Error(), "unknown command") {
		return 2
	}
	return 1
}

type app struct {
	deps Deps

	workspaceFlag string
	outputFlag    string

	project       *config.Project
	projectLoaded bool
}

func New(deps Deps) *cobra.Command {
	if deps.Getenv == nil {
		deps.Getenv = os.Getenv
	}
	a := &app{deps: deps}

	root := &cobra.Command{
		Use:           "sl",
		Short:         "Slack CLI for humans and AI agents",
		Long:          "sl operates Slack as your signed-in browser session (xoxc token + xoxd cookie).\nRun `sl docs` for an AI-agent oriented full reference.",
		Version:       deps.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(deps.Stdout)
	root.SetErr(deps.Stderr)
	root.SetIn(nopReadCloser{deps.Stdin})
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &UsageError{Err: err}
	})

	pf := root.PersistentFlags()
	pf.StringVar(&a.workspaceFlag, "workspace", "", "workspace alias to use (default: the one set by 'sl auth set-default', or the only workspace)")
	pf.StringVarP(&a.outputFlag, "output", "o", "", "output format: json|table|text (default: table on TTY, json otherwise)")

	root.AddCommand(
		a.authCmd(),
		a.channelsCmd(),
		a.messagesCmd(),
		a.searchCmd(),
		a.docsCmd(),
		a.agentCmd(),
		a.updateCmd(),
	)
	return root
}

type nopReadCloser struct{ io.Reader }

func (nopReadCloser) Close() error { return nil }

func (a *app) configPath() (string, error) {
	if a.deps.ConfigPath != "" {
		return a.deps.ConfigPath, nil
	}
	return config.Path()
}

func (a *app) loadConfig() (*config.Config, string, error) {
	path, err := a.configPath()
	if err != nil {
		return nil, "", err
	}
	if warn := config.PermWarning(path); warn != "" {
		fmt.Fprintln(a.deps.Stderr, warn)
	}
	cfg, err := config.Load(path)
	if err != nil {
		return nil, "", err
	}
	return cfg, path, nil
}

func (a *app) newClient(ws config.Workspace) *slack.Client {
	if a.deps.NewClient != nil {
		return a.deps.NewClient(ws)
	}
	return slack.New(ws.URL, ws.Token, ws.Cookie)
}

// loadProject はリポジトリスコープ設定(.config/slack-cli.json)を一度だけ読む。
// 見つからない場合は nil を返し、各機能は通常動作にフォールバックする
// (プロジェクト設定はオプショナルな入力であり、必須データではない)。
func (a *app) loadProject() (*config.Project, error) {
	if a.projectLoaded {
		return a.project, nil
	}
	workDir := a.deps.WorkDir
	if workDir == "" {
		workDir = "."
	}
	home := a.deps.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	proj, err := config.FindProject(workDir, home)
	if err != nil {
		return nil, err
	}
	a.project = proj
	a.projectLoaded = true
	return proj, nil
}

// client は選択中のワークスペースを解決して API クライアントを返す。
func (a *app) client() (*slack.Client, error) {
	cfg, _, err := a.loadConfig()
	if err != nil {
		return nil, err
	}
	_, ws, err := cfg.Resolve(a.workspaceFlag)
	if err != nil {
		return nil, err
	}
	return a.newClient(ws), nil
}

// channelIDPattern は Slack のチャンネル/DM/グループ ID(C/D/G で始まる英大文字+数字)。
var channelIDPattern = regexp.MustCompile(`^[CDG][A-Z0-9]{6,}$`)

// resolveChannel は channel 引数を解決する。Slack ID ならそのまま、
// それ以外はプロジェクト設定 channels のエイリアスとして引く(先頭 # は許容して除去)。
func (a *app) resolveChannel(arg string) (string, error) {
	if channelIDPattern.MatchString(arg) {
		return arg, nil
	}
	alias := strings.TrimPrefix(arg, "#")
	proj, err := a.loadProject()
	if err != nil {
		return "", err
	}
	if proj == nil {
		return "", usagef("invalid channel %q: not a Slack ID, and no .config/slack-cli.json defines channel aliases", arg)
	}
	if id, ok := proj.Channels[alias]; ok {
		return id, nil
	}
	return "", usagef("unknown channel alias %q; defined in %s: %s",
		alias, filepath.Join(proj.Dir, ".config", config.ProjectConfigName), strings.Join(proj.ChannelAliases(), ", "))
}

func (a *app) format() (output.Format, error) {
	if a.outputFlag == "" {
		return output.Default(a.deps.StdoutIsTTY), nil
	}
	f, err := output.Parse(a.outputFlag)
	if err != nil {
		return "", &UsageError{Err: err}
	}
	return f, nil
}

// confirm は破壊的操作のガード。非 TTY では --yes を必須にして agent の誤爆を防ぐ。
func (a *app) confirm(action string, yes bool) error {
	if yes {
		return nil
	}
	if !a.deps.StdinIsTTY {
		return usagef("refusing to %s without confirmation; pass --yes in non-interactive mode", action)
	}
	fmt.Fprintf(a.deps.Stderr, "%s? [y/N]: ", action)
	line, err := bufio.NewReader(a.deps.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("read confirmation: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	}
	return fmt.Errorf("aborted")
}

// readBody は本文を フラグ --file > 引数 "-"(stdin) > 引数そのまま の順で解決する。
func (a *app) readBody(args []string, argIndex int, file string) (string, error) {
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	if len(args) <= argIndex {
		return "", usagef("message text is required (as an argument, `-` for stdin, or --file)")
	}
	body := args[argIndex]
	if body == "-" {
		data, err := io.ReadAll(a.deps.Stdin)
		if err != nil {
			return "", err
		}
		body = strings.TrimRight(string(data), "\n")
	}
	if body == "" {
		return "", usagef("message text is empty")
	}
	return body, nil
}

func exactArgs(n int, usage string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != n {
			return usagef("expected %d argument(s): %s", n, usage)
		}
		return nil
	}
}

func rangeArgs(min, max int, usage string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) < min || len(args) > max {
			return usagef("expected %d-%d argument(s): %s", min, max, usage)
		}
		return nil
	}
}

// validateTS はメッセージ ts("1700000000.123456" 形式)の最小検証を行う。
// 精度を落とさないよう数値変換はせず、文字列のまま扱う。
func validateTS(s string) error {
	if s == "" {
		return usagef("timestamp (ts) is empty")
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' {
			return usagef("invalid ts %q: must be a Slack timestamp like 1700000000.123456", s)
		}
	}
	return nil
}

// formatTS は Slack の ts("<unix>.<micro>")を人間可読な時刻へ整形する。
func formatTS(ts string) string {
	if ts == "" {
		return "-"
	}
	sec := ts
	if before, _, ok := strings.Cut(ts, "."); ok {
		sec = before
	}
	var unix int64
	for _, r := range sec {
		if r < '0' || r > '9' {
			return ts
		}
		unix = unix*10 + int64(r-'0')
	}
	return time.Unix(unix, 0).Local().Format("2006-01-02 15:04")
}
