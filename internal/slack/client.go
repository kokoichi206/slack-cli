// Package slack は Slack のブラウザセッション認証(xoxc トークン + xoxd クッキー)で
// 内部 Web API を呼び出すコントラクト層。CLI の関心事(整形・引数解釈)は持たない。
//
// この方式は Slack 公式 SDK の Bearer 認証とは別系統で、次の契約に従う:
//   - 送信先はワークスペースのサブドメイン配下 {url}/api/{method}
//   - xoxc トークンは POST body の form フィールド token として送る
//   - xoxd クッキーは Cookie: d=<url-encoded> として送る
//   - Origin: https://app.slack.com を付ける
//   - HTTP 200 でも body の "ok":false でエラーを表すため、ステータスと ok の両方を見る
package slack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// maxRetryWait は 429 自動リトライで待つ時間の上限。
// Retry-After がこれを超える場合はリトライせずエラーで返し、呼び出し元を長時間ブロックしない。
const maxRetryWait = 30 * time.Second

const originHeader = "https://app.slack.com"

// maxResponseBytes はレスポンス本文の読み取り上限。Slack/プロキシからの
// 異常に大きな応答でメモリを食い潰さないための安全弁(正常な応答には十分な余裕)。
const maxResponseBytes = 32 << 20

type Client struct {
	baseURL string // https://<team>.slack.com
	token   string // xoxc-...
	cookie  string // xoxd-...(URL デコード済みの生値)
	hc      *http.Client
	sleep   func(time.Duration)
}

type Option func(*Client)

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.hc = hc }
}

// WithSleep は 429 リトライ時の待機をテストで差し替えるための注入点。
func WithSleep(sleep func(time.Duration)) Option {
	return func(c *Client) { c.sleep = sleep }
}

// New はワークスペース URL・xoxc トークン・xoxd クッキー(生値)からクライアントを作る。
func New(baseURL, token, cookie string, opts ...Option) *Client {
	c := &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		cookie:  cookie,
		hc:      &http.Client{Timeout: 30 * time.Second},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// APIError は Slack が body で返すエラー("ok":false)。Err は Slack の error コード文字列そのまま。
type APIError struct {
	Method   string
	Err      string
	Messages []string // response_metadata.messages(あれば)
}

func (e *APIError) Error() string {
	if len(e.Messages) == 0 {
		return fmt.Sprintf("slack api %s: %s", e.Method, e.Err)
	}
	return fmt.Sprintf("slack api %s: %s (%s)", e.Method, e.Err, strings.Join(e.Messages, "; "))
}

// apiStatus は全レスポンス共通のエンベロープ。out へのデコードと別に ok を検査するために使う。
type apiStatus struct {
	Ok               bool   `json:"ok"`
	Error            string `json:"error"`
	ResponseMetadata struct {
		Messages   []string `json:"messages"`
		NextCursor string   `json:"next_cursor"`
	} `json:"response_metadata"`
}

// sleepUntil は context キャンセルで中断できる待機。
func (c *Client) sleepUntil(ctx context.Context, d time.Duration) error {
	if c.sleep != nil { // テスト注入時も ctx キャンセルの伝播は保証する
		c.sleep(d)
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// do は method(例: conversations.history)を form 付きで POST し、out へデコードする。
// 429 の場合のみ Retry-After まで待って 1 回だけ再試行する。
func (c *Client) do(ctx context.Context, method string, form url.Values, out any) error {
	for attempt := 0; ; attempt++ {
		retryable, err := c.doOnce(ctx, method, form, out)
		if err == nil {
			return nil
		}
		if !retryable || attempt >= 1 {
			return err
		}
	}
}

func (c *Client) doOnce(ctx context.Context, method string, form url.Values, out any) (retryable bool, err error) {
	if form == nil {
		form = url.Values{}
	}
	form.Set("token", c.token)

	u := c.baseURL + "/api/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", originHeader)
	req.Header.Set("Cookie", "d="+url.QueryEscape(c.cookie))

	resp, err := c.hc.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests {
		wait, ok := retryAfter(resp.Header.Get("Retry-After"))
		// 待機の前に本文を読み捨てて接続を解放する(最大 maxRetryWait 秒保持しないため)。
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if ok && wait <= maxRetryWait {
			if err := c.sleepUntil(ctx, wait); err != nil {
				return false, err
			}
			return true, &APIError{Method: method, Err: "rate_limited"}
		}
		return false, &APIError{Method: method, Err: "rate_limited"}
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return false, fmt.Errorf("slack api %s: HTTP %d: %s", method, resp.StatusCode, strings.TrimSpace(string(body)))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return false, err
	}

	var status apiStatus
	if err := json.Unmarshal(body, &status); err != nil {
		return false, fmt.Errorf("slack api %s: decode response: %w", method, err)
	}
	if !status.Ok {
		return false, &APIError{Method: method, Err: status.Error, Messages: status.ResponseMetadata.Messages}
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return false, fmt.Errorf("slack api %s: decode response: %w", method, err)
		}
	}
	return false, nil
}

// retryAfter は Retry-After ヘッダー(秒)から待ち時間を計算する。欠落・不正なら ok=false。
func retryAfter(header string) (wait time.Duration, ok bool) {
	if header == "" {
		return 0, false
	}
	secs, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || secs < 0 {
		return 0, false
	}
	return time.Duration(secs) * time.Second, true
}
