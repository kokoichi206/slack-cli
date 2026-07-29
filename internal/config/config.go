// Package config は複数ワークスペースの認証情報を workspaces.json として読み書きする。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Workspace はブラウザセッション認証で 1 ワークスペースへアクセスするための情報。
// Token(xoxc)と Cookie(d クッキーの xoxd 値)は対で初めて有効になる。
// どちらか一方でも欠けると API 呼び出しは認証エラーになるため、両方を必須フィールドとして扱う。
type Workspace struct {
	Token    string `json:"token"`  // xoxc-...(POST body の token フィールドで送る)
	Cookie   string `json:"cookie"` // xoxd-...(Cookie: d=... で送る。生の復号済み値を保持する)
	URL      string `json:"url"`    // https://<team>.slack.com
	TeamID   string `json:"team_id"`
	TeamName string `json:"team_name"`
	UserID   string `json:"user_id"`
}

type Config struct {
	Default    string               `json:"default,omitempty"`
	Workspaces map[string]Workspace `json:"workspaces"`
}

// Path は workspaces.json の保存先を返す。
// XDG Base Directory 仕様どおり、XDG_CONFIG_HOME が空なら $HOME/.config を既定とする。
// os.UserConfigDir() は macOS で ~/Library/Application Support を返すため使わない。
// これを使うと、環境変数を継承しないプロセス (launchd / cron / GUI 起動) だけが
// 別ディレクトリを見て「設定が無い」と判断する。
func Path() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "slack-cli", "workspaces.json"), nil
}

// Load はファイルが存在しない場合、空の Config を返す(初回起動を正常系として扱う)。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Config{Workspaces: map[string]Workspace{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.Workspaces == nil {
		cfg.Workspaces = map[string]Workspace{}
	}
	return &cfg, nil
}

// Save はブラウザセッショントークンを含むため、ディレクトリ 0700・ファイル 0600 で書き込む。
// 全ワークスペースの資格情報を 1 ファイルに持つため、書き込み途中のクラッシュで
// 既存内容が破損しないよう一時ファイル + rename でアトミックに置き換える。
func (c *Config) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// 既存ディレクトリには MkdirAll の perm が適用されないため明示的に絞る。
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".workspaces-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // rename 成功後は ENOENT で無害
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// PermWarning はファイルの権限が 0600 より緩い場合に警告文を返す。問題なければ空文字。
func PermWarning(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Sprintf("warning: %s has loose permissions %#o; run: chmod 600 %s", path, perm, path)
	}
	return ""
}

// Resolve はワークスペースを選択する。優先順: alias 指定 > default > 唯一のワークスペース。
func (c *Config) Resolve(alias string) (string, Workspace, error) {
	if alias != "" {
		ws, ok := c.Workspaces[alias]
		if !ok {
			return "", Workspace{}, fmt.Errorf("workspace %q not found; run `sl auth list`", alias)
		}
		return alias, ws, nil
	}
	if c.Default != "" {
		ws, ok := c.Workspaces[c.Default]
		if !ok {
			return "", Workspace{}, fmt.Errorf("default workspace %q not found; run `sl auth set-default`", c.Default)
		}
		return c.Default, ws, nil
	}
	if len(c.Workspaces) == 1 {
		for name, ws := range c.Workspaces {
			return name, ws, nil
		}
	}
	if len(c.Workspaces) == 0 {
		return "", Workspace{}, errors.New("no workspaces configured; run `sl auth login` (see `sl auth guide` for how to sign in)")
	}
	return "", Workspace{}, fmt.Errorf("multiple workspaces (%s); pass --workspace or run `sl auth set-default`", joinNames(c.Workspaces))
}

func joinNames(workspaces map[string]Workspace) string {
	names := make([]string, 0, len(workspaces))
	for name := range workspaces {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}
