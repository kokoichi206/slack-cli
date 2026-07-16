# slack-cli 設計メモ

## 目的

Slack をコマンドラインとエージェントから操作する。ボットではなく、ユーザーが
ブラウザでサインイン中のセッション(xoxc トークン + xoxd クッキー)をそのまま使い、
すべての操作を本人として行う。

## レイヤ構成

- `cmd/sl` — エントリポイント。実 I/O を Deps に詰めて `cli.New` を呼ぶだけ。
- `internal/cli` — cobra の薄い層。入出力整形と引数検証のみ。API 呼び出しは持たない。
- `internal/slack` — API コントラクト層。ブラウザセッション方式の HTTP 呼び出しと型定義。
- `internal/curlparse` — "Copy as cURL" から xoxc / xoxd / URL を抽出する純粋関数。
- `internal/config` — workspaces.json(認証情報)と .config/slack-cli.json(チャンネルエイリアス)。
- `internal/output` — json / table / text の整形と制御文字サニタイズ。
- `internal/update` `internal/releaseguard` `internal/version` — 配布とリリース。

## 認証方式(ブラウザセッション)

公式 SDK の Bearer 認証とは別系統。契約は次の通り:

- 送信先: `{workspace_url}/api/{method}`(ワークスペースのサブドメイン宛て)
- xoxc トークン: POST body の form フィールド `token`
- xoxd クッキー: `Cookie: d=<url-encoded>`(保存は復号済みの生値、送信時に再エンコード)
- `Origin: https://app.slack.com` を付与
- レスポンスは HTTP 200 でも body の `"ok":false` でエラーを表す。ステータスと ok の両方を見る
- レート制限は HTTP 429 + `Retry-After`(秒)。上限内なら 1 回だけ待って再試行する

セッションはサインアウト・期限切れで無効になる。auth.test 失敗時はユーザーに再取得を促す。

## 設計判断

- 認証はブラウザセッションのみに絞った(bot/user トークンは非対応)。個人利用で
  未読・検索・下書き等まで全機能を使える利点を優先し、実装と検証の面を単純化するため。
- v1 の機能範囲はコア(auth / channels / messages read・send・reply・react)+ search + self-update。
  canvas / saved / 未読カウントは内部 API 依存が大きく、次段階に回す。
- チャンネル指定は Slack ID かプロジェクトエイリアスのみ受け付ける(`#name` の
  API 解決はしない)。resolve を API 非依存の純粋処理に保つため。

## テスト方針

- 実 Slack API は叩かない。`httptest` のモックサーバーで全層を E2E 検証する。
- curlparse は Chrome / enterprise grid / エンコード解除を実データ形式で検証する。
- SKILL.md は正本(embed)とリポジトリ複製の一致をテストで強制する。
