package curlparse

import "testing"

func TestParseChromeCopyAsCurl(t *testing.T) {
	curl := `curl 'https://myteam.slack.com/api/conversations.history' \
  -H 'authority: myteam.slack.com' \
  -H 'origin: https://app.slack.com' \
  -H 'cookie: b=abc; d=xoxd-AbC%2FdEf%2Bgh%3D; d-s=123; lc=456' \
  --data-raw 'token=xoxc-1111-2222-3333-abcdef&channel=C012AB3CD&limit=28'`

	got, err := Parse(curl)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Token != "xoxc-1111-2222-3333-abcdef" {
		t.Errorf("Token = %q", got.Token)
	}
	// %2F %2B %3D はそれぞれ / + = にデコードされる。
	if got.Cookie != "xoxd-AbC/dEf+gh=" {
		t.Errorf("Cookie = %q", got.Cookie)
	}
	if got.WorkspaceURL != "https://myteam.slack.com" {
		t.Errorf("WorkspaceURL = %q", got.WorkspaceURL)
	}
	if got.WorkspaceName != "myteam" {
		t.Errorf("WorkspaceName = %q", got.WorkspaceName)
	}
}

func TestParseMultipartAndEnterprise(t *testing.T) {
	// multipart form(name="token")と enterprise grid のサブドメインを含む形。
	curl := `curl 'https://acme.enterprise.slack.com/api/search.messages' ` +
		`-b 'd=xoxd-zzz; other=1' ` +
		`--data-raw $'------WebKitFormBoundary\r\nContent-Disposition: form-data; name="token"\r\n\r\nxoxc-99-88-77\r\n------WebKitFormBoundary--'`

	got, err := Parse(curl)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Token != "xoxc-99-88-77" {
		t.Errorf("Token = %q", got.Token)
	}
	if got.Cookie != "xoxd-zzz" {
		t.Errorf("Cookie = %q", got.Cookie)
	}
	if got.WorkspaceURL != "https://acme.enterprise.slack.com" {
		t.Errorf("WorkspaceURL = %q", got.WorkspaceURL)
	}
	// enterprise grid ではサブドメインの先頭ラベルを名前に使う。
	if got.WorkspaceName != "acme" {
		t.Errorf("WorkspaceName = %q", got.WorkspaceName)
	}
}

func TestParseMissing(t *testing.T) {
	cases := map[string]string{
		"no token":  `curl 'https://t.slack.com/api/x' -H 'cookie: d=xoxd-a'`,
		"no cookie": `curl 'https://t.slack.com/api/x' --data-raw 'token=xoxc-a'`,
		"no url":    `curl 'https://example.com/api/x' -H 'cookie: d=xoxd-a' --data-raw 'token=xoxc-a'`,
	}
	for name, curl := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(curl); err == nil {
				t.Fatalf("expected error for %q", name)
			}
		})
	}
}
