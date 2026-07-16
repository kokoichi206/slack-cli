// Package curlparse は Slack の「Copy as cURL」文字列からブラウザセッションの
// 認証情報(xoxc トークン・xoxd クッキー・ワークスペース URL)を抽出する純粋関数を提供する。
//
// トークンは可能な限り出現文脈にアンカーして抽出する(xoxc は body の token フィールド、
// xoxd は Cookie の d 属性)。これにより、別リクエスト由来の値やコメントに紛れた
// トークンを誤って拾う余地を狭める。文脈が取れない場合のみプレフィックス直接一致に
// フォールバックし、ブラウザ差(form-urlencoded / multipart / JSON)を吸収する。
package curlparse

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Result は curl から抽出したブラウザセッション認証情報。
type Result struct {
	WorkspaceName string // サブドメインの先頭ラベル(例: foo)
	WorkspaceURL  string // https://<subdomain>.slack.com
	Token         string // xoxc-...(POST body の token)
	Cookie        string // xoxd-...(d クッキーの値。URL デコード済みの生値)
}

var (
	// xoxc トークンを token フィールドの文脈にアンカーして拾う候補。上から順に試す。
	reTokenForm      = regexp.MustCompile(`token=(xoxc-[A-Za-z0-9-]+)`)             // form-urlencoded / query
	reTokenMultipart = regexp.MustCompile(`name="token"[^x]*?(xoxc-[A-Za-z0-9-]+)`) // multipart form-data
	reTokenJSON      = regexp.MustCompile(`"token"\s*:\s*"(xoxc-[A-Za-z0-9-]+)"`)   // JSON body
	reTokenBare      = regexp.MustCompile(`xoxc-[A-Za-z0-9-]+`)                     // フォールバック
	// xoxd は Cookie の d 属性としてのみ拾う(別名 Cookie や body 中の xoxd- を誤採用しない)。
	// 属性名 d の直前は行頭・空白・引用符・セミコロンのいずれか(d-s= 等の別 Cookie を除外)。
	reCookieD = regexp.MustCompile(`(?:^|[;\s'"])d=(xoxd-[^;'"\s\\]+)`)
	// ワークスペース URL。サブドメイン(enterprise grid では foo.enterprise の形もある)を捕捉する。
	reURL = regexp.MustCompile(`https?://([A-Za-z0-9.-]+)\.slack\.com`)
)

// Parse は curl コマンド文字列から認証情報を抽出する。
// xoxc・xoxd・ワークスペース URL のいずれかが欠けている場合はエラーを返す。
func Parse(curl string) (Result, error) {
	var res Result

	token := findToken(curl)
	if token == "" {
		return Result{}, fmt.Errorf("no xoxc token found in the curl command (expected a request from a logged-in Slack tab)")
	}
	res.Token = token

	m := reCookieD.FindStringSubmatch(curl)
	if m == nil {
		return Result{}, fmt.Errorf("no xoxd cookie (d=xoxd-...) found in the curl command (copy the request as cURL with cookies included)")
	}
	// PathUnescape は '+' を空白へ変換しない。xoxd の値には base64 の '+' が %2B として現れるため、
	// QueryUnescape ではなく PathUnescape を使う。
	cookie, err := url.PathUnescape(m[1])
	if err != nil {
		return Result{}, fmt.Errorf("decode xoxd cookie: %w", err)
	}
	// デコード後に区切り・制御文字が現れる入力(%3B や %0D%0A 等)を拒否する。
	// 送信時は QueryEscape で無害化されるが、不正値を保存・送信しないよう入口で弾く。
	if err := validateCookieValue(cookie); err != nil {
		return Result{}, err
	}
	res.Cookie = cookie

	um := reURL.FindStringSubmatch(curl)
	if um == nil {
		return Result{}, fmt.Errorf("no *.slack.com URL found in the curl command")
	}
	subdomain := um[1]
	res.WorkspaceURL = "https://" + subdomain + ".slack.com"
	res.WorkspaceName = firstLabel(subdomain)

	return res, nil
}

// findToken は token フィールドの文脈を優先し、無ければプレフィックス直接一致にフォールバックする。
func findToken(curl string) string {
	for _, re := range []*regexp.Regexp{reTokenForm, reTokenMultipart, reTokenJSON} {
		if m := re.FindStringSubmatch(curl); m != nil {
			return m[1]
		}
	}
	return reTokenBare.FindString(curl)
}

// validateCookieValue は復号後の xoxd 値に Cookie/ヘッダー区切りや制御文字が無いことを検証する。
func validateCookieValue(v string) error {
	for _, r := range v {
		if r < 0x20 || r == 0x7f || r == ';' || r == ',' || r == ' ' || r == '\t' {
			return fmt.Errorf("xoxd cookie contains an unexpected character; the copied cURL may be malformed")
		}
	}
	return nil
}

// firstLabel はサブドメインの先頭ラベルを返す(foo.enterprise -> foo)。
func firstLabel(subdomain string) string {
	label, _, _ := strings.Cut(subdomain, ".")
	return label
}
