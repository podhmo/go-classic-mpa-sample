# 課題1: `SetIssueStatus` の戻り値変更の影響

`(changed bool, err error)` を返す前提で、既存のエラー処理は `err` を使い、変更有無を使わない呼び出し元では `changed` を捨てられる。

## 変更が必要な宣言

- `internal/store/issues.go:337-339` — `(*Store).SetIssueStatus` の説明と宣言。戻り値の変更に加え、コメントに `changed` の意味を記す。
- `internal/store/scoped.go:121` — `(*ScopedStore).SetIssueStatus`。スコープ外エラーでは `false` を返し、委譲先の bool と error を返す。
- `internal/api/scope.go:13-19` — `api.issueStore.SetIssueStatus`。
- `internal/web/workspace_store.go:23-30` — `web.issueStore.SetIssueStatus`。
- `internal/web/workspace_store.go:149-158` — `web.unscopedWorkspaceStore.SetIssueStatus`。adapter が受け取る側の契約。
- `internal/web/workspace_store.go:237-242` — `workspaceStoreAdapter.SetIssueStatus`。委譲先から bool と error を受け取り、両方を返す。
- `internal/web/fixture_test.go:305` — テスト用 `fakeStore.SetIssueStatus`。
- `internal/web/story_pages.go:1109` — `storyStore.SetIssueStatus`（`story` build tag の実装）。
- `internal/storetest/issues.go:21-27` — `storetest.IssueStore.SetIssueStatus`。実 store と fake の共通契約。

`api.issueWorkspaceStore`（`internal/api/scope.go:70-76`）と `web.issueWorkspaceStore`（`internal/web/workspace_store.go:81-87`）は上記 `issueStore` を埋め込むだけなので、メソッド行を個別に書き換える必要はないが、新しい戻り値の契約を継承する。

## 変更が必要な呼び出し箇所

- `internal/store/scoped.go:125` — `Store.SetIssueStatus` の戻り値を受けて、bool と error を返す。
- `internal/api/issues.go:234` — handler は error を使い続け、bool を捨てる。
- `internal/web/issues.go:341` — handler は error を使い続け、bool を捨てる。
- `internal/web/workspace_store.go:241` — adapter の委譲呼び出し。
- `internal/storetest/issues.go:63,69,75,78,165` — `IssueStore` 経由の契約テスト呼び出し。error の判定を第2戻り値に移す。
- `internal/cli/cli_test.go:53` — `*Store` を直接使うテスト。
- `internal/store/changes_test.go:56` — `*Store` を直接使うテスト。
- `internal/store/issues_test.go:161,175,178,201,212,223,358,386` — `*Store` を直接使うテスト。
- `internal/store/search_test.go:42` — `*Store` を直接使うテスト。

## 同名だが変更しなくてよいもの

- `internal/client/issues.go:121-124` の `(*Client).SetIssueStatus` と `internal/cli/cli.go:50-56` の `issueBackend.SetIssueStatus` は HTTP client の契約。サーバーの API 形を変えないため、戻り値は引き続き `error`。
- `internal/cli/issues.go:379` は上の `issueBackend` 経由で HTTP API を呼ぶ箇所。`store.Store` / `ScopedStore` の戻り値変更は伝播しない。
- `internal/api/issues.go:219` の handler 関数 `setIssueStatus` は HTTP handler 自体の宣言であり、名前が似ているだけ。HTTP の形を保つため関数シグネチャは変更しない。ただし本体内の `st.SetIssueStatus` 呼び出しは上記のとおり更新する。
- `internal/web/issues.go:325` の `setStatus` も handler 関数で、関数シグネチャは変更しない。内部の store 呼び出しだけが更新対象。
- 説明的なコメントやテスト名 (`TestSetIssueStatus` など) は Go の型契約や呼び出しではないため、戻り値変更だけでは書き換え不要。

## 調査メモ

指定起点 commit の `minigo` で `refs Store.SetIssueStatus` を実行し、その後ユーザー指示により clone した `minigo` main の `refs` を使って同名のインターフェース・wrapper も照合した。build tag `story` / `e2e` のファイルも別途確認した。`cmd/storybook` の別モジュールは課題対象外。
