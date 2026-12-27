# Go interface の利用側定義原則から見た棚卸し — 調査メモ

調査・設計メモ（実装前の検討段階）。2026-12-14 時点の main（`7a22be2`）を対象に、
Go の interface が「提供側ではなく利用側が定義するもの」という観点から現状を確認した。
修正コストは考慮しない。

問い:

> goのインターフェイスはjavaなどのそれとは異なり提供する側ではなく利用する側が定義するものというスタンスだと思います。もちろんioパッケージなどのように二者関係ではなく三者関係のばあいなども存在すると思いますが。その観点に経って現在のコードベースのインターフェイスの使い方を確認し見直ししてみてくれませんか。

## 結論を先に

現状は **interface の置き場所だけは利用側になっているが、中身はかなり提供側寄り**。

1. `api.Store`（63メソッド）、`web.Store`（70メソッド）、`cli.backend`（46メソッド）は、
   いずれも consumer package に置かれている。したがって「提供側 `store` が interface を
   公開している」という最悪形ではない。
2. ただし実態は `*store.Store` / `*client.Client` の公開メソッドを写し取った
   **巨大な union interface** であり、「その利用箇所が必要とする最小限」ではない。
   Go 慣例でいう consumer-defined interface の利点（小さい抽象、テスト容易性、
   実装差し替え可能性）は半分しか取れていない。
3. 特に `web.Store` は `api.Store` のメソッドセットをほぼそのまま含む上位セットに
   なっている。これは設計上の必然ではなく、`web.New` が内部で `api.New(st, ...)` を
   呼ぶ結線に引きずられた結果である。interface 分割以前に、**API handler の生成を
   composition root（`cmd/zatudan`）へ移す**のが根本的な修正になる。
4. `cli.backend` は local (`*store.ScopedStore`) と remote (`*client.Client`) の
   2実装を替えるための明確な consumer contract であり、三者関係に近い正当な抽象ではある。
   ただし現在の signature は local store 寄りで、remote 側が `authorID` や merge 用引数を
   無視する adapter になっている。つまり「同一メソッド集合を持つ」ことは実現しているが、
   「利用者にとって自然な capability」まで抽象できていない。
5. 小さい interface はおおむね健全。`tokenStore`、`storetest.IssueStore` /
   `storetest.DiscussionStore`、`rowScanner`、`renderPathProvider`、merge reservation の
   anonymous interface は、利用側が必要な capability を示す形に近い。

最も重要な見直しは、「interface をどこに置くか」ではなく、
**誰のどのユースケースにとっての必要最小限か**を境界にすることである。
`owner-improvements.md` §3.3 が既に指摘していた「interface の分割と ScopedStore の再利用」は
正しい方向だが、今回の確認では分割以前に composition root と local/remote contract の形が
問題であることが分かった。

## 判断基準

ここでは次のように整理する。

- 二者関係（consumer ↔ provider）では、interface は consumer 側に置き、
  その consumer が必要とする最小の method set にする。
- 三者関係（複数 consumer/provider が共通語を必要とする）では、独立した小さな contract が
  正当化されうる。`io.Reader` / `io.Writer` が典型で、汎用性が高く、method set が小さく、
  実装者間で意味が安定している。
- 「consumer package に置いてある」だけでは十分ではない。provider の公開 API を
  そのまま連ねた interface は、物理的には consumer-defined でも、意味的には provider-shaped。
- interface は大きいほど抽象として弱い。fake/stub の実装負担、不要な capability への依存、
  実装間の無理な署名合わせが増える。

## 現状一覧

| interface | メソッド数 | 置き場所 | 評価 |
|---|---:|---|---|
| `api.Store` | 63 | 利用側 (`internal/api`) | 方向は正しいが巨大。API が使わない更新系も含む |
| `web.Store` | 70 | 利用側 (`internal/web`) | `api.Store` の上位セット化しており、web 自身の必要最小限ではない |
| `cli.backend` | 46 | 利用側 (`internal/cli`) | local/remote 交換の正当な境界だが、全コマンドの union |
| `cli.tokenStore` | 6 | 利用側 (`internal/cli`) | ほぼ健全。`Close` の混入だけ論点 |
| `storetest.IssueStore` | 7 | 共有テスト側 | 行動契約として小さく妥当 |
| `storetest.DiscussionStore` | 5 | 共有テスト側 | 行動契約として小さく妥当 |
| `rowScanner` | 1 | `internal/store` 内部 | 最小。private な実装詳細として妥当 |
| `renderPathProvider` | 1 | `internal/web` 内部 | 最小。optional capability として妥当 |
| merge reservation の anonymous interface | 3 | 利用箇所 (`internal/cli/pulls.go`) | capability detection として妥当。名前を付ける余地あり |

## 観察 1: 巨大 interface は consumer-shaped ではなく provider-shaped

### `api.Store`

`internal/api/api.go:18-20` は「consumer-side persistence contract」と明示している。
この意図は正しい。しかし 63 メソッドの列挙は、API 層の個別ユースケースから逆引きした
ものではなく、store の CRUD をほぼ全部写した形になっている。

例えば API 側 production code では、楽観ロック対応の `UpdateCommentVersion` /
`UpdateDiscussionThreadVersion` / `UpdateDiscussionCommentVersion` /
`UpdatePRCommentVersion` を使い、対応する非 versioned メソッドは使っていない。
それでも interface には両方が入っている。

さらに `MarkMerged` は api/cli/web の production code から呼ばれていない。
呼び出しがあるのは store 自身のテスト、fake、remote client の「contract を満たすための
adapter」だけである。これは interface が利用者の要求ではなく provider のメソッド一覧に
引きずられている代表的な証拠。

### `web.Store`

`internal/web/web.go:237-240` のコメントは、当初「web 層が依存する永続化 contract」
だったことを示している。しかし現在は 70 メソッドあり、パラメータ名の差（`mi` / `info`）を
除けば `api.Store` のメソッドセットをそのまま全部含む。型の上でも
`api.Store` ⊂ `web.Store` になっている。

これは web の画面が API の全操作を必要とするからではない。`web.New` の中で
`api.New(st, cfg.apiToken, cfg.repo)` を呼ぶため、静的型 `web.Store` が
`api.Store` の要求も満たす必要があるという結線上の理由が強い（`internal/web/web.go:401-408`）。

つまり `web.Store` は、

- HTML handler が必要とするもの
- API handler を同じ `st` から構築するために必要なもの
- fake/storybook がたまたま実装しているもの

が分離されずに混ざっている。

### `cli.backend`

`internal/cli/cli.go:38-44` は、local/remote をコマンドから隠す意図を明示している。
この抽象自体は妥当である。CLI から見ると、ローカル SQLite か HTTP API かを意識せずに
「issue を作る」「discussion に返信する」能力がほしいため。

ただし 46 メソッドは CLI 全体の union であり、例えば `issue list` に必要な能力と
`discussion comment edit` に必要な能力は分かれていない。`backend()` が全コマンド共通の
巨大な型を返し、各コマンドはそのうち数メソッドだけを使う構造である。

なおコメントは `*store.Store` が backend を満たすと書いているが、実際に返しているのは
`store.In(...)` の `*store.ScopedStore` である。workspace 導入に伴うコメントの古さではあるが、
backend contract が「素の store」なのか「scoped view」なのかが曖昧になっている兆候でもある。

## 観察 2: `web.Store` の上位セット化は composition root の問題

`cmd/zatudan/main.go:139-142` は `web.New(st, ...)` だけを呼び、API mount は web の内部に
委譲している。このために web の依存型が API の依存型を内包しなければコンパイルできない。

これは interface 設計の問題というより、**composition root が薄い**問題である。

理想的には `cmd/zatudan` が concrete `*store.Store` を受け取り、

- HTML 用に `web.New(...)`
- API 用に `api.New(...)`
- 両者を同じ mux 上で compose する

という形にする。web に API mount の所有権を残すなら、web は `Store` を API へ渡すのではなく、
`web.WithAPIHandler(api.New(...))` のように完成済み `http.Handler` を受け取るべきである。

これだけで `web.Store` から API 専用メソッドを外せる。逆に言うと、これを直さずに
`web.Store` だけをリソース分割しても、`api.New` に渡す地点で再び大きな合成 interface が
必要になる。

## 観察 3: CLI の「同一契約」は署名レベルでは実現できていない

`cli.backend` は `*store.ScopedStore` と `*client.Client` の 2 実装を持つ。
これは `io` のような三者関係に見えるが、実態は少し違う。

`io.Reader` は provider 側の都合を含まない小さな語彙である。一方 `cli.backend` は
local store の手続きを remote client が真似る形になっている。例えば:

- `CreateIssue(ctx, in, authorID)` の `authorID` は local DB 書き込みでは意味を持つが、
  remote ではサーバーが Bearer token から author を解決するため無視される
  （`internal/client/issues.go:90-92`）。
- `CreatePullRequest(ctx, in, authorID, pin)` の `pin` callback は local では git pin の
  orchestration に使うが、remote ではサーバー側で完結するため無視される
  （`internal/client/pulls.go:100-102`）。
- `ClosePullRequest(ctx, id, headSHA, mergeBaseSHA)` の SHA 引数は local で必要だが、
  remote ではサーバーが解決するため無視される（`internal/client/pulls.go:268-270`）。
- `MarkMerged` は remote 操作として存在せず、contract を満たすためだけにエラーを返す
  （`internal/client/pulls.go:278-282`）。

つまり現在の backend contract は「CLI がしたいこと」ではなく、
「local backend が内部で必要とする手続き」を remote が形だけ実装している。

利用者中心にするなら、CLI の語彙はもっとユースケース寄りでよい。例えば:

- `CreateIssue(ctx, input)` — author は backend の実行コンテキストが持つ
- `ClosePullRequest(ctx, id)` — SHA 解決は local service / remote server の内部事情
- `MergePullRequest(ctx, id, method, message)` — local では git merge + DB、remote では API call
- `CreatePullRequest(ctx, input)` — pin は永続化 contract の引数ではなく PR service の内部 orchestration

この方向へ行くと、CLI backend は単なる store client ではなく application service 境界になる。
その代わり、common PR 業務ロジックは `owner-improvements.md` §3.1 が提案する
`internal/prservice` に自然に置ける。

## 観察 4: workspace scope が interface の型に現れていない

workspace 対応後、API/web の URL は `/w/{slug}` なのに、store interface の多くは
workspace-unscoped な id ベースのままである。そのため API では `requireScope` が
15箇所に手で書かれている（`internal/api/{issues,comments,discussions}.go`）。

一方 CLI backend は `ScopedStore` / `client.In(slug)` 経由なので signature から `wsID` が
消えている。結果として、同じ「issue を更新する」でも、

- `api.Store`: `UpdateIssue(ctx, id, in)` + 別途 scope check
- `web.Store`: 同様
- `cli.backend`: `UpdateIssue(ctx, id, in)` だが backend 自体が scoped
- `store.Store`: `PatchIssueInWorkspace(ctx, wsID, id, patch)` のような workspace-aware 版もある

という形になり、scope の責務が型ではなく呼び出し手順に依存している。

利用者中心で考えると、workspace-scoped resource を扱う consumer は
「既に workspace に束縛された store」を受け取るのが自然である。少なくとも API では、
`store.ScopedStore` に乗るか、同等の consumer interface を scoped factory から取得する形が
型安全である。

例:

```go
type WorkspaceBackendFactory interface {
    InWorkspace(ctx context.Context, slug string) (WorkspaceBackend, error)
}

type WorkspaceBackend interface {
    IssueStore
    DiscussionStore
    LabelStore
}
```

`WorkspaceBackend` 自体もまだ大きいので、実際の handler/usecase にはさらに小さい slice を
渡す。重要なのは、scope check を各 handler の手続きではなく dependency construction に
押し込むことである。

## 観察 5: 巨大 interface のコストは fake/storybook に出ている

`internal/web/fixture_test.go` の `fakeStore` は `web.Store` の 70 メソッドをすべて実装している。
`internal/web/story_pages.go` の `storyStore` も 66/70 を実装し、残りは interface embedding に
逃がしている（`internal/web/story_pages.go:1019-1034`）。

interface embedding は未実装メソッドをコンパイル時ではなく実行時に見つける仕組みなので、
storybook では便利な一方、抽象が大きすぎる症状でもある。story が必要とするのは多くの場合
「1件の issue と comments を返す」「discussion threads を返す」程度の capability であり、
PR merge reservation や auth token 解決ではない。

API 側は逆に fake を作らず実 `*store.Store` を使う判断になっている
（`docs/ja/decisions.md`）。これは wire contract を見るには合理的だが、結果として
`api.Store` interface がテスト容易性のために機能している場面は少ない。現状の大きさでは
fake を作る気にならないのも無理はない。

## 個別評価

### 妥当なもの

- `tokenStore`（`internal/cli/cli.go:102-108`）: `auth token` コマンドが必要とする
  6 メソッドに限定されている。consumer-defined の好例。
- `storetest.IssueStore` / `storetest.DiscussionStore`: 共有 contract test が検証したい
  行動に必要な 7/5 メソッドだけ。これは三者関係に近く、独立パッケージ `storetest` に
  interface があるのも妥当。`store` 実装と web/storybook fake の両方を同じ行動契約で
  検証するための「テスト consumer」だからである。
- `rowScanner`（`internal/store/sql.go:15`）: `sql.Row` / `sql.Rows` の Scan にだけ依存する
  1 メソッド。private で最小。
- `renderPathProvider`（`internal/web/render.go:137-150`）: ResponseWriter の optional
  capability を 1 メソッドで表している。最小。
- merge reservation の anonymous interface（`internal/cli/pulls.go:658-662`）:
  base backend に予約能力を要求せず、local merge が必要な時だけ capability detection する
  方向は正しい。`mergeReserver` など名前付き interface にすると意図が読み取りやすい。

### 修正したいもの

- `api.Store`: 63メソッドを API の resource/usecase ごとに分割する。
- `web.Store`: 70メソッドの上位セット化を解消する。まず API handler の生成を外へ出す。
- `cli.backend`: 46メソッドを command/usecase 単位の小さい interface に分割し、
  local/remote の差を signature の unused parameter ではなく service 実装の内側に隠す。
- `tokenStore.Close`: token の CRUD と DB lifecycle が混ざっている。厳密には
  `(tokenStore, io.Closer, error)` を返すか、開放側で close を管理する形に分けたい。
  小さい CLI では実害は少ない。

## 修正コストを度外視した理想形

### 1. composition root を厚くする

`cmd/zatudan` が concrete `*store.Store` から handler を組み立てる。
`web.New` は API store を知らない。

```go
apiHandler := api.New(st, apiToken, repo)
webHandler := web.New(st,
    web.WithAPIHandler(apiHandler),
    web.WithHub(hub),
    web.WithRepo(repo),
)
```

あるいは `/api/v1` の mount 自体を main が持つ。どちらでもよいが、
「web の store interface が API の store interface を満たす必要がある」という依存はなくす。

### 2. interface は利用箇所の近くで小さく定義する

resource 単位を下限にし、さらに必要なら handler/usecase 単位に分ける。

```go
type issueReadStore interface {
    ListIssues(context.Context, store.ListFilter) ([]*store.Issue, int, error)
    GetIssue(context.Context, int64) (*store.Issue, error)
}

type issueCommandStore interface {
    CreateIssue(context.Context, store.IssueInput) (int64, error)
    UpdateIssue(context.Context, int64, store.IssueInput) error
    SetIssueStatus(context.Context, int64, string) error
    DeleteIssue(context.Context, int64) error
}
```

実際の分割はリソース名ではなく利用文脈に寄せる。例えば「一覧」「詳細」「編集」は
必要な read の組み合わせが違うので、cost を度外視するなら handler ごとの interface にまで
下げてよい。ただし、1メソッド interface を機械的に量産すると今度は結線が読みにくい。
実用上は「一覧表示 store」「編集 store」「モデレーション store」程度の role 単位がよい。

### 3. CLI backend は service contract にする

CLI が local/remote を意識しない境界は残すが、store 手続きの写しではなく、
コマンドのユースケースに合わせる。

```go
type IssueService interface {
    List(ctx context.Context, filter store.ListFilter) ([]*store.Issue, int, error)
    Create(ctx context.Context, input store.IssueInput) (int64, error)
    Update(ctx context.Context, id int64, input store.IssueInput) error
}

type PullRequestService interface {
    Create(ctx context.Context, input store.PRInput) (int64, error)
    Close(ctx context.Context, id int64) error
    Merge(ctx context.Context, id int64, method gitrepo.MergeMethod, message string) (*store.PullRequest, error)
}
```

local implementation は `store.ScopedStore` + `gitrepo.Repo` を使い、
remote implementation は HTTP API を使う。`authorID`、pin callback、SHA 解決、merge
reservation は interface の語彙から消え、実装内部の事情になる。

### 4. workspace scope を dependency construction で表す

API/web の `/w/{slug}` 配下の handler は、unscoped store + 手動 `requireScope` ではなく、
scoped backend を受け取る形に寄せる。

```go
type BackendFactory interface {
    Workspace(ctx context.Context, slug string) (WorkspaceBackend, error)
}
```

`WorkspaceBackend` は issue/discussion/label の scoped capability を持つ。
workspace management や discussion category など global/master データは別 interface に分ける。
これにより workspace またぎアクセスは「チェック漏れで 500/403/404」ではなく、
そもそも依存として見えない。

### 5. storetest は行動契約として残す

`storetest.IssueStore` / `DiscussionStore` は残してよい。これは production consumer の
最小 interface ではないが、複数実装の互換性を検証する test consumer の contract なので、
三者関係として正当である。

ただし fixture capability（`FiltersIgnored`、`ThreadsSharePointers` など）が増えるなら、
interface を増やす前に「この fake はどの contract を満たすのか」を名前で分ける。
例: strict store contract、rendering stub contract、story fixture contract。

### 6. domain type の置き場所は別問題として切り分ける

現在の interface はすべて `store.Issue`、`store.IssueInput` などを signature に使う。
このため interface によって実装差し替えはできても、`internal/store` への型依存は残る。

これを厳密に直すなら `internal/model`（または `internal/domain`）へ entity/input/filter を
移し、persistence はその型を実装側で使う。ただしこれは interface 指向の問題とは別の
大規模な語彙整理であり、先にやるべきは composition root と interface 分割である。
アプリが単一 monolith の間は、`store` を domain model も兼ねる現状を必ずしも悪とみなさない。

## 推奨する判断

修正コストを度外視した場合の優先順位:

1. **API handler 生成を composition root へ移し、`web.Store` の上位セット化を解消する**。
   これが interface 問題の根にある。
2. **workspace scoped backend を型で表す**。`requireScope` の手書き連鎖は interface 設計と
   同じ問題（利用者に必要な制約が型に出ていない）を別角度から示している。
3. **CLI backend を application service 化する**。unused parameter を持つ remote adapter は、
   shared interface が provider-shaped である警告とみなす。
4. **api/web/cli の巨大 interface を role/usecase 単位に分割する**。constructor が同じ concrete
   store を受けてもよいが、handler/store field は narrow interface にする。
5. **`MarkMerged` のような consumer がいないメソッドを consumer interface から外す**。
   provider public API と consumer contract は一致しなくてよい。

## 残る論点

- interface の粒度を resource 単位に留めるか、handler/usecase 単位まで下げるか。
  コスト無視なら後者だが、結線コードは増える。
- CLI service contract が `store.*` 型を返し続けるか、`cli` 独自の view model にするか。
  local/remote の出力一致を重視するなら共通型は便利。依存方向を厳密化するなら domain package が要る。
- `store.ScopedStore` をそのまま API/web に使うか、provider の concrete type を consumer が
  受けないよう scoped interface factory にするか。厳密には後者だが、前者でも現状よりは大きく改善する。
- merge reservation の capability interface を名前付きにし、base backend とは別の optional
  capability として明示するか。現状の anonymous interface は方向として正しいので、これは命名と
  可読性の問題である。
