package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// tokenGuideFull は sl auth guide の出力。
// ブラウザセッション(xoxc + xoxd)を curl 経由で取り込む手順を示す。
const tokenGuideFull = `# Slack ワークスペースの登録(ブラウザセッション認証)

sl はボットではなく、あなたがブラウザでサインイン中のセッション(xoxc トークンと
d クッキーの xoxd 値)を使って Slack を操作します。読み書きはすべてあなた自身として行われます。

## 1. リクエストを "Copy as cURL" する

1. ブラウザで対象の Slack ワークスペースを開く(https://app.slack.com/... にログイン済みの状態)
2. デベロッパーツールを開く(macOS: Cmd+Option+I / Windows: F12)
3. Network タブを選び、フィルタに "api" と入力する
4. Slack 上で任意の操作(チャンネルを開く等)をして /api/... のリクエストを 1 つ発生させる
5. そのリクエストを右クリック → Copy → "Copy as cURL"(Chrome は "Copy as cURL (bash)")

コピーした curl には token=xoxc-... と Cookie: d=xoxd-... が含まれます。

## 2. sl に取り込む

クリップボードから直接読み込む場合:

    sl auth login --from-clipboard --name work

パイプで渡す場合(macOS):

    pbpaste | sl auth login --name work

--name は好きなエイリアスです(省略時はワークスペースのサブドメイン名)。
取り込み時に auth.test で疎通確認され、成功するとチーム名とユーザーが表示されます。

## 3. 確認と切り替え

    sl auth status                 # いまのワークスペースで auth.test を叩いて確認
    sl auth list                   # 登録済みワークスペース一覧(* がデフォルト)
    sl auth set-default work        # デフォルトを切り替え
    sl channels list --workspace sub  # コマンド単位で切り替え

## 保存場所とセキュリティ

- 保存先: ~/.config/slack-cli/workspaces.json(XDG_CONFIG_HOME があればそちら、
  なければ OS 標準の設定ディレクトリ)。パーミッション 0600 で保存されます
- xoxc トークンと xoxd クッキーはあなたのセッションそのものです。第三者に共有しないでください
- セッションはサインアウトや期限切れで無効になります。auth.test が失敗したら再取得してください
`

func (a *app) authGuideCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "guide",
		Short: "Show step-by-step instructions to register a workspace from a copied cURL",
		Args:  exactArgs(0, "sl auth guide"),
		RunE: func(_ *cobra.Command, _ []string) error {
			fmt.Fprint(a.deps.Stdout, tokenGuideFull)
			return nil
		},
	}
}
