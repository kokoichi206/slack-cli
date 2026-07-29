package slack

import (
	"encoding/json"
	"testing"
)

// decodeMessage は Slack API のレスポンス片をそのまま Message へ流し込む。
func decodeMessage(t *testing.T, raw string) Message {
	t.Helper()
	var m Message
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return m
}

func TestDisplayTextPrefersText(t *testing.T) {
	m := decodeMessage(t, `{"text":"hello","attachments":[{"text":"card body"}]}`)
	if got := m.DisplayText(); got != "hello" {
		t.Errorf("DisplayText() = %q, want %q", got, "hello")
	}
}

func TestDisplayTextFromAttachments(t *testing.T) {
	// incoming webhook のカード: text は空で、本文は attachments 側にある。
	m := decodeMessage(t, `{
		"text": "",
		"attachments": [{
			"color": "#ff0000",
			"pretext": "*ECS task stopped*",
			"title": "family:mincare-prod-task",
			"text": "Essential container in task exited",
			"fields": [
				{"title": "Stop Code", "value": "EssentialContainerExited", "short": true},
				{"title": "Exit Code", "value": "api=1", "short": true}
			],
			"footer": "Amazon ECS (task state change)"
		}]
	}`)

	want := "*ECS task stopped*\nfamily:mincare-prod-task\nEssential container in task exited\n" +
		"Stop Code: EssentialContainerExited\nExit Code: api=1\nAmazon ECS (task state change)"
	if got := m.DisplayText(); got != want {
		t.Errorf("DisplayText() = %q, want %q", got, want)
	}
}

func TestDisplayTextUsesFallbackOnlyWhenNoOtherParts(t *testing.T) {
	withParts := decodeMessage(t, `{"text":"","attachments":[{"fallback":"summary","title":"real title"}]}`)
	if got := withParts.DisplayText(); got != "real title" {
		t.Errorf("fallback should not duplicate parts: got %q", got)
	}

	fallbackOnly := decodeMessage(t, `{"text":"","attachments":[{"fallback":"summary"}]}`)
	if got := fallbackOnly.DisplayText(); got != "summary" {
		t.Errorf("DisplayText() = %q, want %q", got, "summary")
	}
}

func TestDisplayTextFromBlocks(t *testing.T) {
	m := decodeMessage(t, `{
		"text": "",
		"blocks": [
			{"type": "header", "text": {"type": "plain_text", "text": "Deploy finished"}},
			{"type": "section", "fields": [
				{"type": "mrkdwn", "text": "*env*\nprod"},
				{"type": "mrkdwn", "text": "*status*\nsuccess"}
			]},
			{"type": "divider"},
			{"type": "context", "elements": [{"type": "mrkdwn", "text": "by github"}]}
		]
	}`)

	want := "Deploy finished\n*env*\nprod\n*status*\nsuccess\nby github"
	if got := m.DisplayText(); got != want {
		t.Errorf("DisplayText() = %q, want %q", got, want)
	}
}

// rich_text の要素は 1 文の断片なので、改行で割らずに連結する。
func TestDisplayTextJoinsRichTextInline(t *testing.T) {
	m := decodeMessage(t, `{
		"text": "",
		"blocks": [{"type": "rich_text", "elements": [
			{"type": "rich_text_section", "elements": [
				{"type": "text", "text": "see "},
				{"type": "link", "url": "https://example.com", "text": "this page"},
				{"type": "text", "text": " please"}
			]}
		]}]
	}`)

	want := "see this page please"
	if got := m.DisplayText(); got != want {
		t.Errorf("DisplayText() = %q, want %q", got, want)
	}
}

// element.text は文字列 (rich_text) にもオブジェクト (button) にもなる。
func TestBlockElementTextValueAcceptsBothShapes(t *testing.T) {
	m := decodeMessage(t, `{
		"text": "",
		"blocks": [{"type": "actions", "elements": [
			{"type": "button", "text": {"type": "plain_text", "text": "Approve"}}
		]}]
	}`)

	if got := m.DisplayText(); got != "Approve" {
		t.Errorf("DisplayText() = %q, want %q", got, "Approve")
	}
}

func TestDisplayTextEmptyWhenNothingToShow(t *testing.T) {
	m := decodeMessage(t, `{"text":"","blocks":[{"type":"divider"}]}`)
	if got := m.DisplayText(); got != "" {
		t.Errorf("DisplayText() = %q, want empty", got)
	}
}

func TestSearchMatchDisplayTextFromAttachments(t *testing.T) {
	var match SearchMatch
	raw := `{"text":"","attachments":[{"title":"alarm","text":"threshold crossed"}]}`
	if err := json.Unmarshal([]byte(raw), &match); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := match.DisplayText(); got != "alarm\nthreshold crossed" {
		t.Errorf("DisplayText() = %q", got)
	}
}
