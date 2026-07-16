package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRepoSkillMatchesEmbedded は正本(embed した SKILL.md)とリポジトリ直下の複製が
// 一致することを保証する。ずれたらこのテストが落ちる(同期契約)。
func TestRepoSkillMatchesEmbedded(t *testing.T) {
	repoCopy := filepath.Join("..", "..", ".claude", "skills", "slack-cli", "SKILL.md")
	data, err := os.ReadFile(repoCopy)
	if err != nil {
		t.Fatalf("read repo skill copy: %v", err)
	}
	if string(data) != skillMD {
		t.Errorf("%s differs from embedded SKILL.md; run `sl agent init --scope repo` or copy internal/cli/SKILL.md", repoCopy)
	}
}

func TestAgentInitInstalls(t *testing.T) {
	workDir := t.TempDir()
	stdout, _, err := runCLI(t, okHandler, runOpts{workDir: workDir},
		"agent", "init", "--scope", "repo", "--output", "json")
	if err != nil {
		t.Fatalf("agent init: %v", err)
	}
	path := filepath.Join(workDir, ".claude", "skills", "slack-cli", "SKILL.md")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("skill not written: %v", err)
	}
	if want := "installed"; !strings.Contains(stdout, want) {
		t.Errorf("stdout = %s, want status %q", stdout, want)
	}
}
