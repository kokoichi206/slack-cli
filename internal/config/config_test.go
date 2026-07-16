package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspaces.json")
	cfg := &Config{
		Default: "work",
		Workspaces: map[string]Workspace{
			"work": {Token: "xoxc-1", Cookie: "xoxd-1", URL: "https://w.slack.com", TeamID: "T1", TeamName: "Work", UserID: "U1"},
		},
	}
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("perm = %#o, want 0600", perm)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Default != "work" || got.Workspaces["work"].Token != "xoxc-1" {
		t.Errorf("round trip = %+v", got)
	}
}

func TestLoadMissingIsEmpty(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Workspaces) != 0 {
		t.Errorf("want empty, got %+v", got)
	}
}

func TestResolve(t *testing.T) {
	cfg := &Config{Workspaces: map[string]Workspace{
		"a": {Token: "ta"},
		"b": {Token: "tb"},
	}}

	if _, _, err := cfg.Resolve(""); err == nil {
		t.Error("multiple workspaces without default should error")
	}
	cfg.Default = "b"
	if name, ws, err := cfg.Resolve(""); err != nil || name != "b" || ws.Token != "tb" {
		t.Errorf("default resolve: name=%q ws=%+v err=%v", name, ws, err)
	}
	if name, _, err := cfg.Resolve("a"); err != nil || name != "a" {
		t.Errorf("explicit resolve: name=%q err=%v", name, err)
	}
	if _, _, err := cfg.Resolve("missing"); err == nil {
		t.Error("missing alias should error")
	}

	single := &Config{Workspaces: map[string]Workspace{"only": {Token: "t"}}}
	if name, _, err := single.Resolve(""); err != nil || name != "only" {
		t.Errorf("single resolve: name=%q err=%v", name, err)
	}

	empty := &Config{Workspaces: map[string]Workspace{}}
	if _, _, err := empty.Resolve(""); err == nil {
		t.Error("no workspaces should error")
	}
}

func TestFindProject(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(filepath.Join(root, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".config", ProjectConfigName), []byte(`{"channels":{"general":"C1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	proj, err := FindProject(nested, filepath.Dir(root))
	if err != nil {
		t.Fatalf("FindProject: %v", err)
	}
	if proj == nil || proj.Channels["general"] != "C1" {
		t.Fatalf("proj = %+v", proj)
	}

	// stopDir に到達したら打ち切る。
	none, err := FindProject(nested, root)
	if err != nil {
		t.Fatalf("FindProject stop: %v", err)
	}
	if none != nil {
		t.Errorf("expected nil when stopped at root, got %+v", none)
	}
}
