// Package curlparse は Slack の「Copy as cURL」文字列からブラウザセッションの
// 認証情報(xoxc トークン・xoxd クッキー・ワークスペース URL)を抽出する純粋関数を提供する。
//
// 抽出は Slack 固有のプレフィックス(xoxc- / xoxd-)を直接探す方式で、
// シェルコマンドを完全にトークン化しない。ブラウザや OS による引用符・改行継続の
// 差異に左右されず、body が form-urlencoded / multipart / JSON のいずれでも同じく機能する。
package curlparse

import (
	"fmt"
	"net/url"
	"regexp"
)

// Result は curl から抽出したブラウザセッション認証情報。
type Result struct {
	WorkspaceName string // サブドメインの先頭ラベル(例: foo)
	WorkspaceURL  string // https://<subdomain>.slack.com
	Token         string // xoxc-...(POST body の token)
	Cookie        string // xoxd-...(d クッキーの値。URL デコード済みの生値)
}

var (
	// xoxc トークンは英数字とハイフンのみ。区切り文字(&, 引用符, 空白)で自然に終端する。
	reToken = regexp.MustCompile(`xoxc-[A-Za-z0-9-]+`)
	// xoxd クッキーの値は Cookie ヘッダー内で URL エンコードされて現れる。
	// 値はセミコロン・引用符・空白・バックスラッシュのいずれかで終端する。
	reCookie = regexp.MustCompile(`xoxd-[^;'"\s\\]+`)
	// ワークスペース URL。サブドメイン(enterprise grid では foo.enterprise の形もある)を捕捉する。
	reURL = regexp.MustCompile(`https?://([A-Za-z0-9.-]+)\.slack\.com`)
)

// Parse は curl コマンド文字列から認証情報を抽出する。
// xoxc・xoxd・ワークスペース URL のいずれかが欠けている場合はエラーを返す。
func Parse(curl string) (Result, error) {
	var res Result

	token := reToken.FindString(curl)
	if token == "" {
		return Result{}, fmt.Errorf("no xoxc token found in the curl command (expected a request from a logged-in Slack tab)")
	}
	res.Token = token

	rawCookie := reCookie.FindString(curl)
	if rawCookie == "" {
		return Result{}, fmt.Errorf("no xoxd cookie found in the curl command (copy the request as cURL with cookies included)")
	}
	// PathUnescape は '+' を空白へ変換しない。xoxd の値には base64 の '+' が %2B として現れるため、
	// QueryUnescape ではなく PathUnescape を使う。
	cookie, err := url.PathUnescape(rawCookie)
	if err != nil {
		return Result{}, fmt.Errorf("decode xoxd cookie: %w", err)
	}
	res.Cookie = cookie

	m := reURL.FindStringSubmatch(curl)
	if m == nil {
		return Result{}, fmt.Errorf("no *.slack.com URL found in the curl command")
	}
	subdomain := m[1]
	res.WorkspaceURL = "https://" + subdomain + ".slack.com"
	res.WorkspaceName = firstLabel(subdomain)

	return res, nil
}

// firstLabel はサブドメインの先頭ラベルを返す(foo.enterprise -> foo)。
func firstLabel(subdomain string) string {
	for i := 0; i < len(subdomain); i++ {
		if subdomain[i] == '.' {
			return subdomain[:i]
		}
	}
	return subdomain
}
