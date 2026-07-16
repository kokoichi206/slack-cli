package slack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBrowserAuthRequestShape(t *testing.T) {
	var gotToken, gotCookie, gotOrigin, gotContentType, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotToken = r.Form.Get("token")
		gotCookie = r.Header.Get("Cookie")
		gotOrigin = r.Header.Get("Origin")
		gotContentType = r.Header.Get("Content-Type")
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"ok":true,"url":"https://t.slack.com/","team":"T","user":"u","team_id":"T1","user_id":"U1"}`))
	}))
	defer srv.Close()

	// クッキーの生値には / + = が含まれ、送信時に URL エンコードされることを検証する。
	c := New(srv.URL, "xoxc-abc", "xoxd-a/b+c=")
	auth, err := c.AuthTest(context.Background())
	if err != nil {
		t.Fatalf("AuthTest: %v", err)
	}
	if auth.TeamID != "T1" || auth.UserID != "U1" {
		t.Errorf("auth = %+v", auth)
	}
	if gotPath != "/api/auth.test" {
		t.Errorf("path = %q", gotPath)
	}
	if gotToken != "xoxc-abc" {
		t.Errorf("token form field = %q", gotToken)
	}
	if gotCookie != "d=xoxd-a%2Fb%2Bc%3D" {
		t.Errorf("cookie header = %q", gotCookie)
	}
	if gotOrigin != originHeader {
		t.Errorf("origin = %q", gotOrigin)
	}
	if gotContentType != "application/x-www-form-urlencoded" {
		t.Errorf("content-type = %q", gotContentType)
	}
}

func TestOkFalseIsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "xoxc", "xoxd")
	_, err := c.ConversationsInfo(context.Background(), "C1")
	if err == nil {
		t.Fatal("expected error")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("want *APIError, got %T", err)
	}
	if apiErr.Err != "channel_not_found" {
		t.Errorf("apiErr.Err = %q", apiErr.Err)
	}
}

func TestRateLimitRetryOnce(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"channel":{"id":"C1","name":"general"}}`))
	}))
	defer srv.Close()

	var slept time.Duration
	c := New(srv.URL, "xoxc", "xoxd", WithSleep(func(d time.Duration) { slept += d }))
	ch, err := c.ConversationsInfo(context.Background(), "C1")
	if err != nil {
		t.Fatalf("ConversationsInfo: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (one retry)", calls)
	}
	if slept != time.Second {
		t.Errorf("slept = %v, want 1s (Retry-After)", slept)
	}
	if ch.Name != "general" {
		t.Errorf("channel = %+v", ch)
	}
}

func TestHistoryPaginationCursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("cursor") == "" {
			_, _ = w.Write([]byte(`{"ok":true,"messages":[{"ts":"1.1","text":"a"}],"response_metadata":{"next_cursor":"CUR2"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"messages":[{"ts":"2.2","text":"b"}],"response_metadata":{"next_cursor":""}}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "xoxc", "xoxd")
	msgs, next, err := c.ConversationsHistory(context.Background(), HistoryParams{Channel: "C1"})
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Text != "a" {
		t.Errorf("page1 = %+v", msgs)
	}
	if next != "CUR2" {
		t.Errorf("next = %q", next)
	}
}

func TestEmptyListsAreNonNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "xoxc", "xoxd")
	channels, _, err := c.ConversationsList(context.Background(), ConversationsParams{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if channels == nil {
		t.Error("channels should be [] not nil")
	}
}
