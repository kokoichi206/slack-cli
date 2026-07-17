# slack-cli

[English](README.md) | 日本語

`sl` は人間と AI エージェントの双方のために作られた [Slack](https://slack.com/) の CLI です。

ブラウザでサインイン中のセッション(`xoxc` トークンと `xoxd` クッキー)を使うため、読み書きはすべて**あなた自身として**行われます。ボットアカウントもアプリのインストールも管理者承認も不要です。AI エージェントに渡せば、あなたの代わりにチャンネルを読み、スレッドに返信し、検索できます。

- チャンネル・スレッドの読み取り、メッセージ投稿・返信・リアクション
- Slack の検索演算子を使ったワークスペース全文検索
- ブラウザで "Copy as cURL" したリクエストを貼り付けてワークスペースを登録
- 複数ワークスペースを `--workspace` で切り替え
- すべてのコマンドが JSON を話す(`--output json`、パイプ時は既定)— スクリプトや AI エージェントに最適
- シングルバイナリ(Go)。他に入れるものはなし

## インストール

### macOS / Linux

```sh
curl -fsSL https://raw.githubusercontent.com/kokoichi206/slack-cli/main/scripts/install.sh | sh
sl --version
```

バイナリは `~/.local/bin` に入ります。別の場所に入れるには `SL_INSTALL_DIR` を指定します:

```sh
curl -fsSL https://raw.githubusercontent.com/kokoichi206/slack-cli/main/scripts/install.sh | SL_INSTALL_DIR=/usr/local/bin sh
```

### 手動ダウンロード

[Releases](https://github.com/kokoichi206/slack-cli/releases) からアーカイブを取得し、`sl` を `PATH` の通った場所に置きます。Windows では zip から `sl.exe` を展開して `PATH` に追加してください。

### ソースから

```sh
go install github.com/kokoichi206/slack-cli/cmd/sl@latest
```

### アップデート

```sh
sl update            # 実行中のバイナリを最新リリースに置き換える
sl update --dry-run  # 新しいリリースがあるか確認だけする
```

インストーラの再実行でも更新できます。

## 使い始める

`sl` はボットトークンではなくブラウザセッションで認証します。ログイン中の Slack タブでデベロッパーツールの Network を開き、任意の `/api/...` リクエストを右クリックして "Copy as cURL" を選び、取り込みます:

```sh
sl auth guide                          # 取得手順を順を追って表示
pbpaste | sl auth login --name work    # または: sl auth login --from-clipboard --name work
sl auth status                         # 誰として認証されているか確認
```

`xoxc` トークンと `xoxd` クッキーが cURL から抽出され、`auth.test` で検証された後、`~/.config/slack-cli/workspaces.json` にパーミッション `0600` で保存されます。

## 使い方

```sh
sl channels list --filter "proj"                    # チャンネルを探す
sl messages read <channel> --limit 20               # 最近のメッセージを読む
sl messages read <channel> --thread <ts>            # スレッドを読む
sl messages send <channel> "hello"                  # 自分として投稿
sl messages reply <channel> <thread_ts> "will do"   # スレッドに返信
sl messages reaction add <channel> <ts> thumbsup    # リアクションを付ける(外すのは reaction remove)
sl search "deploy failed" --in general --from @alice
```

channel には Slack ID(`C...`/`D...`/`G...`)かリポジトリのエイリアスを指定できます。全コマンドは `sl --help` を参照してください。

## リポジトリごとのチャンネルエイリアス

リポジトリに `.config/slack-cli.json` を置くと、channel を受け取るあらゆる箇所でエイリアスが使えます。ID と名前しか含まないため、コミットしてチームで共有できます。

```json
{ "channels": { "general": "C0123ABCD", "alerts": "C0456EFGH" } }
```

```sh
sl messages send general "hello"
sl channels aliases
```

## AI エージェント向け

```sh
sl agent init                # Claude Code skill を ./.claude/skills/ にインストール
sl agent init --scope user   # または全プロジェクト向けに ~/.claude/skills/ へ
sl docs                      # エージェントがその場で読める自己完結リファレンス
```

コマンド連鎖用の ID を含む安定した JSON スキーマ、意味のある終了コード(0/1/2)、非対話時の破壊的コマンドへの `--yes` ガードを備えています。

## 認証についての注意

`sl` は Slack 公式のボット/アプリトークンではなく、あなたのブラウザセッションを使います。これはブラウザが普段行っていることと同じですが、セッションはサインアウトや一定時間で期限切れになります。認証エラーで失敗したら、`sl auth guide` で新しい cURL を取り込み直してください。`workspaces.json` は有効なセッション資格情報を保持するため、他人に共有しないでください。

## ライセンス

[MIT](./LICENSE)
