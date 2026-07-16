package cli

import (
	"fmt"
	"os/exec"
	"runtime"
)

// clipboard はシステムクリップボードの内容を返す。Deps.Clipboard が注入されていればそれを使う。
func (a *app) clipboard() (string, error) {
	if a.deps.Clipboard != nil {
		return a.deps.Clipboard()
	}
	return readClipboard()
}

// readClipboard は OS 標準のクリップボードコマンドで内容を読む。
// macOS は pbpaste、Linux は wl-paste / xclip / xsel のうち見つかったものを使う。
func readClipboard() (string, error) {
	var candidates [][]string
	switch runtime.GOOS {
	case "darwin":
		candidates = [][]string{{"pbpaste"}}
	case "linux":
		candidates = [][]string{
			{"wl-paste", "--no-newline"},
			{"xclip", "-selection", "clipboard", "-o"},
			{"xsel", "--clipboard", "--output"},
		}
	default:
		return "", fmt.Errorf("reading the clipboard is not supported on %s; pipe the cURL via stdin instead", runtime.GOOS)
	}

	var lastErr error
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err != nil {
			lastErr = err
			continue
		}
		out, err := exec.Command(c[0], c[1:]...).Output()
		if err != nil {
			lastErr = err
			continue
		}
		return string(out), nil
	}
	if lastErr != nil {
		return "", fmt.Errorf("no working clipboard tool found (%v); pipe the cURL via stdin instead", lastErr)
	}
	return "", fmt.Errorf("no clipboard tool available; pipe the cURL via stdin instead")
}
