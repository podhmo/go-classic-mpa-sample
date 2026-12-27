# 作業記録 (worklog)

- ビルドした `minigo` のコミットハッシュ: `b8e03ef37332eab17409bcb5ecfdaba0314d6835`
- `minigo version`: `minigo version v0.0.0-20261227101009-b8e03ef37332eab17409bcb5ecfdaba0314d6835 (go1.27.0 linux/amd64)`
- `go-classic-mpa-sample` 開始コミット: `dc1d1106e4c5b3022dd2c271b0f8b38de057432b`（新規ブランチ `task/minigo-eval`）
- 実行エージェント: 単一エージェント（サブエージェント不使用）
- 制約遵守メモ: `minigo` は `--depth=1` で clone し、`docs/`・`TODO.md`・`TODO-archive.md`・コミット履歴・issue・PR は未閲覧。`go-classic-mpa-sample` も `git clone --no-checkout` から指定コミットのみ checkout し、新しいコミット・他ブランチ・issue・PR は未閲覧。`AGENTS.md` によるドキュメント・TODO 更新はスキップ。

---

## 準備（2026-12-27T10:11:27Z 〜 2026-12-27T10:12:51Z）

1. `gh auth status && go env GOPATH GOBIN GOTOOLCHAIN`
   - 知りたかったこと: GitHub 認証状態、`/go/bin` の有無、`GOTOOLCHAIN` 設定。
   - 分かったこと: `podhmo` でログイン済み、`GOPATH=/go`（PATH 通過済み）、`GOTOOLCHAIN=auto`、初期 Go は 1.24.3。
   - 次: 両リポジトリを clone。
2. `git clone --depth=1 https://github.com/podhmo/minigo` / `git clone --no-checkout https://github.com/podhmo/go-classic-mpa-sample` + `checkout -b task/minigo-eval dc1d1106e4c5b3022dd2c271b0f8b38de057432b`
   - 知りたかったこと: 最新の `minigo` main と指定コミットの `go-classic-mpa-sample` を用意し、`minigo` のハッシュを得る。
   - 分かったこと: `minigo` は `b8e03ef37332eab17409bcb5ecfdaba0314d6835`。
   - 次: `minigo` をビルドし、`skills/minigo-agent-guide/SKILL.md` を読む。
3. `go build -o /go/bin/minigo ./cmd/minigo && which minigo && minigo help`
   - 知りたかったこと: `minigo` のビルドと CLI の概要。
   - 分かったこと: `go1.27.0` が自動ダウンロードされてビルド成功。`minigo inspect` サブコマンド群がある。
   - 次: `minigo help inspect` で詳細確認。
4. `minigo version; minigo help inspect`
   - 知りたかったこと: `inspect` のオプションと制限（build tags、ネストモジュール、`--json`、`--in` など）。
   - 分かったこと: `--also-tags`、`--limit 0`、`--json`、`--in`、`undecided` や `notes` の仕様が明確だった。
   - 次: 課題1へ。

---

## 課題1: 変更の影響調査（2026-12-27T10:12:51Z 〜 2026-12-27T10:14:51Z）

1. `minigo inspect symbols SetIssueStatus` / `minigo inspect refs --limit 0 ./internal/store.Store.SetIssueStatus` / `minigo inspect def ./internal/store.Store.SetIssueStatus`
   - 知りたかったこと: `SetIssueStatus` の全宣言・呼び出し・実装内容。
   - 分かったこと: 直接参照 12 件、インターフェース経由 6 件、同シグネチャの他メソッド 7 件が一度に列挙された。stderr の note で `story` / `e2e` タグ付き 4 ファイルとネストモジュール 2 つが未読と判明。
   - 次: `--also-tags e2e --also-tags story` を付けて全関連メソッドに `refs` と `symbols` を再実行。
2. `minigo inspect symbols --limit 0 --also-tags e2e --also-tags story SetIssueStatus` および各関連メソッドの `minigo inspect refs --limit 0 --also-tags e2e --also-tags story ...`
   - 知りたかったこと: ビルドタグ付きファイルや同シグネチャのインターフェース・フェイクも含めた全出現箇所。
   - 分かったこと: 初回で見落としていた `internal/web/story_pages.go:1109` (`web.storyStore.SetIssueStatus`) が見つかった。
   - 次: 各インターフェースの実装型を確認するため `impl` を実行。
3. `minigo inspect impl --limit 0 --also-tags e2e --also-tags story ./internal/api.issueStore ./internal/cli.issueBackend ./internal/storetest.IssueStore ./internal/web.issueStore ./internal/web.unscopedWorkspaceStore`
   - 知りたかったこと: `*store.ScopedStore` や `*store.Store` が満たすインターフェースの実装型全量。
   - 分かったこと: `cli.issueBackend` を `*store.ScopedStore` と `*client.Client` の両方が実装していることが判明。
   - 次: `def` で `cli.issueBackend` / `issueStateChange` / `client.Client.SetIssueStatus` / `api.handler.setIssueStatus` / `web.handler.setStatus` を確認。
4. **切り替え（`rg` → キャンセル → `git grep`）**: `rg -n -i 'SetIssueStatus'` を漏れ確認のために実行したがバックグラウンドに移って応答しなかったためキャンセルし、`git grep -n -i 'SetIssueStatus' -- '*.go'` に切り替えた。
   - 知りたかったこと: `minigo` の対象外（ネストモジュール `cmd/storybook`, `tools/todo-gc`、コメント、ローカル型）も含めた漏れ確認。
   - 分かったこと: `minigo` の結果と完全一致（`cmd/storybook` と `tools/todo-gc` は 0 件）。コメントは `internal/store/moderation.go:4,8` のみ。
5. `minigo inspect refs --limit 0 ./internal/cli.newBackendSet` と `minigo inspect def --also-tags story ./internal/web.storyStore.SetIssueStatus`
   - 失敗/遠回り: `def` は `--also-tags` を受け付けずエラー（`--tags` を使う仕様）。`--also-tags` は `symbols`/`refs`/`impl` 専用であることをここで再認識。
   - 分かったこと: `newBackendSet` は `internal/cli/cli.go:214` (`scoped`) と `internal/cli/cli.go:427` (`c` = `*client.Client`) の 2 箇所から呼ばれている。
   - 次: `cli.go:400-445`、`story_pages.go`、`workspace_store.go`、`cli_test.go`、`client_test.go`、`storetest/issues.go` を `view_file` で確認し、`answers/1-impact.md` を作成。

---

## 課題2: 機能の追加（2026-12-27T10:14:56Z 〜 2026-12-27T10:18:07Z）

1. `internal/web/markdown.go` と `internal/web/markdown_test.go` を閲覧。
   - 分かったこと: goldmark v2 (`v2.1.16`) を使用し、`html.New(...)` でレンダラを作成している。
2. `minigo inspect symbols --in github.com/yuin/goldmark/v2/renderer/html FencedCodeBlock` / `minigo inspect def ...`
   - 失敗/遠回り: 初回はモジュールキャッシュが未ダウンロードだったためディレクトリ不在エラー。
   - 次: `go mod download` を実行して再試行。
3. `go mod download && minigo inspect outline github.com/yuin/goldmark/v2/renderer/html`
   - 知りたかったこと: goldmark v2 の HTML レンダラ拡張 API。
   - 分かったこと: v1 と異なり `WithNodeRendererDecorator` があり、コードブロックは `renderCodeBlock` に統合されていた。
4. `minigo inspect def ... ast.FencedCodeBlock`
   - 失敗/思い込み: v1 の知識で `ast.FencedCodeBlock` を指定したが v2 には存在せず、正しくは `ast.CodeBlock` + `CodeBlockKind == ast.CodeBlockKindFenced` だった。
5. `minigo inspect def` で `ast.CodeBlock`、`ast.CodeBlock.Language`、`ast.CodeBlockKind`、`html.commonMark.RendererOptions`、`html.ContextTextWriter`、`html.textWriter.Write`、`html.htmlEscapedBytes` を確認。
   - 分かったこと: `Language(source)` は空白のみの info 文字列でも `("", true)` を返しうるので `lang != ""` チェックも必要。`html.ContextTextWriter(rc)` は `\x00`, `"`, `&`, `<`, `>` をエスケープする。
   - 次: `internal/web/markdown.go` に `decorateFencedCodeBlock` を追加し、`internal/web/markdown_test.go` にテストを追加。
6. `go test ./internal/web`
   - 失敗: `internal/web/render.go:48:6` に既に `renderer` 型があり、goldmark の `renderer` パッケージ import と衝突してビルドエラー。
   - 次: `gmrenderer` エイリアスに変更して再実行。
7. `go test ./internal/web`
   - 分かったこと: `ok github.com/podhmo/go-classic-mpa-sample/internal/web 10.722s`。

---

## 課題3: 依存ライブラリの調査（2026-12-27T10:17:12Z 〜 2026-12-27T10:19:23Z）

（※ 課題2の `go test ./internal/web` のバックグラウンド実行中に開始。）

1. `minigo inspect outline database/sql/driver`
   - 知りたかったこと: Go 1.27.3 の `database/sql/driver` が持つ全インターフェース。
   - 分かったこと: 公開インターフェース 30 個（Go 1.27 の `RowsColumnScanner` を含む）と非公開 `decimalDecompose`。
2. `minigo inspect impl --in modernc.org/sqlite --limit 0 database/sql/driver.<各インターフェース>`（2 バッチ）
   - 知りたかったこと: 全 30 インターフェースの実装型と未実装インターフェース。
   - 分かったこと: ドライバ本体実装 23 個、未実装 7 個（`DriverContext` 等）。テスト/サンプル/`vtab` の型も区別して一覧化された。ビルド制約で未読の 384 ファイルがある旨の note あり。
3. `minigo inspect outline` で `driver.go`, `conn.go`, `stmt.go`, `rows.go`, `tx.go`, `result.go`, `connector.go` を確認し、`minigo inspect def` で `ExecContext`, `exec`, `QueryContext`, `query`, `withWaitCtx`, `interrupt`, `stmt.ExecContext`, `stmt.QueryContext`, `stmt.exec`, `stmt.query`, `interruptOnDone`, `canceledProgress`, `step`, `retry`, `busyHandler`, `ensureBusyHandler`, `newStmtContext`, `newRows`, `rows.Next`, `rows.step`, `rows.Close`, `newConn`, `dsnQuery`, `NewConnector`, `getVFSName`, `getErrorRcMode`, `getDefensiveMode`, `applyDefensiveConfig`, `applyDQSConfig`, `applyQueryParams` を確認。
   - 分かったこと: `interruptOnDone` が進捗ハンドラ（`canceledProgress`）・監視 goroutine（`sqlite3_interrupt`）・ロック待ちキャンセル（`busyHandler` / `retry`）の 3 機構を組み合わせていること、`QueryContext` が `Rows` を返した後は `withWaitCtx` によりロック待ちのみ `ctx` を監視することが明確に分かった。
4. `minigo inspect refs --in modernc.org/sqlite net/url.ParseQuery`
   - 知りたかったこと: DSN クエリパラメータを解析している箇所の網羅確認。
   - 分かったこと: `sqlite.go` の 5 関数のみ（`:150`, `:180`, `:216`, `:262`, `:317`）。
5. **別の方法で確認（`view_file` と `grep`）**: `driver.go:140-296` のドキュメントコメントを `view_file` で読んで SQLite 側の URI パラメータ（`mode`, `cache`, `immutable`, `nolock`, `psow`, `modeof`）を確認し、`sqlite.go:275-315` と `rows.go:58-95` も行番号確認のために直接読んだ。また `grep -n 'var _ driver\.'` でコンパイル時アサーションの有無を確認（0 件）。
   - 次: `answers/3-sqlite.md` を作成。

---

## 課題4: 利用状況の集計（2026-12-27T10:19:29Z 〜 2026-12-27T10:21:03Z）

1. `go doc github.com/podhmo/minigo/inspect.Search` 等と `minigo inspect refs --json --also-tags e2e --also-tags story ./internal/store.Store.SetIssueStatus`
   - 知りたかったこと: `minigo` の `inspect` API または CLI `--json` で `direct` / `via_interface` / `test` をどう分類できるか。
   - 分かったこと: `minigo inspect refs --json --limit 0` が `refs`・`via_interface`・`undecided`・`test` フラグをそのまま JSON 出力する。
2. `go doc ./internal/store.Store` と `minigo inspect outline --json ./internal/store`
   - 知りたかったこと: `*store.Store` の全公開メソッドと `outline --json` の構造。
   - 分かったこと: 公開メソッドは 92 個。**注意点**: `type Store` と同じファイル（`store.go`）にあるメソッドは `decl.Members` の下にネストされ、他ファイル（`issues.go` など）のメソッドはトップレベルの `decls` に入る。最初は気づかないと取りこぼす構造だった。
3. 独立モジュール `answers/4-usage/`（`go.mod`, `main.go`）を作成して実行（`go run . -repo ../.. -out ../4-usage.csv`）。
   - 分かったこと: 約 4 秒で 92 メソッド・`undecided` 0 件で完了。
4. **結果を信用せず別確認（ビルドタグ比較・spot-check・`git grep`）**:
   - `-also-tags ""` と比較し、`answers/4-usage.csv` に差分がないことを確認。
   - `Close`, `In`, `CreateSession`, `UpdateComment`, `DeleteWorkspace`, `ListIssues` に `minigo inspect refs` を個別実行。
     - 疑問→解消: `Close` の `via_interface=7` は `io.Closer` が 4 件 + `cli.tokenStore` が 3 件で、`resp.Body.Close()` などの別型インターフェースは混入していなかった。
     - 疑問→解消: `UpdateComment` の `via_interface=1` (`cli.issueCommentBackend`) や `DeleteWorkspace` の `via_interface=3` (`cli.workspaceBackend` など) は、実行時の値が `*store.ScopedStore` や `*client.Client` であっても `*store.Store` が構造的に満たすためカウントされていた。課題の定義どおりだが、`answers/4-usage/README.md` に注記した。
   - `GetIssueInWorkspace`, `WatchChanges`, `DeleteExpiredSessions`, `PurgeChanges`, `EnsureDefaultWorkspace` を `git grep` で確認し、CSV の値と完全一致。
   - `go vet .` で `answers/4-usage` モジュールを検証し、完了。
