package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kokoichi206/slack-cli/internal/config"
	"github.com/kokoichi206/slack-cli/internal/slack"
)

type runOpts struct {
	stdin      string
	stdinIsTTY bool
	clipboard  string
	configPath string
	workDir    string
	home       string
}

// runCLI は httptest サーバーを Slack API に見立て、完全な Deps 注入で cli を E2E 実行する。
// NewClient を差し替えることで、ワークスペース URL に依存せず全リクエストを test サーバーへ向ける。
func runCLI(t *testing.T, handler http.HandlerFunc, opts runOpts, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	if opts.configPath == "" {
		opts.configPath = filepath.Join(t.TempDir(), "workspaces.json")
	}

	var out, errBuf bytes.Buffer
	deps := Deps{
		Stdout:      &out,
		Stderr:      &errBuf,
		Stdin:       strings.NewReader(opts.stdin),
		ConfigPath:  opts.configPath,
		StdoutIsTTY: false,
		StdinIsTTY:  opts.stdinIsTTY,
		Getenv:      func(string) string { return "" },
		Version:     "test",
		WorkDir:     opts.workDir,
		Home:        opts.home,
		Clipboard:   func() (string, error) { return opts.clipboard, nil },
		NewClient: func(ws config.Workspace) *slack.Client {
			return slack.New(srv.URL, ws.Token, ws.Cookie)
		},
	}
	root := New(deps)
	root.SetArgs(args)
	err = root.Execute()
	return out.String(), errBuf.String(), err
}

// seedConfig は既存ワークスペースを持つ config ファイルを書く。
func seedConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workspaces.json")
	cfg := &config.Config{
		Default: "work",
		Workspaces: map[string]config.Workspace{
			"work": {Token: "xoxc-t", Cookie: "xoxd-c", URL: "https://work.slack.com", TeamID: "T1", TeamName: "Work", UserID: "U1"},
		},
	}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

const sampleCurl = `curl 'https://myteam.slack.com/api/conversations.history' ` +
	`-H 'cookie: d=xoxd-abc%2Fdef' --data-raw 'token=xoxc-99&channel=C1'`

func TestAuthLoginFromClipboard(t *testing.T) {
	var gotToken, gotCookie string
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotToken = r.Form.Get("token")
		gotCookie = r.Header.Get("Cookie")
		_, _ = w.Write([]byte(`{"ok":true,"url":"https://myteam.slack.com/","team":"MyTeam","user":"me","team_id":"T9","user_id":"U9"}`))
	}
	cfgPath := filepath.Join(t.TempDir(), "workspaces.json")
	stdout, _, err := runCLI(t, handler, runOpts{clipboard: sampleCurl, configPath: cfgPath},
		"auth", "login", "--from-clipboard", "--output", "json")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if gotToken != "xoxc-99" {
		t.Errorf("token sent = %q", gotToken)
	}
	if gotCookie != "d=xoxd-abc%2Fdef" {
		t.Errorf("cookie sent = %q", gotCookie)
	}

	var view authWorkspaceView
	if err := json.Unmarshal([]byte(stdout), &view); err != nil {
		t.Fatalf("decode output: %v (%s)", err, stdout)
	}
	if view.Alias != "myteam" || view.TeamName != "MyTeam" || !view.IsDefault {
		t.Errorf("view = %+v", view)
	}

	// 保存内容: token/cookie が config に入り、auth.test の結果が反映されている。
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	ws := cfg.Workspaces["myteam"]
	if ws.Token != "xoxc-99" || ws.Cookie != "xoxd-abc/def" || ws.TeamID != "T9" {
		t.Errorf("saved workspace = %+v", ws)
	}
}

func TestAuthLoginFromStdin(t *testing.T) {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"team":"T","user":"u","team_id":"T1","user_id":"U1"}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{stdin: sampleCurl, stdinIsTTY: false},
		"auth", "login", "--name", "custom", "--output", "json")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(stdout, `"alias": "custom"`) {
		t.Errorf("stdout = %s", stdout)
	}
}

func TestAuthListHidesCredentials(t *testing.T) {
	cfgPath := seedConfig(t)
	stdout, _, err := runCLI(t, okHandler, runOpts{configPath: cfgPath}, "auth", "list", "--output", "json")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if strings.Contains(stdout, "xoxc-") || strings.Contains(stdout, "xoxd-") {
		t.Errorf("credentials leaked in output: %s", stdout)
	}
}

func TestChannelsListJSON(t *testing.T) {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"channels":[{"id":"C1","name":"general","is_channel":true,"num_members":5}]}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)}, "channels", "list", "--output", "json")
	if err != nil {
		t.Fatalf("channels list: %v", err)
	}
	// トップレベルはエンベロープ(オブジェクト)で、channels と next_cursor を持つ。
	var res struct {
		Channels   []slack.Channel `json:"channels"`
		NextCursor string          `json:"next_cursor"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode: %v (%s)", err, stdout)
	}
	if len(res.Channels) != 1 || res.Channels[0].ID != "C1" {
		t.Errorf("channels = %+v", res.Channels)
	}
}

func TestMessagesReadExposesCursor(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if got := r.Form.Get("cursor"); got != "PREV" {
			t.Errorf("cursor forwarded = %q, want PREV", got)
		}
		_, _ = w.Write([]byte(`{"ok":true,"messages":[{"ts":"1.1","text":"a"}],"response_metadata":{"next_cursor":"NEXT"}}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"messages", "read", "C0123456", "--cursor", "PREV", "--output", "json")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var res struct {
		Messages   []slack.Message `json:"messages"`
		NextCursor string          `json:"next_cursor"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode: %v (%s)", err, stdout)
	}
	if res.NextCursor != "NEXT" || len(res.Messages) != 1 {
		t.Errorf("res = %+v", res)
	}
}

// webhook のカードは text が空で本文が attachments / blocks 側にあるため、
// JSON でそれらを落とさず、table/text 表示でも空行にしない。
func TestMessagesReadExposesAttachmentsAndBlocks(t *testing.T) {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"messages":[` +
			`{"ts":"1.1","text":"","attachments":[{"title":"ECS task stopped","text":"Essential container in task exited"}]},` +
			`{"ts":"1.2","text":"","blocks":[{"type":"section","text":{"type":"mrkdwn","text":"deploy finished"}}]}` +
			`],"response_metadata":{"next_cursor":""}}`))
	}

	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"messages", "read", "C0123456", "--output", "json")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var res struct {
		Messages []slack.Message `json:"messages"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode: %v (%s)", err, stdout)
	}
	if len(res.Messages) != 2 {
		t.Fatalf("messages = %d", len(res.Messages))
	}
	if len(res.Messages[0].Attachments) != 1 || res.Messages[0].Attachments[0].Title != "ECS task stopped" {
		t.Errorf("attachments = %+v", res.Messages[0].Attachments)
	}
	if len(res.Messages[1].Blocks) != 1 || res.Messages[1].Blocks[0].Text.Text != "deploy finished" {
		t.Errorf("blocks = %+v", res.Messages[1].Blocks)
	}

	stdout, _, err = runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"messages", "read", "C0123456", "--output", "text")
	if err != nil {
		t.Fatalf("read text: %v", err)
	}
	for _, want := range []string{"ECS task stopped", "Essential container in task exited", "deploy finished"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("text output missing %q: %s", want, stdout)
		}
	}
}

func TestSearchShowsAttachmentBody(t *testing.T) {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"messages":{"total":1,"matches":[` +
			`{"ts":"1.1","text":"","attachments":[{"text":"ECS is performing maintenance"}],"channel":{"id":"C1","name":"alert"}}` +
			`],"paging":{"page":1,"pages":1}}}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"search", "maintenance", "--output", "text")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !strings.Contains(stdout, "ECS is performing maintenance") {
		t.Errorf("stdout = %s", stdout)
	}
}

func TestChannelsListDefaultsToPublicAndPrivate(t *testing.T) {
	var gotTypes string
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotTypes = r.Form.Get("types")
		_, _ = w.Write([]byte(`{"ok":true,"channels":[]}`))
	}
	// --types 未指定でも conversations.list に public + private を送ることを保証する
	// (Slack の既定は public のみで private が欠落するため)。
	if _, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)}, "channels", "list", "--output", "json"); err != nil {
		t.Fatalf("channels list: %v", err)
	}
	if gotTypes != "public_channel,private_channel" {
		t.Errorf("types sent = %q, want public_channel,private_channel", gotTypes)
	}
}

func TestChannelsListTypesOverride(t *testing.T) {
	var gotTypes string
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotTypes = r.Form.Get("types")
		_, _ = w.Write([]byte(`{"ok":true,"channels":[]}`))
	}
	if _, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"channels", "list", "--types", "im", "--output", "json"); err != nil {
		t.Fatalf("channels list: %v", err)
	}
	if gotTypes != "im" {
		t.Errorf("types sent = %q, want im", gotTypes)
	}
}

func TestMessagesSendJSON(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("text") != "hello" {
			t.Errorf("text = %q", r.Form.Get("text"))
		}
		_, _ = w.Write([]byte(`{"ok":true,"channel":"C1","ts":"1700000000.000100"}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"messages", "send", "C0123456", "hello", "--output", "json")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	var res postResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode: %v (%s)", err, stdout)
	}
	if res.Channel != "C1" || res.TS != "1700000000.000100" {
		t.Errorf("res = %+v", res)
	}
}

func TestChannelAliasResolution(t *testing.T) {
	// プロジェクト設定のエイリアスがチャンネル ID へ解決されることを確認する。
	workDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workDir, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, ".config", config.ProjectConfigName),
		[]byte(`{"channels":{"general":"C0GENERAL"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var gotChannel string
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotChannel = r.Form.Get("channel")
		_, _ = w.Write([]byte(`{"ok":true,"channel":"C0GENERAL","ts":"1.1"}`))
	}
	_, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t), workDir: workDir, home: filepath.Dir(workDir)},
		"messages", "send", "general", "hi", "--output", "json")
	if err != nil {
		t.Fatalf("send via alias: %v", err)
	}
	if gotChannel != "C0GENERAL" {
		t.Errorf("resolved channel = %q, want C0GENERAL", gotChannel)
	}
}

func TestSearchJSON(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if q := r.Form.Get("query"); !strings.Contains(q, "in:general") || !strings.Contains(q, "deploy") {
			t.Errorf("query = %q", q)
		}
		_, _ = w.Write([]byte(`{"ok":true,"messages":{"total":1,"matches":[{"ts":"1.1","text":"deploy done","channel":{"id":"C1","name":"general"}}],"paging":{"page":1,"pages":1}}}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"search", "deploy", "--in", "general", "--output", "json")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !strings.Contains(stdout, "deploy done") {
		t.Errorf("stdout = %s", stdout)
	}
}

func TestMessagesEditJSON(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.URL.Path != "/api/chat.update" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Form.Get("text") != "fixed" || r.Form.Get("ts") != "1700000000.000100" {
			t.Errorf("form = %v", r.Form)
		}
		_, _ = w.Write([]byte(`{"ok":true,"channel":"C1","ts":"1700000000.000100"}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"messages", "edit", "C0123456", "1700000000.000100", "fixed", "--yes", "--output", "json")
	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	var res postResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode: %v (%s)", err, stdout)
	}
	if res.Channel != "C1" {
		t.Errorf("res = %+v", res)
	}
}

func TestMessagesDeleteJSON(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat.delete" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"ok":true,"channel":"C1","ts":"1700000000.000100"}`))
	}
	stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"messages", "delete", "C0123456", "1700000000.000100", "--yes", "--output", "json")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if !strings.Contains(stdout, `"ts": "1700000000.000100"`) {
		t.Errorf("stdout = %s", stdout)
	}
}

func TestMessagesDeleteRequiresYesOffTTY(t *testing.T) {
	var called bool
	handler := func(w http.ResponseWriter, _ *http.Request) {
		called = true
		_, _ = w.Write([]byte(`{"ok":true}`))
	}
	// 非 TTY で --yes 無しは usage error(終了コード 2)で、API を呼ばずに止まる。
	_, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
		"messages", "delete", "C0123456", "1700000000.000100")
	if err == nil {
		t.Fatal("expected refusal without --yes")
	}
	if code := ExitCode(err); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if called {
		t.Error("API should not be called when confirmation is refused")
	}
}

func TestReactionAddAndRemove(t *testing.T) {
	cases := []struct {
		sub  string
		path string
	}{
		{"add", "/api/reactions.add"},
		{"remove", "/api/reactions.remove"},
	}
	for _, c := range cases {
		t.Run(c.sub, func(t *testing.T) {
			var gotPath, gotName string
			handler := func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				gotPath = r.URL.Path
				gotName = r.Form.Get("name")
				_, _ = w.Write([]byte(`{"ok":true}`))
			}
			stdout, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)},
				"messages", "reaction", c.sub, "C0123456", "1700000000.000100", ":thumbsup:", "--output", "json")
			if err != nil {
				t.Fatalf("reaction %s: %v", c.sub, err)
			}
			if gotPath != c.path {
				t.Errorf("path = %q, want %q", gotPath, c.path)
			}
			// コロンは剥がして name に渡す。
			if gotName != "thumbsup" {
				t.Errorf("name = %q, want thumbsup", gotName)
			}
			if !strings.Contains(stdout, `"emoji": ":thumbsup:"`) {
				t.Errorf("stdout = %s", stdout)
			}
		})
	}
}

func TestUnknownCommandExitCode(t *testing.T) {
	_, _, err := runCLI(t, okHandler, runOpts{}, "bogus")
	if err == nil {
		t.Fatal("expected error")
	}
	if code := ExitCode(err); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
}

func TestApiErrorExitCode(t *testing.T) {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
	}
	_, _, err := runCLI(t, handler, runOpts{configPath: seedConfig(t)}, "channels", "get", "C0123456")
	if err == nil {
		t.Fatal("expected error")
	}
	if code := ExitCode(err); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
}

func okHandler(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte(`{"ok":true}`))
}
