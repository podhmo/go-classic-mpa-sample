# 課題1: `(*store.Store).SetIssueStatus` の戻り値変更の影響調査

対象コミット: `dc1d1106e4c5b3022dd2c271b0f8b38de057432b`

変更内容: `(*store.Store).SetIssueStatus(ctx context.Context, id int64, status string) error` の戻り値を `(changed bool, err error)` に変更し、`ScopedStore` や同じ契約を持つ型・インターフェースに広げる。HTTP API の形と CLI の挙動は変えない。

※ `internal/cli` / `internal/client` の境界については、「HTTP API の形を変えない」ため `client.Client.SetIssueStatus` は `changed` を受け取れない。したがって `internal/cli/cli.go:214`（`localBackendSet`）で `*store.ScopedStore` を薄いアダプタで包んで `changed` を捨てる前提で分類し、もし `cli.issueBackend` 自体にも広げる場合に影響する箇所もあわせて記載する。

---

## 1. 変更が必要な宣言（メソッドの実装・インターフェースのメソッド、テスト用含む）

| ファイル:行 | シンボル | 種類 | 理由 |
| --- | --- | --- | --- |
| `internal/store/issues.go:339` | `(*Store).SetIssueStatus` | メソッド実装 | 変更元。`error` → `(changed bool, err error)` |
| `internal/store/scoped.go:121` | `(*ScopedStore).SetIssueStatus` | メソッド実装 | `sc.s.SetIssueStatus` にそのまま委譲している |
| `internal/api/scope.go:18` | `api.issueStore.SetIssueStatus` | インターフェース | `*store.ScopedStore` が満たし、`issueWorkspaceStore` / `WorkspaceStore` に埋め込まれる |
| `internal/web/workspace_store.go:29` | `web.issueStore.SetIssueStatus` | インターフェース | `*store.ScopedStore` および `workspaceStoreAdapter` が満たし、`issueWorkspaceStore` / `WorkspaceStore` に埋め込まれる |
| `internal/web/workspace_store.go:157` | `web.unscopedWorkspaceStore.SetIssueStatus` | インターフェース | `*store.Store`・`*web.fakeStore`・`web.storyStore` が満たす |
| `internal/web/workspace_store.go:237` | `(workspaceStoreAdapter).SetIssueStatus` | メソッド実装 | `a.unscopedWorkspaceStore.SetIssueStatus` に委譲し、`web.issueStore` を満たす |
| `internal/storetest/issues.go:26` | `storetest.IssueStore.SetIssueStatus` | インターフェース（テスト用） | `*store.Store`・`*web.fakeStore`・`web.storyStore` が満たす契約テストスイート |
| `internal/web/fixture_test.go:305` | `(*fakeStore).SetIssueStatus` | メソッド実装（テスト用） | `web.unscopedWorkspaceStore` および `storetest.IssueStore` を満たすフェイク |
| `internal/web/story_pages.go:1109` | `(storyStore).SetIssueStatus` | メソッド実装（`//go:build story`） | `web.unscopedWorkspaceStore` および `storetest.IssueStore` を満たすストーリー用フェイク |

※ `internal/cli/cli.go:214`（`localBackendSet`）では `newBackendSet(scoped)` に `*store.ScopedStore` を渡しているため、ここに `SetIssueStatus` を `(changed bool, err error)` から `error` に変換するアダプタの追加（または `cli.issueBackend` の変更）が必要。

---

## 2. 変更が必要な呼び出し箇所（テスト含む）

### プロダクションコード（`story` タグ含む）

| ファイル:行 | 呼び出し元の関数 / メソッド | 現在の式 |
| --- | --- | --- |
| `internal/store/scoped.go:125` | `(*ScopedStore).SetIssueStatus` | `return sc.s.SetIssueStatus(ctx, id, status)` |
| `internal/api/issues.go:234` | `(*handler).setIssueStatus` | `if err := st.SetIssueStatus(r.Context(), id, in.Status); err != nil {`（HTTP API の形を変えないため `_, err :=` 等にする） |
| `internal/web/issues.go:341` | `(*handler).setStatus` | `if err := st.SetIssueStatus(r.Context(), issue.ID, status); err != nil {`（`_, err :=` 等にする） |
| `internal/web/workspace_store.go:241` | `(workspaceStoreAdapter).SetIssueStatus` | `return a.unscopedWorkspaceStore.SetIssueStatus(ctx, id, status)` |

### テスト・契約スイートコード

| ファイル:行 | 呼び出し元の関数 / テスト | 現在の式 |
| --- | --- | --- |
| `internal/cli/cli_test.go:53` | `TestIssueListSearchStatusQualifierLocal` | `if err := st.SetIssueStatus(context.Background(), id, store.StatusClosed); err != nil {`（`st` は `*store.Store`） |
| `internal/store/changes_test.go:56` | `TestListChangesOrdersAfterSeq` | `if err := s.SetIssueStatus(ctx, id, StatusClosed); err != nil {` |
| `internal/store/issues_test.go:161` | `TestSetIssueStatus` | `if err := s.SetIssueStatus(ctx, id, StatusClosed); err != nil {` |
| `internal/store/issues_test.go:175` | `TestSetIssueStatus` | `if err := s.SetIssueStatus(ctx, id, StatusOpen); err != nil {` |
| `internal/store/issues_test.go:178` | `TestSetIssueStatus` | `if err := s.SetIssueStatus(ctx, id, "bogus"); err == nil {` |
| `internal/store/issues_test.go:201` | `TestSetIssueStatusUpdatedAt` | `if err := s.SetIssueStatus(ctx, id, StatusOpen); err != nil {` |
| `internal/store/issues_test.go:212` | `TestSetIssueStatusUpdatedAt` | `if err := s.SetIssueStatus(ctx, id, StatusClosed); err != nil {` |
| `internal/store/issues_test.go:223` | `TestSetIssueStatusUpdatedAt` | `if err := s.SetIssueStatus(ctx, 4242, StatusClosed); !errors.Is(err, ErrNotFound) {` |
| `internal/store/issues_test.go:358` | `TestNotFound` | `if err := s.SetIssueStatus(ctx, 42, StatusClosed); !errors.Is(err, ErrNotFound) {` |
| `internal/store/issues_test.go:386` | `TestListIssues` | `if err := s.SetIssueStatus(ctx, i3, StatusClosed); err != nil {` |
| `internal/store/search_test.go:42` | `TestListIssuesSearchQuerySyntax` | `if err := s.SetIssueStatus(ctx, closedID, StatusClosed); err != nil {` |
| `internal/storetest/issues.go:63` | `RunIssueContract` | `if err := fx.Store.SetIssueStatus(ctx, id, store.StatusOpen); err != nil {` |
| `internal/storetest/issues.go:69` | `RunIssueContract` | `if err := fx.Store.SetIssueStatus(ctx, id, store.StatusClosed); err != nil {` |
| `internal/storetest/issues.go:75` | `RunIssueContract` | `if err := fx.Store.SetIssueStatus(ctx, 424242, "bogus"); err == nil \|\| errors.Is(err, store.ErrNotFound) {` |
| `internal/storetest/issues.go:78` | `RunIssueContract` | `if err := fx.Store.SetIssueStatus(ctx, 424242, store.StatusClosed); !errors.Is(err, store.ErrNotFound) {` |
| `internal/storetest/issues.go:165` | `RunIssueContract` | `if err := fx.Store.SetIssueStatus(ctx, closed, store.StatusClosed); err != nil {` |

---

## 3. 名前は同じ（または類似）だが、変更しなくてよいものと、その理由

| ファイル:行 | シンボル | 理由 |
| --- | --- | --- |
| `internal/api/issues.go:219` | `(*handler).setIssueStatus` | HTTP ハンドラ（`POST /api/v1/w/{ws}/issues/{id}/status`）。小文字の別メソッドであり、`internal/api/issues.go:22` のルート登録も含め HTTP API の形を変えないためシグネチャ変更は不要（内部の呼び出し `234` 行のみ変更）。 |
| `internal/cli/cli.go:55` | `cli.issueBackend.SetIssueStatus` | `internal/cli/cli.go:427` で `*client.Client` が `newBackendSet(c)` 経由でこのインターフェースを満たしている。HTTP API が `changed` を返さないため、`localBackendSet`（`internal/cli/cli.go:214`）側で `*store.ScopedStore` をアダプタで包む設計にすれば変更不要。 |
| `internal/cli/issues.go:379` | `issueStateChange` 内の `b.SetIssueStatus(ctx, id, status)` | `b` の型は `cli.issueBackend`。上のとおりアダプタで吸収すれば変更不要。 |
| `internal/client/issues.go:121` | `(*client.Client).SetIssueStatus` | HTTP API `POST /api/v1/w/{ws}/issues/{id}/status` のクライアントメソッド。HTTP API の形を変えない前提ではサーバから `changed` を受け取れないため変更しない。 |
| `internal/client/client_test.go:47` | `TestClientIssueLifecycle` 内の `c.SetIssueStatus(...)` | `c` は `*client.Client`。`client.Client.SetIssueStatus` を変更しないため変更不要。 |
| `internal/store/issues_test.go:151` | `TestSetIssueStatus` | テスト関数名に `SetIssueStatus` を含むだけ。宣言自体は変更不要（内部の呼び出し行 `161, 175, 178` は要変更）。 |
| `internal/store/issues_test.go:187` | `TestSetIssueStatusUpdatedAt` | テスト関数名に `SetIssueStatus` を含むだけ。宣言自体は変更不要（内部の呼び出し行 `201, 212, 223` は要変更）。 |

### 補足: `cli.issueBackend` まで変更を広げる場合の追加影響

もし `localBackendSet` でアダプタを挟まず `cli.issueBackend.SetIssueStatus` の戻り値も `(changed bool, err error)` に変える場合は、`internal/cli/cli.go:55`、`internal/cli/issues.go:379`、`internal/client/issues.go:121`、`internal/client/client_test.go:47` も変更対象になる。ただし HTTP API を変えない限り `(*client.Client).SetIssueStatus` は正確な `changed` を返せない（常にダミー値を返すか、更新前に追加の `GET` が必要になる）ため、本調査ではアダプタ案を主案とした。

### 確認した範囲の補足

- 別モジュール `cmd/storybook` と `tools/todo-gc` にも `SetIssueStatus` の出現がないことを確認済み（`cmd/storybook` は `minigo inspect symbols`、`tools/todo-gc` 含む全体は `git grep -n -i SetIssueStatus -- '*.go'`）。
- ビルドタグ付きファイル（`e2e`, `story`）も `--also-tags e2e --also-tags story` を付けて確認済み。`e2e` タグの `internal/e2etests/cli_e2e_test.go` には直接の出現なし、`story` タグの `internal/web/story_pages.go:1109` を検出した。
