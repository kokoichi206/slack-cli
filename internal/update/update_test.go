package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAssetName(t *testing.T) {
	cases := map[string]string{
		"darwin/arm64":  "slack-cli_0.1.0_darwin_arm64.tar.gz",
		"linux/amd64":   "slack-cli_0.1.0_linux_amd64.tar.gz",
		"windows/amd64": "slack-cli_0.1.0_windows_amd64.zip",
	}
	got := map[string]string{
		"darwin/arm64":  AssetName("0.1.0", "darwin", "arm64"),
		"linux/amd64":   AssetName("0.1.0", "linux", "amd64"),
		"windows/amd64": AssetName("0.1.0", "windows", "amd64"),
	}
	for k, want := range cases {
		if got[k] != want {
			t.Errorf("AssetName(%s) = %q, want %q", k, got[k], want)
		}
	}
}

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"1.0.1", "1.0.0", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.1.0", false},
		{"1.0.0", "dev", true}, // 開発ビルドは常に更新対象
	}
	for _, c := range cases {
		got, err := isNewer(c.latest, c.current)
		if err != nil {
			t.Errorf("isNewer(%q,%q): %v", c.latest, c.current, err)
			continue
		}
		if got != c.want {
			t.Errorf("isNewer(%q,%q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestRunDryRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v1.2.0","html_url":"https://example/rel","assets":[{"name":"slack-cli_1.2.0_darwin_arm64.tar.gz","browser_download_url":"https://example/a"}]}`)
	}))
	defer srv.Close()

	res, err := Run(context.Background(), srv.Client(), Options{
		CurrentVersion: "1.0.0",
		ExecutablePath: "/nonexistent/sl",
		GOOS:           "darwin",
		GOARCH:         "arm64",
		DryRun:         true,
		releasesAPI:    srv.URL,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.UpdateAvailable || res.Updated {
		t.Errorf("dry-run result = %+v", res)
	}
	if res.LatestVersion != "1.2.0" || res.AssetName != "slack-cli_1.2.0_darwin_arm64.tar.gz" {
		t.Errorf("result = %+v", res)
	}
}
