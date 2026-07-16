// Command releaseguard はリリースタグの不変条件をローカルと CI で検証する。
// 使い方: go run ./tools/releaseguard --tag vX.Y.Z --base origin/main
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/kokoichi206/slack-cli/internal/releaseguard"
)

func main() {
	tag := flag.String("tag", "", "release tag to validate (vMAJOR.MINOR.PATCH)")
	base := flag.String("base", "origin/main", "base ref the tag must point at")
	flag.Parse()

	if *tag == "" {
		fmt.Fprintln(os.Stderr, "error: --tag is required")
		os.Exit(2)
	}

	if err := run(*tag, *base); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("ok: %s points at %s and is monotonically newer\n", *tag, *base)
}

func run(tag, base string) error {
	tagCommit, err := revParse(tag + "^{commit}")
	if err != nil {
		return fmt.Errorf("resolve tag commit: %w", err)
	}
	baseCommit, err := revParse(base + "^{commit}")
	if err != nil {
		return fmt.Errorf("resolve base commit: %w", err)
	}
	existing, err := listTags()
	if err != nil {
		return fmt.Errorf("list tags: %w", err)
	}
	return releaseguard.Validate(tag, tagCommit, baseCommit, existing)
}

func revParse(ref string) (string, error) {
	out, err := exec.Command("git", "rev-parse", ref).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func listTags() ([]string, error) {
	out, err := exec.Command("git", "tag", "--list", "v*").Output()
	if err != nil {
		return nil, err
	}
	var tags []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			tags = append(tags, line)
		}
	}
	return tags, nil
}
