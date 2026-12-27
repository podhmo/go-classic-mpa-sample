# 課題1: `SetIssueStatus` の戻り値変更の影響調査

対象コミット: `dc1d1106e4c5b3022dd2c271b0f8b38de057432b`

前提として、`changed` の意味は「要求前後で issue の状態が実際に変わったか」です。HTTP API のレスポンス形と CLI の入出力・挙動は変えません。この前提では remote client は正確な `changed` を知る方法がないため、CLI/backend 境界には新しい戻り値を広げず、local backend 側で `(changed, err)` を受けて `err` だけに戻す薄い adapter を挟む想定です。逆に CLI の内部 interface まで同じシグネチャにすると、後述の `internal/client.Client` を正しく実装できません。

## 変更が必要な宣言

### 実装・メソッド

- `internal/store/issues.go:339` — `(*store.Store).SetIssueStatus` 本体。`UPDATE` 前後の状態比較または `RowsAffected`/既存状態取得から `changed` を返す。
- `internal/store/scoped.go:121` — `(*store.ScopedStore).SetIssueStatus`。`Store` への委譲なので戻り値をそのまま返す形に変える。
- `internal/web/workspace_store.go:237` — `web.workspaceStoreAdapter.SetIssueStatus`。`unscopedWorkspaceStore` への委譲なので戻り値をそのまま返す形に変える。
- `internal/web/fixture_test.go:305` — テスト用 `fakeStore.SetIssueStatus`。実 store と同じ contract を返すため、状態が変わったかを返す。
- `internal/web/story_pages.go:1109` — storybook 用 `storyStore.SetIssueStatus`。storetest contract の対象なので、fake と同様に変える。

### インターフェースのメソッド

- `internal/api/scope.go:18` — `api.issueStore.SetIssueStatus`。
- `internal/web/workspace_store.go:29` — `web.issueStore.SetIssueStatus`。
- `internal/web/workspace_store.go:157` — `web.unscopedWorkspaceStore.SetIssueStatus`。
- `internal/storetest/issues.go:26` — `storetest.IssueStore.SetIssueStatus`。

`web.WorkspaceStore` や `api.WorkspaceStore` などの合成 interface は `issueStore` を埋め込んでいるだけなので、個別の `SetIssueStatus` 行はありません。上記の埋め込み先を変えれば追従します。

## 変更が必要な呼び出し箇所

### 非テストコード

- `internal/store/scoped.go:125` — `sc.s.SetIssueStatus(ctx, id, status)`。委譲の戻り値を2値で返す。
- `internal/web/workspace_store.go:241` — `a.unscopedWorkspaceStore.SetIssueStatus(ctx, id, status)`。委譲の戻り値を2値で返す。
- `internal/api/issues.go:234` — `st.SetIssueStatus(r.Context(), id, in.Status)`。HTTP API の形は変えないので、changed は捨てて error だけを見る。
- `internal/web/issues.go:341` — `st.SetIssueStatus(r.Context(), issue.ID, status)`。HTML/fragment 挙動は変えないので、changed は捨てて error だけを見る。
- `internal/storetest/issues.go:63` — `fx.Store.SetIssueStatus(...)`。
- `internal/storetest/issues.go:69` — `fx.Store.SetIssueStatus(...)`。
- `internal/storetest/issues.go:75` — `fx.Store.SetIssueStatus(...)`。
- `internal/storetest/issues.go:78` — `fx.Store.SetIssueStatus(...)`。
- `internal/storetest/issues.go:165` — `fx.Store.SetIssueStatus(...)`。

`internal/storetest` は `_test.go` ではありませんが、テスト用 contract なので上記もシグネチャ変更に合わせる必要があります。

### テストコード

- `internal/cli/cli_test.go:53` — `st.SetIssueStatus(...)`。`*store.Store` を直接叩いている。
- `internal/store/changes_test.go:56` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:161` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:175` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:178` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:201` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:212` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:223` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:358` — `s.SetIssueStatus(...)`。
- `internal/store/issues_test.go:386` — `s.SetIssueStatus(...)`。
- `internal/store/search_test.go:42` — `s.SetIssueStatus(...)`。

### メソッド呼び出しではないが必要な境界変更

- `internal/cli/cli.go:214` — `newBackendSet(scoped)`。`ScopedStore` のシグネチャが変わると、そのままでは `backendUnion` / `issueBackend` を満たさなくなる。CLI の interface を変えない方針では、ここで `SetIssueStatus` の `changed` を捨てる adapter を挟む必要がある。

## 名前は同じだが変更しなくてよいもの

- `internal/client/issues.go:121` — `(*client.Client).SetIssueStatus`。HTTP API のレスポンス形を変えない限り、remote client は状態が実際に変わったかを知れない。`changed` を常に false/true にすると誤った意味になるので、このメソッドは `error` のまま残し、CLI 境界では従来どおり使う。
- `internal/cli/cli.go:55` — `cli.issueBackend.SetIssueStatus`。CLI の挙動は `changed` を必要とせず、remote backend 側が正確な値を実装できないため変えない。代わりに local backend 側で adapter を挟む。
- `internal/cli/issues.go:379` — `b.SetIssueStatus(...)`。上の CLI interface を変えないなら、この呼び出しも変えない。
- `internal/client/client_test.go:47` — `c.SetIssueStatus(...)`。client のシグネチャを変えないなら変えない。
- `internal/api/issues.go:219` — `(*handler).setIssueStatus`。名前は似ているが HTTP handler であり、store のメソッドではない。handler シグネチャは変えず、内部の store 呼び出しだけを適合させる。
- `internal/web/issues.go:328` — `(*handler).setStatus`。同様に HTTP handler なので handler シグネチャは変えない。
- `internal/store/issues_test.go:151` — `TestSetIssueStatus`。
- `internal/store/issues_test.go:187` — `TestSetIssueStatusUpdatedAt`。
  - どちらもテスト関数名なので宣言自体は変えなくてよいが、本体内の `SetIssueStatus` 呼び出しは上記のとおり変える。

## 不確かな点

`changed` を CLI の内部 interface にまで広げる解釈も可能です。その場合は `internal/cli/cli.go:55`、`internal/cli/issues.go:379`、`internal/client/issues.go:121`、`internal/client/client_test.go:47` も変更対象になります。ただし HTTP API の形を変えない条件では remote client が正確な `changed` を得られないため、その解釈は API か CLI の意味論を壊します。ここでは正確性を優先して CLI/client 境界には広げない一覧にしました。
