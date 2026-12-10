# laravel-go らしい構成へのリアーキテクチャ計画

作成日: 2026-12-09。PR #158 の strangler migration を「導入済みの第一段階」とみなし、次は Laravel Go で最初から書いていたなら自然に出てくる構成へ寄せるための計画。固定軸は **古典的 SSR の MPA** と **モダンブラウザ機能の利用** だけ。Inertia/React への移行は目的ではない。

## 一次情報の再確認

この計画では次を直接参照した。

- `https://github.com/laravel/go` の v0.3.0 skeleton（clone して `AGENTS.md` / `.agents/skills/` / `bootstrap/` / `routes/` / `handlers/` / `services/` を確認）
- `go.laravel.com v0.3.0` module 同梱 docs（`structure.md`, `routing.md`, `handlers.md`, `services.md`, `views.md`, `testing.md` など）
- skeleton 同梱 skills（特に `writing-laravel-go-apps`）

skeleton skill が明示する方向は、現行 PR #158 の実装よりかなり進んでいる。

- application code は `internal/` ではなく repository root 側の `bootstrap/`, `routes/`, `handlers/`, `models/`, `services/`, `resources/` に置く。
- route table は constructor の中に埋めず、`routes/web.go` などの route file に分ける。
- handler は resource ごとの package に分け、基本は package-level function の `Index/Create/Store/Show/Edit/Update/Destroy` にする。
- 1 resource の custom verb を増やすより、sub-resource handler package を作る。
- handler は薄く保ち、複雑な domain operation は `actions/`、shared dependency は `services/` へ寄せる。
- framework API は version-matched docs だけを見る。

一方で現行コードは `internal/laravelapp` に routing, handler structs, validation, rendering, SSE, git operation orchestration, compatibility adapter が同居している。これは migration を安全に進めるためには有効だったが、Laravel Go アプリとしての自然な形ではない。

## 現行構成のずれ

| 領域 | 現行 | Laravel Go らしい方向 |
| --- | --- | --- |
| application wiring | `internal/laravelapp/app.go` が route 定義・依存注入・middleware・error render を全部持つ | `bootstrap/app.go` は options/wiring、`routes/web.go` は route 定義だけ |
| handler | `Workspaces` / `Issues` / `Discussions` / `Pulls` などの struct method が巨大ファイルに集約 | `handlers/issues`, `handlers/discussions`, `handlers/pulls` のような resource package。状態は持たず薄い関数 |
| 依存 | constructor で store/repo/hub を handler struct へ注入 | `services.From(r)` 経由で shared service を引く。domain operation は `actions/` へ分離 |
| views | `internal/laravelapp/resources/views` | `resources/views` + `resources/resources.go` |
| browser legacy | fallback がまだ shell/static/API/compatibility を担う | browser surface は Laravel ownership。legacy は API/static adapter か削除対象として明示 |
| persistence/auth | 実験段階の判断として legacy store ownership | cost を外して再検討。model/auth/session migration を設計する |
| tests | `internal/laravelapp` 内の大型 `httptest` 中心 | route/feature oracle は維持しつつ、`tests/` または resource 近傍の小さい feature test へ整理 |

## 再検討する既存判断

cost を考慮しない方針が明示されたため、次の決定は固定扱いしない。

1. **Laravel ORM/model を使わない判断** — timestamp conversion と transaction ownership の課題は残るが、schema conversion plan を含めて再設計する。少なくとも read model / write model のどこが model に向くかを resource ごとに評価する。
2. **users/sessions/password hash を legacy store に残す判断** — Laravel session/auth を authoritative にした場合の migration path を検討する。password hash conversion と既存 cookie/session compatibility は別々に扱う。
3. **JSON API を Laravel へ移さない判断** — browser MPA のリアーキテクチャが先。ただし greenfield 相当を目指すなら `/api/v1` compatibility adapter の存続期間を明示し、長期的には `routes/api.go` へ寄せるかを再判断する。
4. **`/static/` を stdlib ownership に残す判断** — embedded exact-path asset contract は価値があるので即時撤回はしない。Laravel 側で薄く route 化するか、static file server を framework の外に残すかは bootstrap 分離後に再評価する。

## 目標構成

即座に全てをこの形へ移すのではなく、移行後の北極星として置く。

```text
bootstrap/
  app.go                  # laravel.Options の組み立て、middleware、views、errors、services
routes/
  web.go                  # browser SSR routes
  api.go                  # 将来的な JSON API ownership の移行先候補
handlers/
  workspaces/             # resource CRUD + fragment/event endpoint
  labels/
  auth/
  shell/
  preview/
  issues/
  discussions/
  pulls/
actions/
  issues.go               # handler/job/command から再利用する domain operation
  discussions.go
  pulls.go
services/
  services.go             # store/repo/hub/legacy compatibility 等の wiring と services.From
resources/
  resources.go
  views/
    layouts/...
    issues/...
    discussions/...
    pulls/...
tests/                    # 必要になったものから feature test を移す。機械的な全面移動はしない
internal/
  store/                  # 移行完了までは persistence implementation
  api/                    # 移行完了までは JSON API implementation
  gitrepo/                # git-backed pull request infrastructure
  web/                    # legacy fallback/static/compat の残存部分
```

`internal/` を残すこと自体は問題ではない。problem は Laravel application code 全体が `internal/laravelapp` に閉じた monolith になっていることで、persistence/infrastructure を `internal` に残すこととは分けて考える。

## 段階計画

### Phase 1: skeleton layout への構造移行

目的は behavior を変えずに見通しを変えること。

1. `bootstrap` / `routes` / `handlers` / `resources` / `services` の受け皿を作る。
2. `internal/laravelapp/app.go` から route table を `routes/web.go` へ移す。
3. middleware/error rendering/view funcs/app construction を `bootstrap` へ移す。
4. views を root `resources/views` へ移し、storybook の disk-backed base path を更新する。
5. 既存テストが通ることを確認し、この段階では store/auth/static/API ownership を変えない。

### Phase 2: resource-oriented handlers

1. workspaces/auth/shell/preview/labels など小さい resource から `handlers/<resource>` へ分ける。
2. issues/discussions/pulls は file 分割ではなく package 分割を行う。custom verb に見えるものは sub-resource 相当として意味を整理する。
3. form input structs と validation rules は handler package 内へ集約する。
4. shared response helper や partial form helper は domain から独立したものだけ support 的な package へ移し、何でも入る `helpers` は作らない。

### Phase 3: services/actions

1. store/repo/hub を `services` 経由で取得できるようにし、handler constructor struct を段階的に消す。
2. issue/discussion comment mutation、moderation、pull merge/repair-pin/status transition の multi-step operation を `actions` へ切り出す。
3. `services.New` が env/app だけで完結する形に近づける。cmd/zatudan の起動処理との責務分担もここで見直す。

### Phase 4: legacy browser fallback の解体

1. browser HTML の残存 ownership が static/API/compatibility redirect/error fallback だけか inventory する。
2. workspaceless compatibility redirect は明示 route として残し、legacy wildcard の役割を縮小する。
3. legacy renderer/template/story のうち browser production path で不要なものを削除する。
4. static assets と styled fallback 404 の最終 owner を決める。

### Phase 5: persistence/auth の本格再設計

1. timestamp column を wall-clock datetime と lease token/monotonic value に分類し、schema conversion matrix を作る。
2. optimistic concurrency、moderation state machine、merge reservation、changes table atomic write、CLI cross-process watch を Laravel model/query builder/transaction でどう表すか設計する。
3. users/sessions/password hash/API tokens の authoritative owner を決める。
4. migration は forward-only 方針に合わせ、既存 DB conversion と fresh DB schema の両方を検証する。

### Phase 6: API/test/storybook の整理

1. `/api/v1` compatibility を保つか、Laravel API routes へ移すかを CLI contract 込みで再判断する。
2. 大型 `app_test.go` を resource ごとの feature test へ分割し、framework behavior 自体のテストは減らす。
3. storybook の compiled host boundary がまだ必要か、resources/handlers 分離後の import graph で再評価する。
4. minigo/x/storybook の不足や迂回は別ドキュメントへ継続記録する。

## このリアーキテクチャで変えないもの

- classic SSR / MPA。Inertia/React は導入しない。
- no-JS で全 mutation が動く PRG。
- `X-Partial` fragment、SSE invalidation hint、View Transitions、Speculation Rules などのモダンブラウザ機能を使った progressive enhancement。
- CLI/API compatibility を無断で壊さないこと。移行する場合も wire contract の後方互換を先に固定する。

## 進め方

各 Phase は小さい commit に分け、少なくとも Phase 1/2 の構造移行では behavior unchanged を保つ。form validation、fragment、SSE、CSRF、error page、storybook の既存 oracle を壊した場合は構造移行ではなく behavior change として明示する。

## 実装ログ: Phase 1 layout 分離（2026-12-09）

最初の構造 commit として、Laravel view を root `resources/views` + `resources/resources.go` へ移し、storybook の disk-backed view loader は repository root を base path にした。続いて `internal/laravelapp/app.go` を解体し、application wiring は `bootstrap/`、route table は `routes/web.go` へ移した。production server と storybook constructor は `bootstrap.New*` / `bootstrap.FrontController` を使う。

この段階では handler 本体はまだ `internal/laravelapp` に残る。`internal/laravelapp.Handlers` と `NewHandlers` は resource package 分割までの transitional composition type で、最終形ではない。既存の browser contract test は external test package へ変えて `bootstrap` 経由で front controller を組み立てるようにし、template helper など package-internal の unit test だけ internal test へ分けた。これにより大型 oracle test が旧 constructor ではなく新しい bootstrap/routes 構成を直接検証する。

## 実装ログ: 小さい resource package 分離（2026-12-09）

`workspaces`、`auth`、`shell`、`preview`、`labels` を root `handlers/<resource>/` へ移した。各 package は narrow な `Store` interface と `New(...)` constructor を持ち、route table からは同じ method を参照する。upstream の最終形である package-level CRUD function + `services.From` にはまだ到達していないが、依存方向を resource package → shared support package に限定できたため、次の services/actions 導入で constructor composition を外しやすくなった。

分離で見えた共有責務は catch-all helper ではなく support package へ分けた。`support/layout` は layout model と session user resolution、`support/i18n` は legacy locale middleware/state、`support/apperror` は localized error page rendering、`support/partial` は `X-Partial` validation form contract、`support/workspace` は canonical workspace redirect/error mapping、`support/crossorigin` は session CSRF を外した endpoint の cross-origin check を持つ。`internal/laravelapp` に残る大きい resource は当面これらを直接使い、monolith 側に同じ実装を残さない。

落とし穴として、resource 移動前は `workspacePage` や session user resolution が「workspaces resource の helper」に見えても、実際には auth/issues/discussions/pulls/errors 全体の layout primitive だった。ファイル単位で移す前に、埋め込み model とエラー描画の owner を先に分けないと compile error の波及が大きい。

## 実装ログ: 大きい resource package 分離（2026-12-09）

`issues`、`discussions`、`pulls` も root `handlers/<resource>/` へ移し、`internal/laravelapp` の production code は composition、legacy compatibility redirect、template funcs、storybook registration だけになった。pull file diff の package-internal test も `handlers/pulls` へ移した。

この分離でさらに見えた共有 primitive は `support/pager`（ページネーション）、`support/draft`（markdown editor の draft cleanup cookie）、`support/comments`（comment edit/delete view model と input validation）、`support/viewdata`（fragment へ渡す ad-hoc template data）へ移した。`issues.comment_edit` / `issues.comment_delete` の view を issue flat comment・discussion thread/reply・pull comment が共有しているため、view model だけは resource package に閉じ込めず support に置く。textarea validation も同じ contract だったので共有し、discussion 固有の thread target などは resource 側に残す。

まだ upstream 推奨の形には残差がある。custom operation は `UpdateStatus`、`StoreComment`、`HideThread` のような resource handler の custom method で、sub-resource package の CRUD action には分かれていない。また constructor injection を `services.From` 経由へ変えていないため、handler も package-level function ではなく `Handlers` struct method のままである。次の Phase で services/actions を導入しながら、この命名と境界を upstream 寄りに削る。

## 実装ログ: services.From と package-level action 表面（2026-12-09）

root `services/` を導入し、`bootstrap` が `laravel.BuildServices` 経由で legacy store、pull git repo、event hub を application services として登録するようにした。`Store` は resource package の narrow interface を寄せ集めた union interface で、Laravel model/ORM へ移るまでの transitional boundary である。`services.New` が起動時の dependency closure を受け取る形は upstream skeleton より不自然だが、現段階では SQLite store/git repo/hub の owner が `cmd/zatudan` に残るための移行措置である。

routes は workspaces/auth/shell/preview/labels/issues/discussions/pulls について、struct method ではなく `handlers/<resource>.Index` / `.Store` / `.Show` などの package-level action を参照するようになった。内部実装はまだ private な handler struct を request ごとに組み立てる transitional な形だが、route table から constructor injection は外せた。`Store` という名前は CRUD action `Store` と衝突するため、resource package の narrow persistence interface は `Persistence` に renamed した。これは upstream の「repository を乱造しない」という意図とは別に、action namespace を守る改名である。

残差は custom verb の sub-resource 分割と、private handler struct を消す action 抽出。特に comment mutation、moderation、pull merge/status/repair-pin は store update + event publish + fragment response が絡むので、`actions/` へ切り出す対象として扱う。

## 実装ログ: pull mutation の actions 抽出（2026-12-09）

pull close/repair-pin/merge の git + DB reservation + pin 更新を `actions/pulls.go` へ移した。handler は HTTP input、localized error mapping、confirmation page の再描画だけを持ち、domain operation は `services.From(r)` で得た store/repo を action へ渡す形になった。reopen は単一 store call のため handler に残す。

ここで重要な pitfall として、merge のエラーは git merge failure だけでなく reservation/MarkMerged の store error も返る。action 抽出で error path をまとめると、従来 `pullError` で localized conflict page へ写像していた `ErrMergeInProgress` などを framework default の 500 に落としやすい。HTTP 写像は action へ移さず、handler 側で store error と git conflict/dirty/concurrent update を分けて扱う必要がある。また repair-pin は open PR の `RevParse` 失敗を 500 ではなく「修復不能」の conflict として扱う legacy contract だった。

## 実装ログ: pull/label mutation の sub-resource 化（2026-12-09）

`POST /pulls/{id}/status`、`/repair-pin`、`/merge` を `handlers/pullstatus`、`handlers/pullpinrepairs`、`handlers/pullmerges` の CRUD action へ移し、`handlers/pulls` から custom verb の `UpdateStatus` / `RepairPin` / `Merge` を外した。merge confirmation は resource 的には merge の作成フォームなので `pullmerges.Create`、merge 実行は `pullmerges.Store` とした。label archive/restore も wire contract は維持したまま `handlers/labelarchives.Store` へ移した。

この分割で pull 固有の localized error mapping が複数 package から必要になったため、`support/pullerror` に置いた。`support` が増えすぎないかは注意点だが、これは shared value object/helper ではなく pull domain の error presentation contract なので upstream の support 配置に沿う。pull merge page は workspace-scoped ではないため、workspace nav だけ `workspace.LookupDefault` で解決する。従来の pull list/detail も同じ helper に寄せられると重複を減らせる。

## 実装ログ: composition boundary の整理（2026-12-09）

`internal/laravelapp` に残っていた transitional composition (`Handlers`, `AppStore`, `PullRepo` alias) を外した。workspace-less compatibility redirect は `handlers/compatibility`、template funcs は `support/viewfuncs` に移し、`bootstrap` は `services.Store` / `services.PullRepo` を直接受け取る。`handlers/pulls.PullRepo` も重複定義ではなく `services.PullRepo` の alias にした。

これにより `internal/laravelapp` の production code は storybook source-interpretation 用の `story_pages.go` だけになり、browser app の route handler は root `handlers/`、wiring は `bootstrap/`、application services は `services/` という upstream skeleton に近い依存方向になった。`story_pages.go` は minigo/x/storybook の compiled host boundary の都合で残っているため、storybook 整理 Phase で移動可否を再評価する。

## 実装ログ: legacy fallback の browser route 遮断（2026-12-09）

production の strangler fallback は `web.New` ではなく `web.NewFallback` を使うようにした。`NewFallback` では `/w/{workspace}/issues` などの browser HTML route を mux に登録せず、owner を static assets、JSON API compatibility、styled 404 に限定する。workspace-less `/issues` / `/discussions` compatibility redirect は既に `handlers/compatibility` の明示 Laravel route が持つため、fallback mux 側の legacy redirect も production path では不要になった。

full browser handler `web.New` は classic implementation と classic storybook corpus のために残す。これは production fallback を薄くする判断であり、classic renderer/template/story を削除する判断ではない。残る論点は、classic corpus を長期的に production package から分けるか、storybook/test-only artifact として扱うかである。

## 実装ログ: Laravel story source lane の分離（2026-12-09）

`internal/laravelapp/story_pages.go` を `stories/laravel/` へ移した。このファイルは application implementation ではなく、minigo/x/storybook が source interpretation する thin story layer なので、compiled host boundary (`internal/laravelstory`) や browser contract test とは別 lane として置く。`internal/laravelapp` には production code が残らず、storybook コマンドと UI iteration docs は `stories/laravel` を参照する。

classic lane は `internal/web` の implementation と story が同居したままである。Laravel lane だけ先に分離できたのは、story が既に renderer/template ではなく compiled host への薄い facade だったためである。

## 実装ログ: browser contract test を tests/feature へ移動（2026-12-09）

`internal/laravelapp` に残っていた external browser contract test を `tests/feature/` へ移し、`internal/laravelapp` 自体を削除した。これは大型 `app_test.go` の責務分割ではなく、まず application code と test の居所を upstream skeleton に合わせる mechanical move である。残る test 整理では resource ごとのファイル分割と、framework behavior 自体を検証している部分の削減を行う。

## 実装ログ: 小さい resource の constructor 除去（2026-12-09）

`handlers/workspaces`、`handlers/auth`、`handlers/labels` から transitional な `Handlers` struct、constructor、package-level wrapper を除いた。route action は `services.From(r)` から narrow persistence interface を満たす store を直接取得し、package-level function として完結する。SSE を持つ workspaces も request ごとの struct を介さず `services.From(r).Hub` を使う。

これで shell/preview を含む小さい resource は upstream 推奨の package-level action に揃った。`issues`、`discussions`、`pulls` はまだ同じ transitional shape が残るが、小さい resource で compile error が限定的であることを確認できたため、同じ方針で段階的に削る。

## 実装ログ: issue status の sub-resource 化（2026-12-09）

`/w/{workspace}/issues/{id}/status` を `handlers/issuestatus.Store` へ移した。canonical workspace redirect を含む issue route model の解決は `support/issueload` に寄せ、`handlers/issues` の detail page と sub-resource で共有する。status update 自体は単一 store call のため action 抽出せず、HTTP validation と `X-Partial` response だけを handler に残す。

`issue_article` fragment は comments/session user を参照しないため、partial response では detail page 全体ではなく issue/workspace だけの view data を渡す。共有 loader は HTML rendering model ではなく route model の owner であり、view model の肥大化を避ける意図がある。

## 実装ログ: issue comments の sub-resource 化（2026-12-09）

issue の flat comment create/edit/update/delete confirmation/delete を `handlers/issuecomments`、hide/unhide を `handlers/issuecommenthides` へ移した。hide は visibility sub-resource の `Store`、unhide は `Destroy` として扱い、legacy URL は変えない。comment route model は `support/issueload.LoadComment` に集約し、workspace 外 issue への mutation は canonical redirect ではなく 404 にする従来 contract を保つ。

create の `X-Partial` invalid form は detail page の `issue_comment_form` fragment を返すため、sub-resource 側でも issue + comments を load する。これは domain operation が複雑だからではなく、SSR fragment を単一 template の partial として再利用するための HTTP rendering composition である。

## 実装ログ: persistence/auth 変換設計（2026-12-09）

Laravel ORM/model・auth/session を採用する前提の変換設計を `docs/sketch/ja/laravel-go-persistence-auth.md` に書いた。重要な確認結果は、Laravel SQLite driverが `time.Time` を UTC datetime textとして扱い integer unix timeを読まないこと、merge reservationの `merging_at` が wall clockではなく lease token兼用であること、Laravel authがbcrypt前提でargon2id PHC hashをbulk conversionできないことである。

設計の要点は、integer/datetimeの dual-writeを避けて legacy storeの SQLite encodingを先に datetime textへ揃え、merge reservationは tokenとexpiryへ分離し、passwordは login-time migration、browser sessionは `laravel_sessions` table + bridge middlewareで移行するもの。これは persistence implementation の大きな方向転換なので `docs/ja/decisions.md` にも記録した。

## 実装ログ: pull comment edit/delete/hide の sub-resource 化（2026-12-09）

pull comment の edit/delete/hide/unhide を `handlers/pullcomments` と `handlers/pullcommenthides` へ分け、route model解決を `support/pullload` に置いた。pull merge側の重複していた default workspace + pull解決も同じ helperへ寄せた。これで pull のcomment lifecycleは parent resourceの custom verbではなく nested sub-resourceとして扱える。

comment作成は diff anchor validationが git files range/snippet生成と detail page再描画に依存するため、まだ parent `handlers/pulls` と `pulls/files` 側に残る。次は create側で必要な git-dependent compositionを action/helperへ切り出せば、`pullcomments.Store` へ移せる。

## 実装ログ: pull comment 作成の sub-resource 化（2026-12-09）

pull comment 作成も `handlers/pullcomments.Store` へ移し、diff anchor validationに必要な revision range 計算を `support/pullgit` へ切り出した。invalid form partial が使う template fieldは `PR` / `CommentDraft` / `User` だけなので、作成失敗時に commits/merge/pin state を再計算する必要はない。これは従来 `detailPage` 経由で余分に実行されていた git log/merge check/pin check を減らす小さな副次効果がある。

これで pull comment lifecycleは `pullcomments` / `pullcommenthides` に揃った。parent `handlers/pulls` に残るのは core CRUD/detail/list/files/eventsで、custom verbのcomment操作はなくなった。

## 実装ログ: discussion posts/replies の sub-resource 化（2026-12-09）

discussion の nested post lifecycleを parent `handlers/discussions` から分けた。thread edit/deleteは `handlers/discussionthreads`、reply edit/deleteは `handlers/discussionreplies`、hide/unhideはそれぞれ `discussionthreadhides` / `discussionreplyhides`、post/reply作成は `discussionposts`、answer markerは `discussionanswers` が持つ。canonical workspace解決と nested route model解決は `support/discussionload` に寄せ、parent detail側も同じ loaderを使う。

answer endpointは既存wire contractが `/comments/{cid}/answer` で、`cid` 実体は thread idという命名の歪みを残している。互換性を断って `/threads/{tid}/answer` へ寄せるかは別判断にする。少なくともhandler ownershipは sub-resource化できた。

## 実装ログ: pull files の read-only sub-resource 化（2026-12-09）

`/pulls/{id}/files` を `handlers/pullfiles.Index` へ分けた。diff split/anchorの内部テストも同じ packageへ移動し、parent `handlers/pulls` は core CRUD/detail/fragments/eventsだけになった。filesは state mutationではないが独立した nested pageなので、upstreamの flat sub-resource 方針では parentに残さないほうが自然である。

## 実装ログ: 大きい resource の constructor 除去（2026-12-09）

issues/discussions/pulls の custom verb整理が終わったため、handler package化のTODOは完了とした。あわせて外部から使われていない exported constructor を外し、request時に `services.From` から組み立てる内部 dependencies は private typeにした。core CRUD/fragments/eventsのメソッド分割自体はまだ残るが、routesから見える形は upstream と同じ package-level CRUD action に揃っている。

## 実装ログ: pull comment anchor action と services/actions 境界（2026-12-09）

pull comment作成の diff anchor validation/snippet snapshot を `actions.BuildPRComment` へ移した。ここは git revision解決、changed-files validation、left/right側の snapshot SHA選択、snippet取得が絡む noisy multi-step operationなので upstreamの action guidanceに合う。一方、comment edit/delete/hide や discussion post lifecycle は現行store内で atomicに完結する single persistence mutationであり、handlerから薄い action へ移すだけの層は作らない。

`cmd/zatudan` 起動処理も見直し、現段階では SQLite store/git repo/hub の construction を cmd に残す判断にした。これらは Laravel servicesというより strangler期間の infrastructure composition rootで、API/static fallbackや seed/watch 起動にも必要である。persistence/model移行後に legacy storeが消えれば自然に縮小する。以上をもって services/actions導入TODOは完了とし、残りの abstraction整理は persistence/auth再設計側で扱う。

## 実装ログ: feature test の resource 分割（2026-12-09）

4000行あった `tests/feature/app_test.go` を resource 単位の `shell_workspaces_labels_test.go`、`auth_test.go`、`issues_test.go`、`discussions_test.go`、`stale_validation_test.go` へ分け、共通の server/client/CSRF helper は `helpers_test.go` に残した。Goのtestは同一package内でhelperを共有できるため、移動だけで済み import は goimportsで再解決した。`pulls_test.go` や `discussion_detail_test.go` は既に分かれていたので触らない。

## 実装ログ: merge reservation token/expiry 分離（2026-12-09）

persistence/auth設計の最初の実装 slice として、pull merge reservationを legacy schema v8 で `merge_token` + `merge_expires_at DATETIME` へ分けた。tokenは random int64で、expiryはUTC SQLite datetime textである。既存 `merging_at` は後方互換のため残るが、新しい読み書きは参照しない。active lease判定は start time基準の nanosecond比較ではなく expiry基準になり、ownership equalityはdatetime precisionの影響を受けない。

この過程で、modernc.org/sqliteが `DATETIME` 宣言列を `time.Time` で返し、`sql.NullString` scanでは Laravel/SQLite形式と異なる文字列化になることを確認した。`internal/store/nullSQLiteTime` は time.Time/string/[]byte を正規化する小さい scannerで、今後の timestamp migrationでも使う基盤になる。pitfallは `docs/ja/pitfalls.md` に記録した。

## 実装ログ: business timestamp の datetime text 正規化（2026-12-09）

legacy schema v9 として、sessions 以外の business timestamp (`workspaces/users/api_tokens/issues/comments/discussions/discussion_threads/discussion_comments/changes/pull_requests/pr_comments`) を integer unix seconds から UTC SQLite datetime text へ変換した。fresh schema は `DATETIME` declaration、既存 DB は `datetime(col, 'unixepoch')` による data migrationで、NULLを保つ。legacy `sessions.created_at/expires_at` は Laravel session移行まで integerのまま残す。

reader/writer も同じ encodingへ揃えた。`nullSQLiteTime` は upstream `go.laravel.com/db/values.go` の `sqliteTimeLayouts` と同じ layout setを読み、fresh DBで modernc.org/sqliteが `DATETIME` declaration列を `time.Time` で返す場合と、migration済みの INTEGER declaration列が textを返す場合の両方を吸収する。transition確認用に integer legacy値も読めるが、write pathは `sqliteNow()` / `formatSQLiteTime` のtextのみへ統一した。backdate fixtureもtext化し、integer/text mixed dataを ordering testへ持ち込まないようにした。

ここで upstream source cloneを読んだ確認が効いた。LaravelのSQLite時間scanは driverの返す `time.Time` だけでなく textもdecodeするため、既存 table declarationを rebuildせず data encodingだけ先に正規化する順序で十分である。逆に Laravel driverが `_time_format=sqlite` を使う点や、`DATETIME` declarationで `sql.NullString` scanがRFC3339風文字列化になる点は自前 store側で吸収が必要だった。

## 実装ログ: Laravel sqlite connection と database session table（2026-12-09）

Laravel側の sqlite driverを初めて applicationへ配線し、`zatudan -db` と同じ SQLite fileを `DatabaseURL` として bootstrapへ明示注入する形にした。最初の Laravel-owned tableは `laravel_sessions` で、legacy authの `sessions` tableと衝突させない。現時点で Laravel sessionへ載るのは CSRF/flashだけであり、browser loginはまだ legacy opaque token sessionである。

upstreamでは migrationは `migrate` commandが実行するもので、server startupの自動実行ではない。一方 zatudanは `store.Open` 以来 database初期化を自動化しているため、bootstrap構築直後に `db.Migrator` を走らせ、`zatudan init` も同じ migrationを通すことにした。これにより init reportに `laravel_sessions` と Laravelの `migrations` tableが現れる。`session.CreateTable` が `cfg.Session.Table` を app-scoped configから読む点はpitfallとして記録した。

feature testの既定 serverは file DB + Laravel database sessionを使う構成へ寄せ、validation redirect-back後に `laravel_sessions` rowが残ることを直接確認するtestを追加した。large markdown flashを cookieへ入れないという以前の判断は維持しつつ、memory-onlyではなく SQLiteへ永続化する土台ができた。なお Laravel cookie encryption keyはまだ bootごとの random keyなので、login sessionを Laravel authへ移す前に persistent key設計が必要である。

## 実装ログ: password hash の login-time migration 準備（2026-12-09）

legacy schema v10 として `users` tableを rebuildし、`password_hash`（legacy Argon2id PHC、nullable）と `password`（Laravel compatible bcrypt、nullable）を分けた。SQLiteでは既存列の `NOT NULL` を緩められないため table rebuildになり、`users` を参照する child table があるので `PRAGMA foreign_keys=OFF` の dedicated connection migrationを使う。`AUTOINCREMENT` の `sqlite_sequence` もコピーし、全 row を削除した users tableでも id再利用を防ぐ。

新規 user は cost 12の `$2y$` bcryptで `password` に入る。login は `password` があればbcrypt、なければlegacy Argon2idで検証し、成功時にbcryptへ書き換えてlegacy hashを消す。bcryptは72バイトまでしか表現できないため、72バイトを超える既存 password は loginを通すが migrationしない。新規 register validation は従来の256 rune上限を撤回し、Laravelの `hash.Password` と同じく72バイト上限に寄せた。`rule.Max(72)` は Unicode character数を数えるだけで不十分な点に注意が必要である。

このsliceはまだ Laravel `auth.Session` へ login stateを載せていない。browser loginは legacy opaque token cookie/session tableのままで、次は persistent key設計と Laravel auth session への橋渡しである。

## 実装ログ: Laravel auth session への橋渡し（2026-12-09）

`models.User` を追加し、legacy schema v11で `users.remember_token` を nullable columnとして足した。`password` は移行期間 nullableなので Laravel modelでも `*string`にし、`AuthPassword` は nilを empty hashとして扱う。upstreamが要求する `json:"-"` を password/remember tokenへ付けた。

bootstrap の web middleware に `auth.Session[models.User]{Username:"name"}` を追加し、その後ろで `support/authbridge.LegacySession` が legacy opaque token cookieを Laravel sessionへ一度だけ upgradeする。bridge は legacy storeで session userを解決し、同じ idの `models.User` を `auth.Login` へ渡し、legacy session row削除と legacy cookie失効を行う。これにより既存 browserは再loginなしで移行できる。login/register response はまだ legacy cookieを発行するため、最初の redirect先 requestで bridge が効く段階的構成である。

`APP_KEY` 問題も先に解決した。`APP_KEY` envを最優先とし、未設定なら `<db>.key` を0600で作って再起動後も encrypted session cookieを読めるようにした。session lifetimeは legacy parityで30日、cookie自体は browser session (`ExpireOnClose=true`) にした。stateless redirect/preview/compatibility/fallback routeでは `StartSession` がないため `auth.Session` と bridgeを両方 excludeする必要がある。generic middleware typeでも `Without` は concrete type一致なので、`auth.Session[models.User]{}` と `authbridge.LegacySession{}` を両方列挙する。

## 実装ログ: login/register/logout の Laravel session 直接化（2026-12-09）

login/register は legacy `CreateSession` を呼ばず、credential verification/user creation後に同じ users tableを `model.Find[models.User]` で読み直して `auth.Login` する。logout は `auth.Logout` に移し、legacy cookieが残っていれば best-effortで row削除とcookie失効も行う。これで新規login stateは `zatudan_laravel_session` + `laravel_sessions` tableにだけ乗り、legacy opaque `session` は authbridge経由の読み捨て移行対象になった。

ここで重要なのは `auth.Login` に渡す userを store.Userから手組みしないことである。bcrypt済み userに nil passwordを持つ modelを渡すと password fingerprintが空になり、次requestでDBから読んだ modelと不一致になって sessionが即invalidateされる。必ず `model.Find` で `password` columnを含む実体を渡す。

logout routeは tokenless same-origin form互換のため ValidateCSRFToken を外しているが、authbridgeは除外する。bridgeが cross-origin checkより先に legacy session migration writeを行うと、tokenless logoutの威胁模型を歪めるためである。永続keyについては server restart後も同じ `<db>.key` でcookieを復号し、DB内 `laravel_sessions` rowから userが見えることをfeature testで確認した。error rendererも Laravel `auth.ID` から userを引き、通常画面と同じ shell headerを保つ。

## 実装ログ: author/layout/error の user resolution を Laravel auth へ寄せる（2026-12-09）

login state を直接 Laravel session に移した後も、layout/error/pull create は legacy cookieを読み直していた。authbridgeが先に legacy sessionを Laravel sessionへ upgradeするため、通常のmigrated routeではこの fallbackは unreachableに近く、二重の認証経路になっていた。`models.CurrentUser` を guard未設定でも nil を返す application helperにし、layout/error renderer/pull create authorは Laravel authだけを見るようにした。

これにより resource handlerの narrow store interfaceから `SessionUser` を外せる。legacy `sessions` を読む本番側の残りは、移行期間middlewareの `authbridge` と logout時 cleanupだけである。legacy tableはまだ読み捨て移行用に残すが、表示・author attributionのsystem of recordではなくなった。

## 実装ログ: legacy store と Laravel DB の pool 統一（2026-12-09）

これまで `store.Open` が modernc sqlite poolを開き、Laravel側は同じ fileへ別 poolを開いていた。readだけなら動くが、model write + `changes` hintを1 transactionに入れる段階で poolが別々では joinできない。`bootstrap.OpenDatabase` を導入し、Laravel sqlite driverの `*db.DB` を先に開いて、その `Pool()` へ legacy storeを `store.FromDB` で載せる構成に変えた。`laravel.Options.DB` へ同じ handleを渡すため、session/model/store raw SQLは少なくとも同じ poolを共有する。

まだ transaction ownership自体は移っていない。legacy store methodsは `*sql.DB` から自分で `BeginTx` するため、Laravel `db.Transaction` のcallback ctxへ自動的には joinしない。次のresource migrationでは write methodごとに `db.Transaction` へ寄せ、mutationと `changes` insertを同じctxで完了させる必要がある。close ownershipは Laravel `App.Close` も同じ DBを閉じるため二重closeになりうるが、database/sqlの `Close` はidempotentであり、composition rootでは appを先に閉じる順にしている。

## 実装ログ: users の browser read/write を Laravel model action へ移す（2026-12-09）

`models.User` に `db:"password_hash"` 付きの legacy hash fieldを足し、register/login は `actions/accounts.go` を使うようにした。`CreateUser` は `model.Create`、login時の Argon2id→bcrypt移行は `model.Update` で `password` 設定と `password_hash` NULL化を行う。handlerが行っていた `model.Find` の読み直しは不要になり、`auth.Login` には actionが返す hash込みmodelをそのまま渡す。

users tableには `changes` hintがなく、他resourceとのwrite transactionもないため、shared pool整備後の最初のmodel write対象としては最も小さい。legacy storeの同名methodsは seed/test/legacy direct surfaceに残るが、production browser authでは呼ばれない。feature testでは Argon2id rowを直接入れて login後に `$2y$` bcryptへ移行すること、72バイト超過passwordが移行されずlegacy hashを残すことを確認した。

## 実装ログ: workspace mutation を Laravel transaction ownership へ移す（2026-12-09）

workspace create/delete は `actions/workspaces.go` へ移し、`model.Create`/`model.Delete` と `changes` insertを同じ `db.TransactionWithAttempts` callback ctxで実行するようにした。これで shared pool導入だけでは未解決だった transaction ownershipが、最初のresourceで実際に Laravel ctxへ移った。`changes` は domain eventではなく SSE invalidation hintのwrite-through logなので、framework event dispatchへ分けず `actions.RecordChange` を同じ transactionに入れる。

validation の slug uniquenessも legacy store lookupではなく `model.Unique[models.Workspace]()` へ寄せた。workspace read（list/count/delete confirmation）はまだ legacy store projectionで、API/CLI/legacy direct surfaceも legacy store methodsを使う。したがってこれは browser workspace mutationの vertical sliceであり、workspace persistence全体の移行完了ではない。

## 実装ログ: workspace read projection と storybook fixture DB（2026-12-09）

workspace list/delete confirmationのreadも legacy store queryから外し、`models.Workspace` に `Issues`/`Discussions` relationshipと `model:"count"` fieldを持たせて `WithCount` で読むようにした。template/layoutはまだ strangler期間の `store.Workspace` projectionを使うため、handler boundaryでlegacy型へ詰め替える。これは最終形ではなく、layout全体を model型へ寄せるまでのadapterである。

model readは `services.Store` interfaceを通らないため、storybookの interface fakeだけでは workspace pageをrenderできなくなった。storybook側は `sqlite::memory:` の Laravel/legacy shared poolを1つ作り、fixture workspace/issue/discussion rowsを実SQLとしてseedする。これは minigo/x/storybook 自体の欠陥ではなく、Laravel modelがinterface abstractionではなくcontextのDB connectionを読むことで生じる fixture boundaryの変更である。詳細は `docs/sketch/ja/storybook-with-minigo.md` に記録する。

## 実装ログ: label mutation と optimistic concurrency（2026-12-09）

label create/update/archive を `actions/labels.go` へ移した。createは同じ kind/scope/nameのarchived rowを復活させるlegacy semanticsを保ち、active duplicateだけを `ErrDuplicateLabel` にする。updateの `ExpectedVersion` は `model.Update` だけでは WHERE句へ残せないため、Laravel query builderの conditional update (`WHERE id AND version`) + `db.Raw("version + 1")` で実装し、0件時に row existenceを読み直して missingとversion conflictを分ける。

label mutationには `changes` hintがないため transactionは create/restoreや conditional writeのatomicityだけに使う。read/list/edit lookupはまだlegacy storeで、templateも `store.Label` のまま。feature testでは archived label復活、stale versionの409、concurrent write側の保持を確認した。

## 実装ログ: label read projection（2026-12-09）

label managementのlist/edit lookupも `models.Label` へ移し、shared (`workspace_id NULL`) と workspace scoped rowのunionは `WhereGroup(...WhereNull(...).OrWhere(...))` で読む。template/layoutはまだ `store.Label` projectionなので handler boundaryでlegacy型へ変換する。archive sub-resourceのscope checkも `model.Find` を使い、browser label managementからは label tableの legacy store read/writeがなくなった。残るlegacy参照は workspace lookup、issue/discussion側のlabel attachment、API/CLIである。

## 実装ログ: issue create（2026-12-09）

issue createを `actions.CreateIssue` へ移した。`model.Create` が `created_at`/`updated_at` を埋め、label link置換・ `issues/new` ・ `workspaces/edit` count hintを同じ transactionへ入れる。label linkはlegacy contractどおり silent filteringで、missing/archived/wrong-kind/out-of-scope idは `INSERT OR IGNORE ... SELECT` によって単に無視する。browser createはmodel化されたが、list/detail/edit/delete/commentはまだlegacy storeである。

## 実装ログ: issue mutations（2026-12-09）

issue update/delete/statusを `actions` のtransactionへ移した。updateは `db.Table` のconditional updateでversion predicateを残し、`version + 1` は `db.Raw` にする。deleteはcascadeに任せつつ detail/list/workspace-countのhintをtransaction内で記録する。statusは `CASE WHEN status != ?` を使い、no-op postで `updated_at` が進まないlegacy contractを保つ。これによりbrowser issue lifecycleのwrite側はmodel/action境界へ揃い、残るのはread projectionとcomment writeである。

## 実装ログ: issue comments write（2026-12-09）

issue comment create/edit/delete/hideを `actions` のtransactionへ移した。createは `models.Comment` を作り、issueの `updated_at` bumpと `issue/N` comment hintを同じtransactionへ入れる。editはversion predicateつきconditional updateで、本文が変わった時だけ `edited_at` を進める。hide/unhideは親issueのactivity timestampを進めないlegacy contractを保つ。この過程で `model.Create` がzero valueを明示INSERTし、schemaの `DEFAULT 1` を潰すことを確認したため、version列には `db:",default"` を付けた。label/issue/commentの初期version regression testも追加した。

## 実装ログ: issue read projection（2026-12-09）

browser issue list/detail/edit/delete/status/comment loadをLaravel model readへ移した。`models.Issue` は `author` belongs_toと `labels` belongs_to_manyを持ち、listではfilter用SQLだけlegacy contractを保ちつつprojectionとeager loadをframeworkへ寄せる。comment timelineも `With("author")` で読む。templateはまだlegacy DTOを要求するため `support/issueload` がmodel→legacy DTO変換を引き受ける。storybookのin-memory fixture storeはmodel queryへ効かないため、SQL fixtureにもlabelsとissue_labels linkを追加した。またdatabase未接続の `bootstrap.New` testがmodel readで500になることを確認し、markdown/detail-events testをshared database構築へ直した。

## 実装ログ: discussion mutations（2026-12-09）

discussion create/update/deleteを `actions` のtransactionへ移した。createはcategory存在確認、model insert、label link置換、list/workspace-count hintをatomicに行う。updateはversion predicateつきconditional updateで、qa以外へのcategory移動時にanswer markをclearし、必要ならdetail resync hintも同じtransactionへ入れる。deleteはdetail/list/workspace-count hintを記録し、threads/repliesはschema cascadeに任せる。browser discussion lifecycleのwrite側はmodel/action境界へ揃い、残るのはlist/detail/thread/reply/answer/moderationである。

## 実装ログ: discussion posts/answer write（2026-12-09）

discussion thread create、reply create、answer mark/unmarkを `actions` のtransactionへ移した。thread/reply作成はparent存在確認とdiscussion `updated_at` bump、detail hintをatomicに行う。replyのwrong-threadは `ErrInvalidThread` を保つ。answer markはqa category確認、前holderの読み取り、mark移動、discussion/list hintを一つのtransactionに入れる。partial responseのfragment DTOも `date.Now` ではなくmodelが返す `CreatedAt` を使うようにした。

## 実装ログ: discussion moderation write（2026-12-09）

discussion thread/reply edit/delete/hide/unhideを `actions` のtransactionへ移した。editはversion predicateつきconditional updateで、本文が変わった時だけ `edited_at` を進める。reply系のscopeは `(discussion, thread, reply)` chainを `EXISTS` で確認し、wrong-discussion/wrong-threadを404相当の `ErrNotFound` に保つ。thread deleteでanswerが消えた場合だけlist invalidationも追加するlegacy contractを保つ。これでbrowser discussion write側は一通りmodel/action境界へ揃い、残る中心はread projectionである。

## 実装ログ: discussion read projection（2026-12-09）

browser discussion list/detail/thread/reply loadをLaravel model readへ移した。`Discussion` はcategory/author/labels/threadsをrelationshipとして持ち、`answer_threads` filtered relationshipと `model:"exists=answer_threads"` aggregateでanswered状態を表す。detailではthreadsとreplies、それぞれのauthorまでnested eager loadし、template互換のlegacy DTOへは `support/discussionload` で変換する。listではcategory filterを `WhereRelationEq`、answered filterを `Has`/`DoesntHave` へ寄せた。storybook SQL fixtureにはdiscussion label link、threads、hidden replyを追加した。database未接続のmarkdown/detail-events testはissueと同じくshared database構築へ直した。

## 実装ログ: pull read projection（2026-12-09）

browser pull list/detail/files/comment fragments/edit lookupをLaravel model readへ移した。`models.PullRequest` は `pull_requests`、`models.PullComment` は `pr_comments` をexplicit table nameで指し、authorをeager loadする。`pr_id` はGo initialismの `PRID` から自動snake-caseすると `prid` になるため `db:"pr_id"` を明示した。comment route modelは全件scanではなく `(pr_id, id)` scoped queryへ変えた。pull feature test helperはdatabase未接続appを作れないためshared database構築へ揃え、storybook SQL fixtureにpull_requests/pr_commentsを追加した。

## 実装ログ: pull write/merge lifecycle（2026-12-09）

browser pull create/update、close/reopen、merge reservation/release/mark-merged、comment create/edit/delete/hideをLaravel transaction actionへ移した。PR作成時のgit pinはlegacy contractどおりDB commit後の外部副作用として残し、失敗時はrowを残したまま `ErrPinFailed` を返す。mergeはgit操作自体をtransactionに入れず、reservation取得→git merge→pin更新→status writeの順を保つ。deferred reservation releaseはrequest cancellationと切り離す必要があるが、`context.Background()` だけではLaravel DB bindingを失うため、`db.From(ctx).Context(background)` でconnectionだけを引き継ぐ形にした。

## 実装ログ: shared label read projection（2026-12-09）

label managementにだけあったmodel read helperを `support/labelload` へ抽出し、issue list filter、issue/discussion formのlabel選択肢もLaravel model readへ揃えた。`ListLabels` はbrowser handlerのlegacy interfaceから消え、残るlabelのlegacy store利用はAPI/CLI compatibility側だけになった。

## 実装ログ: workspace lookup と compatibility redirect の model 統合（2026-12-09）

workspace scoped browser handlerが個別に持っていた `WorkspaceBySlug` / `WorkspaceByID` / `ListWorkspaces` の narrow interfaceを撤去し、`support/workspace` のmodel-backed helperへ寄せた。`BySlug`/`ByID` は `WithCount` 付き、`RefBySlug` はcountなしのhot path用、`LookupDefault` はdefault workspace優先・なければ最初のworkspaceというlegacy semanticsを保つ。`issueload`/`discussionload`/`pullload` からは store parameterを消し、browser handlerがread model解決のたびに `services.Store` を組み立てる形はなくなった。現状 browser側で `services.From(r).Store` に直接触れるのは legacy auth bridge/migration関連だけである。

workspaceless compatibility redirectも `handlers/compatibility` 内で `model.Find` / `workspace.ByID` / `workspace.LookupDefault` を使うようにした。upstream `docs/lifecycle.md` どおり kernelはapplicationをrequest contextへ載せ、`web.WrapHandler` もstandard handlerへ同じ underlying requestを渡すため、`route.Handle` 配下のstandard handlerでは `r.Context()` がLaravel model queryへ使える。legacy fallback APIは通常のrouteでは同じkernel contextを引き継ぐが、trailing slashをlegacyへ直接回すouter wrapperやdirect mount、CLI local modeではその前提がないため、workspace lookupのlegacy store利用はAPI/CLI側だけに残る。

## 実装ログ: workspace API/CLI boundary の model/action 化（2026-12-09）

JSON APIのworkspace read/writeもproductionではLaravel model/actionへ移した。`internal/api` はkernel外からdirect mountされうるlegacy packageなので、`api.New` は `*db.DB` を明示依存として受け取り、workspace操作だけ `database.Context(r.Context())` へbindする。`web.WithDatabase` 経由でserver binaryのfallbackへ同じpoolを渡すため、trailing slash用outer wrapperがLaravel kernelを bypassしてもmodel queryがpanicしない。database未注入のstandalone classic fallbackだけは従来どおりlegacy storeへ落とす移行用分岐である。

CLI local modeも `store.Open` ではなくLaravel sqlite driverでpoolを開き、`store.FromDB` でlegacy resource backendと共有する。workspace scope解決は `workspace.RefBySlug`、workspace list/create/deleteはmodel helper/actionを使う `localBackend` wrapperへ寄せた。issue/discussion/pullの本体操作はまだlegacy storeだが、workspaceそのもののsystem of recordはbrowser/API/CLIで揃った。API testではlegacy workspace methodsだけを失敗させるspy storeを入れ、bound databaseがある限りそれらへfall backしないことを固定した。

## 実装ログ: remember-me login（2026-12-09）

login formに `remember` checkboxを追加し、成功時は `auth.Login(..., form.Remember)` へ渡すようにした。checked browserはframework標準どおり400日のencrypted `remember_web` cookieを受け取り、session cookieがなくても次requestで再認証される。logout時のdevice-wide失効はframework guardがremember token rotation/forget cookieで担うため、アプリ側の追加実装はしない。

単一checkboxはunchecked時にbrowserが何もsubmitしないため、Laravel template guideどおり `remember=0` hidden inputを前置し、redirect-back old inputでもuncheckedがcheckedへ戻らない形にした。validation失敗後のremember保持と、sessionなしでremember cookieだけを送った再認証をfeature testで固定した。login page自体のstorybook coverageがなかったため、Laravel laneにlogin print storyも追加した。

## 実装ログ: issue/label read の API/CLI 共有（2026-12-09）

`support/issueload` / `support/labelload` の read helperは `*web.Request` ではなく `context.Context` を受け取る形へ寄せた。Laravel handlerでは requestそのものがcontextを満たすため呼び出し側は変わらず、kernel外のJSON APIやCLI local modeでは `database.Context(ctx)` を渡せる。これにより issue list/detail/markdown/comment read、label name resolution/visible label readをbrowserと同じmodel projectionへ統一した。

production APIはdatabase bindingがある限りlegacy issue/label readへ落ちないことをspy store testで固定した。CLI local modeも `localBackend` がworkspace idを保持し、issue list/view/comment/label readを同じhelperへ寄せた。write側はまだlegacy storeで、read modelとlegacy writeが同じSQLite poolを使う段階的移行である。

## 実装ログ: issue/comment write の API/CLI 共有（2026-12-09）

issue create/patch/status/deleteとissue comment create/edit/delete/hide/unhideを、production APIとCLI local modeでも `actions` のtransactionへ寄せた。API patchだけはbrowserのfull updateと意味が違うため、`actions.PatchIssue` として `COALESCE` partial update、workspace scope、version predicate、label link置換、`changes` hintをlegacy contractどおり独立実装した。APIはdatabase bindingがある限りlegacy writeへ落ちないことをspy store testで固定し、CLI local modeもscope確認だけmodel readで行ってから同じactionを呼ぶ。

これでissue/commentはbrowser/API/CLIの主要read/writeが Laravel model/action 境界へ揃った。当時残っていたlegacy store依存はdiscussion/pull系、label writeのAPI/CLI側、API token、legacy session、classic comparison corpusだった。

## 実装ログ: discussion read/write の API/CLI 共有（2026-12-09）

`support/discussionload` のlist/category/detail/thread/reply read helperを `context.Context` 基盤へ揃え、production APIとCLI local modeもbrowserと同じmodel projectionへ寄せた。detail readはdiscussion本体、threads、replies、authorまでnested eager loadし、API/CLIではworkspace scopeを `DetailInWorkspace` / `DiscussionInWorkspace` で確認する。

write側は既存 `actions` を再利用し、discussion create/update/delete、thread/reply create/edit/delete/hide/unhide、answer mark/unmarkまでproduction APIとCLI local modeでLaravel transactionへ統一した。API spy testでdatabase bindingがある限りlegacy discussion methodsへ落ちないことを固定した。この過程でmoderation endpoint側に残っていた `GetDiscussion` の直接利用がspy testで検出できたので、scope解決もmodel read helperへ揃えた。

なお bare schemaだけでは discussion_categories seed rowが入らないため、API model testではcategory fixtureを明示insertする。seed dataをschema初期化と混ぜない現行構造の制約であり、test fixture側で吸収する。

## 実装ログ: pull read/write の API/CLI 共有（2026-12-09）

`support/pullload` のlist/detail/comment read helperを `context.Context` 基盤へ揃え、production APIとCLI local modeもbrowserと同じmodel projectionへ寄せた。write側はpull create/update/delete、close/reopen、comment create/edit/delete/hide/unhideを既存 `actions` へ統一し、merge reservation/release/recordも公開action経由にした。git操作本体は従来どおりtransaction外の副作用で、DB上の予約と最終status writeだけをLaravel transactionへ載せる。

API spy testでは実git repoを使い、database bindingがある限りlegacy pull methodsへfall backしないことをcreate/list/patch/comment moderation/close/reopen/merge/deleteまで通して固定した。この過程で、CLI local merge用の予約methodが `localBackend` の狭い `Backend` interface埋め込みではpromoteされず、type assertionへ届かない設計上の欠陥を確認した。予約・解放・mark-mergedを明示methodとして実装し、legacy store経由ではなくLaravel actionへ直接載せた。

これでissue/discussion/pullの主要read/writeはbrowser/API/CLIで Laravel model/action 境界へ揃った。残るproduction persistenceのlegacy依存はlabel write、API token、legacy session、classic comparison corpusである。

## 実装ログ: label write の API/CLI 共有（2026-12-09）

production APIのlabel create/update/archiveとCLI local modeのcreate/archiveを既存 `actions/labels.go` へ寄せた。readは既に `support/labelload` 経由だったため、scope rule（shared masterは全workspace、workspace rowは自workspaceのみ）だけをAPI/CLIそれぞれのboundaryで保つ。API spy testでもlegacy label methodsへfall backしないことを固定した。

これでworkspace/issue/discussion/pull/labelの主要read/writeはbrowser/API/CLIでmodel/action境界へ揃った。残るproduction persistenceのlegacy依存はAPI token、legacy session、classic comparison corpusである。

## 実装ログ: API token persistence の action 化（2026-12-09）

per-user API tokenのissue/list/revoke/resolve/startup detectionを `actions/api_tokens.go` へ移した。token idはplaintextではなくSHA-256 hashのstring primary keyなので、int id前提のmodelへ無理に寄せず、Laravel query builder/raw SQLでtoken rowを扱い、owner userだけ `models.User` で解決する。plaintext tokenはこれまでどおり発行時一度だけ返す。

production APIのbearer middlewareはdatabase bindingがある限り `actions.APITokenUser` を使い、standalone classic fallbackだけlegacy storeへ落とす。CLI local modeの `auth token` も `store.Open` ではなくLaravel sqlite connectionを開き、schema初期化だけ shared pool上の `store.FromDB` を通した後はtoken操作をactionへ寄せる。server startupの `HasAPITokens` も同じactionへ移した。API spy testはlegacy `APITokenUser` を失敗させたままuser tokenで200を確認し、CLI testはdefault `OpenTokenStore` が発行したtokenをlegacy store側からも解読できることを確認した。

これでproduction runtimeの主要なresource persistenceとAPI token persistenceは Laravel model/action/query-builder 境界へ揃った。残るlegacy persistenceはlegacy session/tableと、比較用に残しているclassic store/test corpusである。

## 実装ログ: production change watcher の action 化（2026-12-09）

server startupが使う `LatestChangeSeq` / `WatchChanges` / retention purge を `actions/changes.go` へ移した。mutation側の `RecordChange` は既にaction化済みだったが、watcherだけがlegacy store経由で残っていた。これでproduction runtimeの cross-process live-update 配線は publisher/watcherともLaravel DB context上のactionへ揃った。classic comparison store側の `WatchChanges` は比較 corpus用に残す。

watcherはresource CRUDではないのでmodelにせず、seq orderingとvolatile hintの性質をそのまま raw SQL/query helperで表す。polling loop自体もLaravel serviceやqueueへ寄せず、zatudanのsingle-process local serverという前提ではstartup goroutineのままにする。action testはlegacy schema初期化済みのLaravel sqlite connectionを直接開き、seq後のrowだけ読めること、purgeできること、commit済みrowがwatch publishされることを確認する。

## 実装ログ: master data seeding の database/seeders 化（2026-12-09）

server startupと `zatudan init` が毎回保証するdefault workspace/discussion categoriesを、legacy `Store.SeedMasterData` から root `database/seeders` の `EnsureMasterData` へ移した。upstream skeletonではseederが `database/seeders` に住むので、reference dataのownerとしてはactionsよりこちらが自然である。demo dataはmock dataでありopt-in `-seed`専用なので、まだlegacy store側に残す。

現状のlegacy schema DDL自体がinitial default workspaceを挿入するため、fresh DBではseederのworkspace insertは通常no-opである。seederの役割は「全workspaceを削除したあとでも他workspaceがない場合だけdefaultを復活させる」既存互換と、schema migrationが将来Laravel ownedへ移ったときのreference data ownerである。category seedingはtableが空のときだけ行う既存语义を保つ。

## 実装ログ: legacy session upgrade bridge の撤去（2026-12-09）

production browser authから `support/authbridge` を削除した。legacy `session` cookieをLaravel sessionへ自動昇格する設計はstrangler期間の利用者保護として入れたが、zatudanは未リリースのlocal appで、greenfieldでLaravel Goを使っていたら存在しない互換層である。userの「以前のdecisionsを撤回しても構いません」「自然にこうなるであろうコードに寄せて構いません」に従い、この決定を撤回した。legacy cookieは無効化せず単に認証へ使わず、logoutもlegacy rowを掃除しない。

feature testはlegacy sessionを作ってauthorを注入するのではなく、bcrypt userをseedして実際の `/login` formを通る形へ寄せた。新たな互換契約は `TestLegacySessionCookieDoesNotAuthenticate` で固定する。legacy `sessions` tableそのものはclassic comparison corpusとschema owner移行が残るためまだ削除しない。

## 実装ログ: legacy Store service の削除（2026-12-09）

browser handlersのpersistenceがmodel/action/query-builderへ移った結果、`services.From(r).Store` を読むproduction handlerがなくなった。そこでapplication service boundaryから legacy Store union interface自体を削除し、`services` はpull git repositoryとSSE hubだけを持つ形へ寄せた。bootstrap constructorもstoreを受け取らず、legacy fallback/APIがstoreを必要とする場合はinfrastructure composition側で直接captureする。

これはupstream skeletonの `services.New` に近い。serviceはframeworkへ登録する共有subsystemだけを持ち、persistenceはrequest contextのDB connectionとmodels/actionsが担う。server error page testもservice fakeでworkspaces listを失敗させる形をやめ、Laravel databaseを閉じた実際のpersistence failureで500 renderingを確認するようにした。storybookの大型fixtureStoreはSQL fixture移行後の残骸として残っているため、次のcleanup対象にする。

## 実装ログ: storybook fixtureStore の narrowing（2026-12-09）

`services.Store` union削除に追随し、storybook compiled hostに残っていた大型 in-memory fixture facadeを削った。storybookの表示データは既に `sqlite::memory:` へのSQL fixtureが正なので、fixtureStoreにはlive-update endpointをfixture IDへ限定するための4 lookup (`WorkspaceBySlug` / `GetPullRequest` / `GetIssueInWorkspace` / `GetDiscussion`) だけを残す。CRUD/filter/pagination/sessionのin-memory実装は重複かつ陳腐化していたため削除した。

これでstorybookのfakeは「route proxy対象かを決める narrow lookup」と「browser renderingの正であるSQL fixture」に分かれた。minigo側がJS storyのstateful interactionをどこまで解釈できるかは別問題として残る。

## 実装ログ: JSON API composition の bootstrap 分離（2026-12-09）

`web.NewFallback` から `/api/v1` mountを外し、production/testのinfrastructure側で `bootstrap.MountAPI` が `api.New(...)` へ先回しする形へ変えた。JSON APIのownerは従来判断通り `internal/api` のままだが、legacy browser fallbackのmuxがAPI ownerのように見える構造は解消した。これでfallbackはstatic assetsとstyled browser 404だけを持つ。full classic comparison corpus (`web.New`) では従来通り内部mountを残し、trailing-slash compatibilityを含むouter wrapperはAPIを含んだinfrastructure handlerへ委譲する。

feature helperもproductionと同じく `NewFallback + MountAPI` 構成へ揃えた。`/api/v1/workspaces` のmethod errorや malformed JSONを通る既存feature testが外部compositionを覆う。

## 実装ログ: static assets の resources/bootstrap 分離（2026-12-09）

`/static/` のembedded assetとcache/ETag/gzip/versioned import logicを `internal/web` から root `resources` へ移した。URL surface (`/static/<name>?v=<hash>`)、exact path allowlist、immutable cache、Speculation Rules media typeは変えない。productionでは `web.NewFallback` からも外し、`bootstrap.MountStatic` がAPIと同様にlegacy fallbackの前でserveする。full classic comparison corpus (`web.New`) だけは direct mount用に同じresources handlerを内部へ残す。

これでlegacy fallbackのbrowser面はstyled 404だけになった。外部mountでもsecurity headersが欠けないよう `MountStatic` はlegacyと同じdefense-in-depth header/Varyを付ける。storybookは FileServerでdisk assetをlive reloadする必要があるため、classic bookは `resources/static` を指す。single-book Makefile targetも `-static ../../resources/static` を明示する。

## 実装ログ: legacy browser fallback解体の完了判断（2026-12-09）

production compositionをinventoryすると、`web.NewFallback` に残るbrowser面はstyled 404だけになった。workspaceless compatibility redirectはLaravel handler、resource pageはLaravel routes、`/static`はresources/bootstrap、`/api/v1`はinternal/api/bootstrapへ分離済みである。したがってlegacy browser fallback解体タスクは完了とみなす。

classic `internal/web` のrenderer/template/storyはproduction fallbackとしてではなく、unified storybookのclassic laneとlegacy contract testのcomparison corpusとして残す。corpus自体の削除は別判断であり、Laravel自然構成への移行を阻害するものではなくなった。

## 実装ログ: shared master labels の seeder 化（2026-12-09）

`database/seeders.EnsureMasterData` は初期workspaceとdiscussion categoriesに加えて、shared master labels (`Bug` / `Documentation` / `Enhancement` / `Feature`) もidempotentに補う。既存rowがある場合はcolorやarchivedを上書きしない。legacy schema migrationの `defaultLabelsDDL` はcomparison corpusと旧DB migrationのためまだ残るが、productionのmaster data ownerはseeder側へ寄った。これで将来schema DDLからdata insertを外してもstartup/initの補完経路が残る。

## 実装ログ: storybook boundary / minigo gaps の inventory（2026-12-09）

`docs/sketch/ja/minigo-storybook-gaps.md` に x/storybook gapsを集約した。multi-book static export未対応、shared `/static/` first-match、`Book.Static` のcwd基準解決、compiled host boundary、read-only fixture、filter表示名の小さな不一致を確認した。zatudan側で必要な迂回は `applicationStaticDir` と narrow fixtureStoreだけで、これらはproduction構造を歪めない。storybook boundaryは現状のcompiled host + SQL fixture方針を維持する。

## 実装ログ: schema bootstrap baseline と legacy sessions drop（2026-12-09）

production schema bootstrapをLaravel migration ownershipへ寄せた。`bootstrap.OpenDatabase` はlegacy `store.FromDB` の自動migrationを直接使わず、`database/migrations.SchemaBaseline` を `db.Migrator` で実行する。baseline自体は既存DB互換のためlegacy `user_version` chainへdelegateする `NoTransaction` migrationで、これによりfresh DB・既存DB・Laravel migration tableの記録が1経路に揃う。今後のschema変更はlegacy migration chainへ足さず、forward-only Laravel migrationとして追加する方針である。

この過程で重要なpitfallを確認した。`session.CreateTable` はmigration context内のapplication configを見てtable名を決めるため、`laravel.New` 前に全migrationを実行すると `laravel_sessions` ではなくdefault `sessions` を作り、legacy tableと衝突する。そこでOpenDatabaseではdomain baselineだけを実行し、framework/config依存migrationはapp construction後のstartup migrationに残す。

legacy `sessions` tableはproduction browser authから既に外れているため、`2026_12_09_000100_drop_legacy_sessions_table` でproduction schemaからdropする。classic comparison corpusは `store.Open`/`FromDB` 経由でtableをrepairでき、production側の `store.FromMigratedDB` はlegacy session sweepをしない。これでlegacy session table/schema bootstrapのproduction依存はかなり削れた。残るschema owner問題は、domain table DDLそのものがまだ `internal/store` のlegacy migration chainに住んでいる点である。

transaction/optimistic concurrency inventoryもあわせて確認した。issues/discussions/pulls/comments/workspacesのwrite actionは `db.TransactionWithAttempts` / `db.TransactionValueWithAttempts` 内でconditional updateと `RecordChange` を行い、label archiveだけはsingle writeなのでtransaction不要と判断する。pull mergeのgit subprocessだけは本質的にDB transaction外の副作用であり、DB側のreservation/status writeはtransaction化済みである。

## 実装ログ: legacy schema chain の root database 移動（2026-12-09）

squashed DDLと `user_version` v1–v11 migration chainを `internal/store/store.go` から root `database/legacyschema` へ移した。production Laravel baselineとclassic comparison corpusは同じfrozen baselineを共有するが、schema implementationはstore packageの所有物ではなくなった。migration内部を直接組み立てていたtestもlegacyschema packageへ移し、store testは `SchemaVersion` だけを確認する。

これによりdomain table DDLは `internal/store` の外へ出た。chain自体は互換baselineなので削除せず、今後のschema変更は `database/migrations` のforward-only Laravel migrationへ足す。`sessions` tableだけはproduction drop後もcomparison corpusが `EnsureLegacySessions` でrepairできる。残るpersistence寄りの大きなlegacy依存は、opt-in demo dataが `Store.SeedDemoData` に住んでいる点である。

## 実装ログ: demo data seeding の root database 移動（2026-12-09）

opt-in demo corpusを `internal/store/seed.go` から root `database/demoseed` へ移した。production startup/initは `database/seeders.EnsureDemoData` をLaravel database context経由で呼び、legacy storeの `SeedDemoData` methodを通らない。classic comparison corpusや既存store testのために `Store.SeedDemoData`/`SeedCategories` はthin wrapperとして残し、fixture SQLの複製は作らない。

demo corpusはissue/comment/discussion/thread/replyのnested fixtureと固定された相対timestampを持つ。Laravel factoryへ分解するとかえってseed dataの読みにくさが増すため、root database配下の明示的なSQL corpusとした。`database/seeders` のtestはLaravel context経由でdemo issue/discussion/demo userが入り、再実行しても件数が増えないことを確認する。feature test helperもproductionに合わせてlegacy `SeedMasterData` ではなく `EnsureMasterData` を使う。

これでproduction persistence/authの主要なlegacy store依存はcomparison/test boundaryを除いて解消した。`internal/store` はclassic renderer/API compatibility/test fixtureのcorpusとして残るが、production runtimeのbrowser/API/CLI/master/demo seeding/auth/session/write transactionの正ではなくなった。

## 実装ログ: database factories の導入（2026-12-09）

upstream skeletonに合わせて `database/factories` を追加し、User/Workspace/Issue/Comment/DiscussionCategory/Discussion/DiscussionThread/DiscussionComment/Label/PullRequest/PullCommentのfactoryを実装した。`factory.For` がchild model側のrelationship fieldを要求するため、Issue→Workspace、Comment→Issue、Discussion→Workspace、DiscussionThread→Discussion、DiscussionComment→Thread、Label→Workspace、PullComment→PullRequestの `belongs_to` fieldをmodelへ追加した。これらは `omitzero` のため未load時のJSON/API挙動は変えない。

factory testはworkspace/author/category/thread/pullの親graphが作られること、DB defaultのversionとtimestampが埋まることを確認する。zatudanはframeworkの `laraveltest` harnessではなくhttptest/bootstrap harnessを使っているため、direct test helperでは `factory.WithFaker` と `hash.MinRounds` でbcrypt costを落としたshared fakerをcontextへ入れる。seeder testの既存workspace作成もfactory経由へ変え、今後のLaravel側testでは生SQL/legacy store fixtureよりfactoryを優先する。

fixed demo corpusはfactory化しない。demo dataは読み合わせたいnested fixtureと固定相対timestampを持つため、前回判断通り `database/demoseed` の明示SQLを正にする。factoriesはtestや将来の柔軟なfixture生成の既定であり、deterministic seed/master dataの置き換えではない。

## 実装ログ: production API composition の store 非依存化（2026-12-09）

`internal/api` のconstructorを `NewLaravel` / `NewClassic` に分けた。production serverとfeature helperは `NewLaravel` を使い、legacy storeをAPIへ渡さない。`NewLaravel` はdatabase必須でstoreをnilにするため、model/action分岐をすり抜けてlegacy storeを呼ぶ事故はtestでpanicとして検出できる。database bound testにあった巨大なlegacy-store spyはcompile-time/constructor境界へ置き換わったため削除した。

classic standalone側は `NewClassic` を使う。full classic comparison corpus (`internal/web.New`) もこのconstructorへ寄せ、transitionalな `web.WithDatabase` を撤去した。これにより `/api/v1` のwire compatibilityは変えず、production compositionからlegacy store依存を1つ外せた。`internal/api` 自体はmachine-facing compatibility layerとして残る。

## 実装ログ: production bootstrap/legacy fallback の store 非依存化（2026-12-09）

`bootstrap.OpenDatabase` からlegacy `Store` constructionを取り除いた。production runtimeではbrowser/API/CLI/session/seedingが既にLaravel database/actionsへ移っていたため、bootstrapがstoreを組み立てる必要はなくなった。test fixtureやclassic comparison corpusが必要な場合だけ `store.FromMigratedDB`/`FromDB` で明示的にadapterを作る。

styled fallback 404についてもlegacy session lookupを止めた。fallback routeはstandard handlerのままbody parseを避けるが、session/auth middlewareは通し、`web.WithUserResolver` へ `handlers/compatibility.CurrentUser` を注入する。これによりLaravel login済みuserのheaderがunknown routeのstyled 404でも表示され、古いlegacy `session` cookieを持つrequestがdropped `sessions` tableを見て500になることもない。full classic appは従来通りlegacy sessionを解決する。

`zatudan init` の `ANALYZE`/schema listingもstore methodではなく `actions.AnalyzeDatabase`/`SchemaObjects` へ移した。production code pathからbootstrap経由のlegacy store依存がほぼ消え、残りの `internal/store` 利用はhandlers/actions/support内のdomain型・sentinel error・projectionとclassic comparison corpusに限られる。

## 実装ログ: production not-found error の sql.ErrNoRows 化（2026-12-09）

production actions/support handlersが返すmissing resource errorをlegacy `store.ErrNotFound` から `sql.ErrNoRows` へ寄せた。Laravel Goの `db.NotFoundError` 自体が `sql.ErrNoRows` にmatchするため、model readと手動のscope/optimistic-concurrency checkを同じerror kindで扱える。これによりproduction handlerはlegacy store packageをerror sentinelのためだけに参照しなくなり始めた。

`/api/v1` だけはclassic standaloneとproductionの両方をserveするcompatibility layerなので、mapping helperが `sql.ErrNoRows` と `store.ErrNotFound` の両方を受ける。classic branchがscope mismatch用に返すlegacy sentinelは残す。残りのversion conflictやdomain validation sentinelも同じ方針で、production ownerとclassic ownerを分けていく。

## 実装ログ: production domain sentinel error の actions 所有化（2026-12-09）

`sql.ErrNoRows` に続き、version conflict、duplicate label/slug/name/PR、invalid category/thread/hide reason/anchor/credentials、last workspace、pull transition/pin/merge-in-progressのsentinel errorをproduction `actions` 側へ移した。browser handlersとsupport/pullerrorはlegacy store errorではなくaction errorを見る。legacy `store.Err...` はclassic comparison implementationのfrozen contractとして残し、productionとのaliasは張らない。

`/api/v1` はproductionとclassic standaloneの両方をserveするため、HTTP status/field errorへのmappingだけdual checkにした。production pathsが誤ってlegacy storeへfallthroughした場合はerror mappingが外れるため、constructor分離と合わせて事故を検出しやすい。残る大きなlegacy依存はsentinel errorではなく、input/projection/wire-adjacentな `store` 型である。

## 実装ログ: workspace model の production 直利用（2026-12-09）

workspace縦切りでlegacy `store.Workspace` DTOをproduction browser/layout/supportから外した。`support/workspace` は `WithCount("issues", "discussions")` 付きの `models.Workspace` を返し、templateも `IssuesCount` / `DiscussionsCount` を直接参照する。`Legacy` conversion functionは消え、create inputは `actions.WorkspaceInput`、default slugは `models.DefaultWorkspaceSlug`、slug regexはhandler側validation所有になった。

`/api/v1` と `zatu` のbackend interfaceはまだlegacy wire/domain shapeなので、そこだけ明示的なadapterで `store.Workspace` へ戻す。これはproduction domainがlegacy typeに引きずられないための境界で、最終的にはAPI/CLI DTO側も別途分解する。markdown preview/viewfuncsもstore DTOではなくworkspace slugを受ける入口へ寄せた。

## 実装ログ: label model の production 直利用（2026-12-09）

label managementとform picker縦切りで `support/labelload` のlegacy conversionを外し、`models.Label` を直接返すようにした。shared labelのworkspaceはlegacy `0` ではなくDB通りnil pointerとして扱い、production template helperがnilをshared scopeへ翻訳する。label inputは `actions.LabelInput` へ移した。

`/api/v1` と `zatu` はまだ `store.Label` shapeを外部contract/backend interfaceに使うため、境界で明示的に変換する。一方issue/discussionにattachされたlabelはparent entity自体がまだlegacy projectionなので、`issueload`/`discussionload` のconversionは残る。次の大きな対象はIssue/Discussion entity projectionである。

## 実装ログ: user/API token metadata の production model 化（2026-12-09）

workspace/labelに続き、layout/error pageのcurrent userとtoken administrationをlegacy user projectionから外した。`layout.Resolve` は `models.CurrentUser` をそのまま保持し、error pageも同じ型を使う。未移行のentity projectionへauthorを埋める部分だけ `handlers/compatibility.LegacyUser` で変換するため、production layoutがlegacy user DTOに引きずられなくなった。

`actions/api_tokens` も `store.User` / `store.APIToken` へ依存しない。token lookupとuser lookupは `models.User`、token listingはactions-ownedのmetadata structを返す。`/api/v1` はactor idしか使わないためdatabase modeではlegacy conversionを増やさず、`zatu` のlocal backend interfaceがlegacy DTOを要求する部分だけadapterを置いた。次はIssue/Discussion entity projection本体か、CLI/APIのwire DTO分離のどちらか大きめの境界になる。

## 実装ログ: Issue entity projection の production model 化（2026-12-09）

Issue縦切りで `support/issueload` のlegacy conversionを外し、list/detail/comment readを `models.Issue` / `models.Comment` のまま返すようにした。template互換が必要だったmoderationだけ、modelのnullable timestampを `Hidden()`/`Edited()` methodへ翻訳し、`hidden_reason` pointerはview helperが処理する。comment作成後のpartial appendもlegacy DTOを組み立てず、action返却modelへcurrent userを載せる。

`/api/v1`・`zatu` local backend・既存markdown exporterはまだlegacy shapeを外部contractに持つため、新しい `internal/legacyconv` で明示変換する。これでsupport/handlersのproduction read pathから `store.Issue`/`store.Comment` が外れた。残っているissue周辺のlegacy依存はfilter/input/patch/status定数とexportのlegacy ownershipで、次はdiscussion entity projectionかinput/filter ownershipの分離になる。

## 実装ログ: Discussion entity projection の production model 化（2026-12-09）

Discussion縦切りで `support/discussionload` のlegacy conversionを外し、list/detail/thread/reply readをeager-load済みの `models.Discussion` graphのまま返すようにした。`answered` aggregateは `*bool` だとtemplateでfalseもtruthyになるためplain boolへ変え、thread/replyにも `Hidden()`/`Edited()` methodを足した。nested sliceはvalue sliceのまま扱い、部分的なfragment更新ではindexベースの選択でcopy逃逸を避ける。

`/api/v1`・`zatu` local backend・既存markdown exporterはlegacy shapeのままなので、`internal/legacyconv` にdiscussion conversionを追加した。production browser側はこれでIssue/Discussion双方のentity projectionからlegacy DTOが外れた。残る大きなlegacy依存はpull projection、issue/discussion input/filter/patch/status/constants、export ownershipである。

## 実装ログ: markdown export の production model 化（2026-12-09）

Issue/Discussion entity projectionの直利用に続き、markdown export本体もmodel projectionを受ける形へ変えた。browser endpointでは `internal/legacyconv` への逆変換がなくなり、production readからmarkdown生成までmodel graphのまま流れる。classic/API/CLI向けには `LegacyIssueMarkdown`/`LegacyDiscussionMarkdown` を用意し、frozen store shapeからの変換をexport package内のcompatibility wrapperへ閉じ込めた。

pull request exportはまだlegacy shapeを使うため、shared author/moderation helperだけstore側を逆変換している。次の大きな対象はpull projection、またはissue/discussion input/filter/patch/status constantsのproduction ownership化である。

## 実装ログ: Pull entity projection の production model 化（2026-12-09）

pull list/detail/conversation/files comment readを `support/pullload` のlegacy conversionから外し、eager-load済みの `models.PullRequest` / `models.PullComment` のまま返すようにした。`handlers/pulls`・`pullfiles`・`pullcomments`・`pullcommenthides`・`pullmerges`・`pullstatus`・`pullpinrepairs` はproduction modelを受け取り、`support/pullgit` もnullable SHAをmodel method経由で読む。merge/repair-pin/closeのgit-facing actionもlegacy DTOではなくproduction modelを受ける。

nullable columnはtemplateで誤解されないよう、model側に `Open()`、`Anchored()`、`Hidden()`、`Edited()`、`*Value()` accessorを足した。特に `DiffSnippet` はpointerのまま `{{if}}` に使うとempty stringでもtruthyなので、templateは `DiffSnippetValue` を参照する。`Path`/`Line`/`HiddenReason` も同じ方針でtemplate互換を保った。

`/api/v1`・`zatu` local backendは外部contractがfrozen `store` shapeのため、`internal/legacyconv` のpull conversionで明示的にlegacy DTOへ戻す。pull markdown export本体はmodel projectionをrenderし、classic/API/CLIからは `LegacyPullRequestMarkdown` wrapperを使う。これでentity readの大きなlegacy projectionはほぼ解消し、残る中心はissue/discussion input/filter/patch/status constantsのownershipである。

## 実装ログ: issue/discussion input/filter/patch/status constants の production ownership化（2026-12-09）

issue write input/patchとdiscussion write inputをlegacy `store` typeから `actions` のproduction typeへ移した。browser formは `actions.IssueInput`/`actions.DiscussionInput` を直接組み立て、issue status sub-resourceは `models.IssueStatusOpen/Closed` を見る。discussion format判定も `models.DiscussionFormatQA` へ寄せた。

list filterはread owner側へ移し、`support/issueload.ListFilter` と `support/discussionload.ListFilter` を導入した。issue search parserもproduction `support/issueload` へ移し、legacy `store.ParseIssueSearchQuery` はclassic comparison用のfrozen copyとして残す。pagination boundsはentityごとに複製せず `support/pager` に置いた。

`/api/v1` と `zatu` local backendは外部contractとしてlegacy input/filter/patchを保持するため、`internal/legacyconv` に逆方向のinput/filter conversionを追加した。production pathがlegacy typeへstructurally一致するだけの状態にはせず、境界の変換点を明示した。残る大きなlegacy依存はvalidation helper/limits、pull input/filter、legacy store implementation本体である。

## 実装ログ: upstream laravel/go の再確認（2026-12-09）

`laravel/go` working tree `b112e2d` と bundled skills、projectが依存する `go.laravel.com v0.3.0` のMarkdown docsをcloneして確認した。skeleton本体は最小のwelcome appだが、docs/skillが示すcanonical layoutはroot `bootstrap/`、`routes/`、`handlers/`、`models/`、`services/`、`database/factories/`、`resources/`、`tests/feature/` であり、このrepositoryが進めている配置と一致する。custom verbをresource handlerへ足さずsub-resource packageへ分ける方針、multi-step domain operationを `actions/` のplain functionへ出す方針、`services.From` でrequest scopedにdependencyへアクセスする方針もupstreamの記述どおりだった。

UI方向も確認した。skeleton defaultはInertia + Reactだが、`views.md` はserver-rendered HTML pagesを公式に扱い、named blockを `Response.Fragment` でrenderするpartial UI例もある。したがって古典的SSR/MPAとmodern browser featuresを固定軸にするこのrepositoryの方向は、Laravel Goのframework capabilityと矛盾しない。Inertia/Reactは採用しないが、それはupstream defaultではなくapp固有の選択として維持する。

upstreamにない intentional divergenceは変えない。SQLite/legacy schema compatibility、versioned `/api/v1`、`zatu` CLIのlegacy backend contract、classic comparison corpus、embedded exact-path static assets、X-Partial/SSE clientはこのapp固有の境界である。upstream patternに合わせるのはproduction application codeの配置とownershipであって、これらの互換boundaryを削ることではない。

## 実装ログ: pull input/filter/status constants の production ownership化（2026-12-09）

pull entity projectionのmodel化に続き、pull create/update inputとlist filterもlegacy `store` typeから外した。browser formは `actions.PullInput`、list readは `support/pullload.ListFilter` を直接使い、status判定とfilter defaultは `models.PullStatus*` を正にする。pagination boundsはissue/discussionと同じ `support/pager` へ揃えた。

`/api/v1` と `zatu` local backendはfrozen `store.PRInput`/`store.PRListFilter` を外部contractに保つため、`internal/legacyconv` に `PullInput`/`PullFilter` conversionを追加した。これで主要entityのbrowser read/write input/filterはproduction ownerへ移り、残るlegacy依存はvalidation helper/limits、pull comment/merge metadata input、classic comparison implementation本体である。

## 実装ログ: pull comment input/merge metadata の production ownership化（2026-12-09）

pull commentの入力型とmerge完了メタデータもlegacy `store` から切り離した。`actions.BuildPRComment`/`CreatePRComment` は `actions.PullCommentInput`、merge writeは `actions.PullMergeInfo` を受け取り、browser merge pathのgit timeoutも `actions.MergeGitTimeout` が持つ。これでpull browser workflowはentity projection、list filter、create/update input、review comment input、merge metadataまでproduction typeで閉じる。

`/api/v1` と `zatu` local backendは引き続きfrozen `store.PRCommentInput`/`store.PRMergeInfo` をwire/local backend contractに使い、`internal/legacyconv` で変換する。残る主要なlegacy依存はvalidation helper/limitsとclassic comparison implementation本体であり、次はvalidation ownershipをproduction側へ寄せる。

## 実装ログ: validation limits/moderation reasons の production ownership化（2026-12-09）

browser handlers、moderation actions、template funcsが参照していたlength limitsとhide reasonsを `support/inputlimits`/`support/moderation` へ移した。これによりproduction handler/action層から `internal/store` のvalidation constantsへの依存がほぼ消え、残る production package内のlegacy importはcompatibility bridge、label input/metadata、author DTO conversion boundaryに限定される。

`store.ValidateIssueInput` などのlegacy validation implementation自体はclassic/API/CLIのcontract ownerとして残した。production browserはLaravel Go validation rulesへconstantsを渡す構成なので、legacy validatorをproductionへ複写はしない。

## 実装ログ: production handler/support 内の残存 store import cleanup（2026-12-09）

label managementは `models.LabelKind*` を使うように揃え、template `authorName` helperは `internal/legacyconv.UserLike` 経由でmodel/legacy DTO両対応のconversionを行うようにした。`zatu` local backend側のuser conversionも同じhelperへ寄せた。

この時点でproduction `handlers/`/`support/` が直接 `internal/store` をimportするのはclassic routeを埋め込む `handlers/compatibility` のみである。残るlegacy中心はAPI/CLI wire contract、classic comparison implementation本体、およびstore validator/error vocabularyのcompatibility側である。

## 実装ログ: production service/bootstrap ownership — events hub（2026-12-09）

upstream `laravel/go` clone、bundled skills、`go.laravel.com v0.3.0` の `services.md` / `structure.md` / `events.md` を再確認した。`services.md` はstartup時に一度構築するshared in-process stateを `Services` に置き、`services.New` がdependency graphをvisibleに組み立てる方針なので、mutex付きin-process fan-outであるSSE invalidation hubはupstream patternにそのまま載る。一方でzatudanのhubは `changes` tableをwrite-through logとするSSE invalidation配送で、upstream `events/` + `listeners.All` + `event.Dispatch` のdomain event機構ではない。古典的SSR + SSE invalidationの固定軸を維持するため、framework event/listenerへは分離しない。

実装では `services.New` をupstreamと同じ2引数shapeへ戻し、`events.NewHub()` をそこで構築するようにした。bootstrap constructorsと `services.Dependencies` のvariadic hackを外し、test/storybookも外部からhubを渡さずapp-owned hubを `services.From(app.Context(...)).Hub` から取得する。`cmd/zatudan` はchanges watermarkだけを先に読み、Laravel app構築後にapplication scope経由でhubを取り `actions.WatchChanges` へ渡す。watermark取得からwatcher開始までのcommitはseq比較で拾えるため欠損しない。

pull git repoはこのsliceでservices.New constructionへ移さない判断を `docs/ja/decisions.md` に記録した。`-repo` flag、`-db`近傍auto-detect、`off`、explicit pathのstartup errorはzatudanのCLI startup contractで、errorを返せずenvだけを読むupstream `services.New` shapeへそのまま乗らない。accessは引き続き `services.From(r).Pulls` へ統一し、constructionだけcmd/bootstrap境界へ残す。

## 実装ログ: pull git repo interface ownership（2026-12-09）

events hubに続くpull repo側の整理では、constructionを無理に `services.New` へ移さず、interface ownershipだけupstreamのthin services方針へ寄せた。pull workflowが必要とするgit操作集合は新しい `internal/gitrepo.PullOperations` が持ち、`*gitrepo.Repo` がcompile-time assertionで満たす。`services.Services` はfield typeとして参照するだけになり、大きなinterface定義を `services/services.go` に置かない。

これに伴い、pull系actionsはgit operation interfaceのためだけに `services` をimportしなくなり、`actions -> internal/gitrepo` と `handlers -> services.From(r)` の依存方向が明確になった。`internal/api` はkernel外のcompatibility boundaryとして引き続きconcrete `*gitrepo.Repo` を受け取り、同じactionへinterface経由で渡す。constructionは `-repo`/`-db` のCLI startup contractを持つcmd/bootstrap境界に残り、このsliceでは `internal/gitrepo` の物理的なpackage位置は変えない。

## 実装ログ: production bootstrap dependency surface の調査（2026-12-09）

upstream skeleton `b112e2d` を `/home/ubuntu/repos/laravel-go` へcloneし直し、`bootstrap/app.go`、`services/services.go`、bundled `writing-laravel-go-apps` skill、`go.laravel.com v0.3.0` の `structure.md` / `services.md` / `configuration.md` / `logging.md` / framework sourceを読んだ。upstreamでは `bootstrap.Options()` がstatic wiringを持ち、loggerはframework config/envが構築し、app固有client/shared stateは `services.New(env, app)` へ集約される。static assetsは通常 `public/` + `App.BasePath` 側だが、このappのembedded exact-path `resources/static` はintentional divergenceなのでそのままにする。

現行依存方向を `go list` で確認すると、`cmd/zatudan` が `internal/api` / `internal/web` / `handlers/compatibility` / `services` を直接importしてfallback・API・static・hubを組み立てている。`bootstrap` は `resources` と `routes` を持つ一方、`Options` がlegacy handler/logger/database URL+poolの重複束を受ける。`routes/web.go` はpull有無とfallbackを受け、`internal/api` はLaravel production用とclassic comparison用でconstructorが分かれている。分類結果は `docs/ja/decisions.md` の「production bootstrap dependency surface の startup contract 分類」に記録し、Legacy/Logger/BasePathはbootstrapまたはstorybook内部へ寄せ、Database/Repo/API tokenだけをstartup contractとして残す方針にした。

## 実装ログ: logger injection の撤去（2026-12-09）

production constructorからlogger注入を外した。`NewWithLogger` を削除し、`New` / `NewWithDatabase` はframeworkがenv/configから構築するloggerを使う。storybookだけが必要とするdiscard loggerは `NewStorybook` 内で組み立て、`internal/laravelstory` は `io.Discard` や `slog` をimportしない。

このsliceではまだ `Dependencies` shape自体は残る。loggerだけは外部から設定できないunexported fieldへ落としてあり、最終的にはstartup overrideとstatic wiringを分ける `bootstrap.Options` 整理で除去する。

## 実装ログ: database dependency shape の統合（2026-12-09）

`bootstrap.Options` の入力から重複した `DatabaseURL` / `*db.DB` / `AppKey` を外し、`bootstrap.Database{URL, DB}` を単位にした。persistent app keyはconstructor内でdatabase URLから導き、database-backed session、migration driver、`Options.DB` も同じ単位から配線する。

ownershipはframework sourceに合わせてapp側へ寄せた。`NewWithDatabase` / `NewStorybook` が成功した後は `App.Close` がpoolをcloseするので、`cmd/zatudan` 本線と `initDB` 成功系では `database.Close` を重ねない。`initDB` でapp構築後のanalyze/schema inspectionに失敗した場合も `laravelApp.Close` を使う。appを作らないraw useとconstructor失敗時だけcaller closeを残す。`tests/feature` には移行期の重複closeが残り、500 testではdatabase close自体を障害注入に使っている点に注意する。

## 実装ログ: storybook BasePath の内部化（2026-12-09）

repository root探索を `internal/laravelstory` から `bootstrap` へ移した。通常の `NewStorybook` はbase path引数を取らず、bootstrap source位置とworking directory ancestorsから `resources/views` を持つrootを推定してdebug view loaderへ渡す。`internal/laravelstory` は `os` / `filepath` / `runtime` をimportせず、RenderPageもroot探索を持たない。

temp dirへcopyしたviewを読むdisk reload testだけは `NewStorybookWithBasePath` を使う。これは通常constructorとは別のtest overrideで、production startup contractにBasePathを復活させないための境界にする。

## 実装ログ: production legacy/API/static adapter composition の内部化（2026-12-09）

`bootstrap.NewServer` を追加し、production HTTP surfaceの組み立てをcmdからbootstrapへ移した。cmdは `ServerDependencies{Database, Repo, APIToken}` を渡すだけで、styled 404 fallback、`api.NewLaravel`、`MountAPI`、`MountStatic`、`FrontController` を個別にimport/configureしない。`api_tokens` 存在によるmount判定もdatabaseから導けるためcomposition内部へ移した。

通常のfeature serverとpull feature serverも `NewServer` 経由に寄せ、production compositionを直接検証する。merge failure/concurrent update testのようにbrowser pull serviceだけをstubへ差し替えるものは、低levelな `NewWithDatabase` + manual adapter compositionを残す。JSON APIがconcrete `*gitrepo.Repo` を要求する mismatch はこのslice時点では残り、`NewServer` が同じrepoをAPIと `gitrepo.PullOperations` serviceへbridgingしていた。

## 実装ログ: pull repository interface の API/browser 統合（2026-12-09）

`gitrepo.PullOperations` に `Unpin` を加え、`internal/api` constructorとhandlerをinterfaceベースへ替えた。これでbrowser serviceとJSON compatibility APIは同じabstractionを受け取り、`ServerDependencies.Repo` も `gitrepo.PullOperations` になった。`NewServer` 内のconcrete bridgeは削除した。

typed nilを避けるため、cmdとclassic web mountではnilでないconcrete repoだけをinterface変数へ入れる。API constructorとbootstrap constructorでも `*gitrepo.Repo` のtyped nilをnilへ正規化し、repo-less deploymentで `/api/v1/pulls*` やbrowser pull routesが誤ってmountされないようにした。この罠は既存pitfall記録とも一致する。

## 実装ログ: bootstrap.Options dependency surface の縮小（2026-12-09）

exported `bootstrap.Options` / `Dependencies` は外部使用がなく、migration用の公開dependency bagになっていたため非公開化した。内部配線は `startupDependencies{Legacy, Repo, Database}` だけを受け、storybook logger、persistent app key、debug/basePath configureは `constructorOverrides` 側へ分けた。これでframework optionsのstatic wiringとconstructor固有overrideが同じstructへ混ざらない。

production callerの公開contractは `ServerDependencies` + `NewServer` に寄った。`New` / `NewWithDatabase` はtest/comparisonとinit migration用の低level constructorとして残る。upstreamのno-argument `bootstrap.Options()` そのものには、legacy fallback injectionとpull route conditional registrationが残る限り到達できない。無理にno-arg化せず、この制約はdecisionsへ記録した。

## 実装ログ: production legacy type dependency の inventory（2026-12-09）

TODOが空になったため、次の対象としてproduction legacy type dependency narrowingを選び、upstream skeleton/skills/version-matched docsと `go list` dependency graphを再確認した。production `actions`/`services`/`models`/`database` は既に `internal/store` へ到達しない一方、markdown export compatibility wrapper、viewfuncsのauthor conversion、classic `internal/web` helper借用、styled fallback user shape、storybook fixture DTOの5系統が残っている。

分類結果は `docs/ja/decisions.md` の「production legacy type dependency の inventory と owner 分類」を正とする。browser SSRの表示/validation policyはproduction support側へ移し、`store.Validate*`・input/filter/entity DTO・classic persistence implementationは `/api/v1`/`zatu`/classic comparisonのfrozen contractとして残す。TODOにはexport wrapper分離、i18n/message catalog、markdown/form/auth/security helper、styled fallback、storybook fixtureのsliceを追加した。

## 実装ログ: legacy export wrapper の boundary 分離（2026-12-09）

markdown exportのcompatibility wrapperを `internal/export` から `internal/legacyconv` へ移した。`internal/export` はmodel projection専用になり、`internal/export -> internal/store` dependencyは消えた。API/CLI/classic browserは `legacyconv.IssueMarkdown` / `DiscussionMarkdown` / `PullRequestMarkdown` を呼び、legacy DTOからmodelへの変換をboundary packageへ集約する。

これで `handlers/{issues,discussions}` のexport経由のstore依存は切れ、残りはclassic helper借用による `internal/web` 経路だけになった。export側のtestはmodel fixtureを直接使い、legacy shapeのsmoke testは `internal/legacyconv` 側へ移した。

## 実装ログ: markdown/form/auth/security helper の production ownership化（2026-12-09）

markdown renderer/cache/issue-ref linkifyを `support/markdown` へ移し、classic `internal/web` はtemplate compatibility用のwrapperへ縮小した。production markdown previewとviewfuncsは `support/markdown` を直接呼び、`handlers/preview` から `internal/store` へのdependencyは消えた。

あわせて `MaxFormBytes` を `support/inputlimits`、auth bounds/delay/next URLを `support/authflow`、security header policyを `support/securityheaders` へ移した。classic `internal/web` は同じ値・policyをalias/delegateするだけで、production bootstrap/routes/handlersはhelper目的の `internal/web` importを外した。`go test ./...`、`go vet ./...`、gofmt、`make test-storybook` を通した。

## 実装ログ: production i18n/message catalog ownership化（2026-12-09）

message catalog、en/ja翻訳、message lookup、dynamic template funcs、JS dictionary、locale resolution/cookie、Accept-Language判定を `support/uimessages` へ移した。`internal/web` 側にはclassic renderer向けの薄いwrapper、store-shaped `authorName`、frozen `store.FieldError` のmessage conversionだけを残し、catalog本体は削除した。

production handler/supportは `uimessages` を直接使い、`support/viewfuncs` の `authorName` はlegacy conversionを通らずproduction modelを読む。この時点で `handlers/{issues,auth}`、`support/{viewfuncs,i18n}` から `internal/store` へのdependencyは消え、残りはstyled fallback user shapeを持つ `handlers/compatibility` 経由だけになった。`go test ./...`、`go vet ./...`、gofmt、`make test-storybook` を通した。

## 実装ログ: styled fallback の narrow production adapter化（2026-12-09）

production fallbackを `support/fallback.NotFoundHandler` へ移し、`bootstrap.NewServer` は `internal/web.NewFallback` と `compatibility.CurrentUser` を使わなくなった。adapterはLaravel production view/layoutを窄いstandard rendererで実行し、locale resolution、security headers、anonymous/current user headerを保つ。`handlers/compatibility` からfrozen `store.User` conversionを削除し、classic側の `WithUserResolver` も撤去した。

この時点で `routes` / `handlers/compatibility` / production `handlers` / `support` から `internal/store` へのdependencyは消えた。`bootstrap` に残るstore到達は `/api/v1` compatibility ownerである `internal/api` 経由だけで、styled fallbackやSSR helper由来ではない。残るTODOはstorybook fixtureのlegacy DTO利用である。対象test、compat/trailing slash/current user fallback test、`go test ./...`、`go vet ./...`、gofmt、`make test-storybook` を通した。

## 実装ログ: storybook fixture の production model ownership化（2026-12-09）

Laravel storybookのworkspace/category/issue/discussion/thread/pull/comment/label fixtureを `internal/store` DTOから `models` shapeへ置き換えた。hide reasonは `support/moderation`、nullable relation/anchor/moderation fieldはpointerを保つfixtureにし、route claim lookupはstore互換を装わない `fixtureIndex` へ改名・縮小した。seeding SQLの形は変えず、production model vocabularyだけを正にした。

これでproduction legacy type dependency narrowingの子sliceは完了した。production `handlers` / `support` / `routes` / `internal/laravelstory` から `internal/store` への直接依存はなく、残るbootstrap由来の到達は `/api/v1` compatibility ownerである `internal/api` 経由に限定される。`go test ./...`、`go vet ./...`、gofmt、`make test-storybook` を通した。

## 実装ログ: API/CLI compatibility package boundary の inventory（2026-12-09）

production legacy type dependency narrowingが完了しTODOが空になったため、次の論理対象としてPhase 6のAPI/CLI整理を選んだ。`go list` と `internal/client`/`internal/cli` の参照を確認すると、client/output側はserver implementationではなくwire response DTOだけを必要としている。一方 `internal/api` はwire DTO、production adapter、classic store backendを1 packageに持ち、利用側までclassic persistenceへpackage-levelで到達させている。分類を `docs/ja/decisions.md` へ記録し、まずwire DTO ownership分離、続いてproduction/classic adapter分離、`routes/api.go` 化判断のsliceをTODOへ追加した。

## 実装ログ: JSON wire DTO ownership の分離（2026-12-09）

`Workspace`/`User`/`Moderation`/`Issue`/`Comment`/`Label`/`Discussion*`/`PullRequest`/`PRComment`/`PRCommit` のJSON response DTOを `internal/apiwire` へ移した。server側は `internal/api/wire.go` のaliasで既存conversion codeの名前を保ち、`internal/client` と `zatu` outputはwire packageを直接importする。wire JSON shapeとserver behaviorは変えていない。

`go list -deps ./internal/client` では `internal/api` server implementationへ到達しないことを確認した。`internal/client` 自体はlegacy `store.Store` interface implementationなのでstore依存は残り、それはこのsliceの対象外である。`go test ./...`、`go vet ./...`、gofmt、`make test-storybook` を通した。

## 実装ログ: workspace legacy contract vocabulary の抽出（2026-12-09）

production API implementationとclassic store adapterの分離へ入る前に、依存を再確認すると `internal/api` がlegacy entity/input/filter/error/validation vocabularyを `internal/store` から直接参照し、client/CLI backend interfaceも同じstore shapeを使っていた。upstream `writing-laravel-go-apps` skillとversion-matched `routing.md` / `handlers.md` / `errors.md` を確認し、machine compatibilityのfrozen vocabularyはproduction model/inputとは別ownerにできる一方、全resource一括抽出はadapter分離そのものより先に大きな書き換えになると判断した。方針を `docs/ja/decisions.md` の「legacy contract type owner は resource slice で抽出する」へ記録した。

最初のsliceとして `internal/legacycontract` を追加し、Workspace/WorkspaceInput、workspace validation、FieldError/FieldErrorsとerror code基盤、ErrDuplicateSlug/ErrLastWorkspace/DefaultWorkspaceSlugを移した。`internal/store` は同じ名前のalias/delegateを残すためclassic implementationと既存callerのbehaviorは変わらない。`internal/api` のworkspace scope/DTO/conversion、`internal/client` workspace conversion、`zatu workspace` input validation、CLI backend interfaceのworkspace methodはowner packageを直接参照する。

この時点では `internal/api` / `internal/client` / `internal/cli` は他resource vocabularyのため引き続き `internal/store` をimportする。workspace sliceは依存切断完了ではなく、adapter分離を小さく進めるためのtype owner確立である。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: label legacy contract vocabulary の抽出（2026-12-09）

Label/LabelInput、kind constants、ErrDuplicateLabel、label validationを `internal/legacycontract` へ移した。`internal/store` はalias/delegateを残し、classic persistence implementationと既存test/callerのbehaviorは変えない。API label endpoint、issue/discussion label resolution、client label conversion、CLI label commands/output、legacyconvのlabel conversionはowner packageを直接参照する。

このsliceで `internal/api/labels.go` と `internal/client/labels.go` はfile-levelでは `internal/store` をimportしなくなったが、package全体は他resource vocabularyを使うためstore依存は残る。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: shared account/moderation/error legacy contract vocabulary の抽出（2026-12-09）

issue/discussion/pull entityが共有するUser/APIToken/Moderation、hide reason vocabulary、ErrNotFound/ErrVersionConflict/ErrDuplicateName/ErrInvalidCredentials/ErrInvalidHideReasonを `internal/legacycontract` へ移した。`internal/store` は同じerror値とtype aliasを公開し続けるため、classic persistence implementation、error comparison、HTML/template互換は変わらない。error文字列はfrozen compatibilityなので `store:` prefixを保持した。

API bearer lookup/error mapping/moderation DTO、client error mapping/user/moderation conversion、CLI auth/output/hide reason validation、legacyconv conversionはowner packageを直接参照する。`internal/cli/auth.go` はfile-levelで `internal/store` importが不要になったが、CLI package全体はresource backendのためstore依存が残る。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: issue/comment legacy contract vocabulary の抽出（2026-12-09）

Issue/Comment、IssueInput/IssuePatch/ListFilter、status constants、pagination bounds、issue search parser、ValidateIssueInput/ValidateCommentBodyを `internal/legacycontract` へ移した。`internal/store` はtype aliasとdelegateを残し、classic persistence implementationと既存callerのbehaviorは変えない。search parserとpagination boundsはAPI query、CLI filter、classic storeの三方で共有されるfrozen vocabularyとしてowner package側へ置いた。

API issue/comment conversionとerror mapping、client issue conversionとpagination/error mapping、CLI issue commands/output、legacyconv conversionはowner packageを直接参照する。`internal/api/issues.go`、`internal/client/issues.go`、`internal/cli/issues.go` はfile-levelでは `internal/store` をimportしなくなった。package全体ではdiscussion/pull vocabularyが残るため依存切断は未完了である。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: discussion legacy contract vocabulary の抽出（2026-12-09）

Discussion/DiscussionCategory/DiscussionThread/DiscussionComment、DiscussionInput/DiscussionListFilter、category format constants、ErrInvalidCategory/ErrInvalidThread/ErrNotAnswerable、ValidateDiscussionInputを `internal/legacycontract` へ移した。`internal/store` はtype alias、error variable alias、validation delegateを残し、classic persistence implementationとfrozen error文字列は変えない。

API discussion/thread/reply conversionとerror mapping、client discussion conversion、CLI discussion commands/output、legacyconv conversionはowner packageを直接参照する。`internal/api/discussions.go`、`internal/api/comments.go`、`internal/client/discussions.go`、`internal/cli/discussions.go`、`internal/cli/output.go` はfile-levelでは `internal/store` をimportしなくなった。残るAPI/client/CLI/legacyconvのstore importはpull vocabulary、CLI backend interface、API Store interface由来である。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: pull legacy contract vocabulary の抽出（2026-12-09）

PullRequest/PRComment、PRInput/PRCommentInput/PRListFilter/PRMergeInfo、status constants、merge timeout、ErrDuplicatePR/ErrInvalidPRTransition/ErrMergeInProgress/ErrPinFailed/ErrSameRef/ErrInvalidAnchor、ValidatePullRequestInputを `internal/legacycontract` へ移した。`internal/store` はtype alias、error variable alias、validation delegateを残し、classic persistence implementationとfrozen error文字列は変えない。PR entityの `Open` / `Anchored` methodもowner typeへ移ったため、conversion layerとclassic storeで同じsemantic helperを共有する。

API pull conversion/error mapping/merge timeout、client pull conversion、CLI pull commands/output/backend interface、legacyconv conversionはowner packageを直接参照する。このsliceで `internal/api` / `internal/client` / `internal/legacyconv` はpackageとして `internal/store` をimportしなくなり、`go list -deps` でもstoreへ到達しないことを確認した。`internal/cli` だけがlocal modeでclassic storeを開くadapter責務のためstore依存を残す。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: workspace production API adapter の抽出（2026-12-09）

production adapter分離の最初のsliceとして、workspace list/show/create/deleteのLaravel implementationを `internal/laravelapi` へ移した。`internal/api` はworkspaceについて `database == nil` 分岐を持たず、narrow `workspaceBackend` interface経由でclassic backendまたはproduction adapterを呼ぶ。classic側は `*store.Store` がfrozen contractをそのまま満たすためwrapを増やさない。

この時点でworkspace以外のresourceとbearer token lookupは `internal/api` 内にproduction/classic分岐が残る。`go list -deps ./internal/api` が `internal/store` へ到達しないことは変わらない。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: issue/comment production API adapter の抽出（2026-12-09）

issue/comment list/detail/create/update/status/delete/comment moderationのLaravel implementationを `internal/laravelapi.Issues` へ移した。backend interfaceはclassic storeの既存method名とsignatureに合わせたため、`internal/api` ではissue/commentの `database == nil` 分岐が消え、classic backendは引き続きstoreを直接使う。production側だけが `support/issueload` / `actions` / `legacyconv` によるmodel projectionとfrozen DTO conversionを持つ。

scoped readはfrozen contractの `GetIssueInWorkspace` を使い、handler側のad-hocなworkspace comparisonを残さない。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: label production API adapter の抽出（2026-12-09）

label list/show/by-name/create/update/archiveのLaravel implementationを `internal/laravelapi.Labels` へ移した。issue/commentと同じくbackend interfaceはclassic storeのsignatureに合わせたため、`internal/api` ではlabelについて `database == nil` 分岐が消え、handlerはresource名を知るだけでproduction action/model loadを直接参照しない。

この移動で `internal/api` にあったmodel専用label conversion helperは `internal/laravelapi` 側へ寄り、server package内のproduction import surfaceも狭まった。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: discussion production API adapter の抽出（2026-12-09）

discussion/thread/replyのlist/detail/create/update/delete/post/reply/answer/moderationを `internal/laravelapi.Discussions` へ移した。detailやnested lookupはclassic store methodと1対1ではないため、backend interfaceはsemantic methodを持ち、classic側だけ `classicDiscussionBackend` がfrozen store callを合成する。production側は `discussionload` のscoped detail/thread/reply readを使い、従来のeager load形状を保つ。

これで `internal/api` のdiscussion handlerはproduction/classic分岐を持たず、workspace scope、validation、wire conversion、HTTP mappingだけを担当する。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: pull production API adapter の抽出（2026-12-09）

pull/commentのread/write、close/reopen、merge記録を `internal/laravelapi.Pulls` へ移した。production close/mergeはbrowser handlerと同じ `actions.ClosePull` / `actions.MergePull` を呼び、merge reservation、git merge、pin update、merged recordingをAPI handlerで再実装しないようにした。classic側はfrozen storeがpersistenceだけを持つため、`classicPullBackend` が従来のpin/merge orchestrationを合成する小さなadapterになった。

API handlerからpullの `database == nil` 分岐とmerge writeの直接orchestrationは消えた。diff、changed-file anchor validation、commit log、pin repairなどread-onlyまたはrepair用のgit accessはHTTP compatibility handlerの責務として残る。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: bearer token production API adapter の抽出（2026-12-09）

API token lookupを `internal/laravelapi.Tokens` へ移し、bearer middlewareはnarrow `tokenBackend` だけを呼ぶようにした。classic側はfrozen store methodがそのままinterfaceを満たすためwrapperを増やさない。これでworkspace/issue/label/discussion/pull/authのproduction adapter抽出がそろい、`internal/api` のrequest handling pathからproduction database direct referenceと `database == nil` resource分岐を除去した。

残る `*db.DB` は `NewLaravel` / `newHandler` でproduction adaptersをconstructするための境界だけである。`go test ./...`、`go vet ./...`、gofmt を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: /api/v1 canonical routing の routes/api.go 化（2026-12-09）

`routes/api.go` を追加し、production compositionでは `/api/v1` のcanonical requestをLaravel router上のAPI groupへ登録するようにした。`APIPrefix` は `/api/v1` で、middleware groupはupstream defaultどおりstatelessだが、実装はper-resource Laravel handlerへ分解せず、frozen wire contractを持つ `internal/api` standard handlerをexact prefixとsubtree wildcardへ `route.Handle` する形に留めた。これによりbody non-parse、custom JSON error envelope、bearer auth、wrong-method 405/`Allow` を既存contractのまま保つ。

kernelがtrailing slashを落とすため、trailing slash requestだけはouter stdlib compatibility pathに残した。credentialがない場合はAPI routeを登録しないfail-closed mountも維持する。feature testでmalformed JSONのfrozen error、canonical workspace list、trailing slash JSON 404を確認し、bootstrap testでcredentialなしのunmounted 404を確認した。`go test ./...`、`go vet ./...`、gofmtを通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: issues handler transitional dependencies の除去（2026-12-09）

`handlers/issues` から request ごとにprivate structを組み立てる `dependencies` / `handlersFrom` を除いた。route actionとprivate helperはどちらもpackage-level functionとなり、event hubだけを必要とするlist/detail SSE endpointが `services.From(r).Hub` を直接引く。action間の薄いforwarderも残さず、`Index` / `Store` / `DetailEvents` などのexported function自体がimplementationを持つ。

これは大型resourceをupstream Laravel Goのpackage-level action形へ寄せる最初のsliceである。`go test ./...`、`go vet ./...`、gofmt を通した。UI surface自体は変えていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: discussions handler transitional dependencies の除去（2026-12-09）

`handlers/discussions` からも `dependencies` / `handlersFrom` とexported actionの薄いforwarderを除いた。list/create/edit/delete側とdetail/fragment側の両方でpackage-level functionがimplementationを持ち、SSEのhubだけ `services.From(r).Hub` を直接参照する。detail fileはもともと `services` importを持たなかったため、detail SSE endpointのdependency取得に合わせて追加した。

exported route actionの名前とURL contractは変えず、private helperの呼び出しだけを関数へ平坦化した。`go test ./...`、`go vet ./...`、gofmt を通した。UI surface自体は変えていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: pulls handler transitional dependencies の除去（2026-12-09）

`handlers/pulls` からも `dependencies` / `handlersFrom` とexported actionの薄いforwarderを除いた。pullはissue/discussionよりgit repository serviceへの参照が多いため、form/create/store/detail helperでは `services.From(r).Pulls` をその関数内のlocal variableとして引き、SSEでは `services.From(r).Hub` を引く。requestごとのstateful structではなく、依存解決を使う関数へ閉じ込める形にした。

これで `handlers/` 配下から `dependencies` structと `handlersFrom` assemblingは消え、大きいresourceも小さいresourceと同じくpackage-level actionへ揃った。URL、fragment、validation、SSE contractは変えていない。`go test ./...`、`go vet ./...`、gofmt を通した。UI surface自体は変えていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: pull route registration の static wiring 化（2026-12-09）

`routes/web.go` から `pullsOn` conditional registrationを外し、pull系routeは常にtableへ登録する形へ変えた。optional git repoがない場合は `support/pullfeature.Enabled` middlewareが `services.From(r).Pulls == nil` を検知して404を返す。これによりroute fileはstartup booleanを受け取らず、upstream Laravel Goの静的route tableへ近づいた。

templateのpull nav判定もbootstrapから渡すbooleanではなく `services.From(ctx).Pulls` から導く。repoなしfeature testの `/pulls` `/pulls/new` `/pulls/1` `/pulls/1/files` `/pulls/1/merge` が404でnav linkが出ないこと、repoありのpull create/list oracleが通ることを確認した。`go test ./...`、`go vet ./...`、gofmt を通した。UI surface自体は変えていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: workspace-less compatibility redirect の stateless handler 化（2026-12-09）

`handlers/compatibility` からfallbackを保持するだけの `Handlers` structと `New` constructorを除いた。collection/sub-resource redirectはstandard handlerを返すpackage-level factoryになり、method/body forwardingのため従来どおり `route.Handle` へ登録する。`routes.Web` はtransitionalなcompat objectを受け取らず、narrow fallback handlerだけからfactoryを組み立てる。

bootstrap側では `compatibility.New` をconstructしなくなり、startup dependencyが1つ縮んだ。workspace-less GET redirect、POST 307/body non-parse、real workspace redirect、invalid resource fallbackのfeature testを通した。`go test ./...`、`go vet ./...`、gofmt を通した。UI surface自体は変えていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: production/test bootstrap constructor boundary の分離（2026-12-09）

upstream skeletonの `bootstrap.Options()` inventoryに合わせ、genericな `bootstrap.New` / `NewWithDatabase` を `NewComparison` / `NewComparisonWithDatabase` へrenameし、caller-supplied fallbackを持つconstructorがtest/comparison専用であることを名前で明示した。production startup dependency structからは `Legacy` fieldを外し、`NewServer` が組み立てたstyled/static infrastructure fallbackだけがproduction wiringへ入る。

この時点では内部実装の `options` がまだweb fallbackを受け取る。これはproduction infrastructure fallbackとclassic comparison fallbackを同じroute tableへ差し込むためで、production startup contractではなく内部compositionの残差として扱う。`cmd/zatudan init` はmigration/key side effectのためcomparison constructorを使う残差があり、次sliceで分離する。`go test ./bootstrap ./tests/feature ./internal/laravelstory ./cmd/zatudan` を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: init migration ownership の分離（2026-12-09）

`cmd/zatudan init` は `bootstrap.NewComparisonWithDatabase` を組み立てて migration side effectを得るのをやめ、`bootstrap.PrepareDatabase` を呼ぶ形へ変えた。`PrepareDatabase` はper-database app keyの存在保証とLaravel-owned migrationsの適用だけを行い、database pool ownershipはcallerに残る。initはAnalyze/SchemaObjects後に `database.Close` を直接行う。

この分離で、frameworkの `session.CreateTable` migration helperがapp contextのconfigを読み、contextなしでは既定 `sessions` tableを作ることが判明した。zatudanは `laravel_sessions` 固定なので、migration自体をexplicit table nameのDDLへ置き換え、app constructor経由とoperational preparation経由で同じ結果になるようにした。実 `go run ./cmd/zatudan -db <tmp>/app.db init` でschema/index reportと `.key` 生成を確認し、`go test ./bootstrap ./database/migrations ./cmd/zatudan` を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: production fallback wiring の静的化（2026-12-09）

production の `routes.Web` をupstreamと同じplain registration functionへ寄せ、constructorがfallback handlerを選んで渡す形をやめた。`resources.StaticHandler` はframework route化せず、exact-path stdlib contractを保ったまま `support/fallback.WithStatic` としてbrowser fallbackの前に静的合成する。app内styled 404は `fallback.NotFound()` を使い、request contextの `services.From` からpull repo有無を読むため、productionのpull nav表示をstartup boolで複製しない。Laravel service scopeを持たないouter trailing-slash compatibility pathだけは従来どおり `fallback.NotFoundHandler(bool)` を使う。

あわせて `newWithStartupDependencies` はroute registrationを受け取らずproduction `routes.Web`固定とし、caller-supplied fallbackを使うのは `NewComparison*` / storybook経由の `routes.WebWithFallback` だけにした。repoあり/なし両方のfallback nav、認証済みstyled 404、versioned static asset、stale version 404をfeature testで確認した。UI template/static asset自体は変更していないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: storybook constructor surface の narrowing（2026-12-09）

`NewStorybook` / `NewStorybookWithBasePath` からcaller-supplied fallback引数を外した。実際の利用は `internal/laravelstory` だけで、両方とも常に `http.NotFoundHandler()` を渡していた。UI fixtureはregistered application routeのrenderingを検証するもので、classic comparison fallback corpusをmountする境界ではないため、unmatched routeはplain 404固定にした。comparison fallbackが必要なtestだけが `NewComparison*` の明示引数を使う。

`go test ./bootstrap ./internal/laravelstory` を通した。`make test-storybook` 相当の `cd cmd/storybook && go test ./...` も実行したが、classic laneがminigo runtimeのtype alias非互換 (`cannot use []store.Label as []Label`) で初期化失敗する既存問題に当たった。PR base `74ab361` のworktreeでも同じ失敗を再現したため、このconstructor sliceの退行ではない。詳細は `docs/ja/pitfalls.md` に記録した。

## 実装ログ: static `bootstrap.Options` baseline の公開（2026-12-09）

upstream skeletonと同じno-argument `bootstrap.Options()` を追加した。これはproduction server constructorではなく、routes/views/error rendering/middleware/services/sqlite driver/migrationsを束ねるstatic application wiring baselineである。`routes.Web`、styled/static fallback、error renderingは既に静的化できていたため、sqlite driverとmigrationsもdatabase injection有無でconditionalにせず `Options` 側へ置いた。memory sessionのbaseline appが `laravel.New(Options())` で構築できることをbootstrap testで固定した。

productionでは引き続き `NewServer` がshared SQLite pool、pull repo startup resolution、conditional `/api/v1` adapterを合成する。これらはCLI flag/auto-detect/restart semantics/memory test doubleのownershipを持つため、env-onlyなupstream services/config shapeへ無理に移さない。`go test ./bootstrap ./tests/feature ./internal/laravelstory` を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した（既存のminigo alias問題は前sliceの記録参照）。

## 実装ログ: zatudan config customization の `Configure` hook 化（2026-12-09）

`bootstrap.Options()` からprebuilt `Config`を外し、zatudan固有のapp/session/database設定を `Configure` hookへ移した。これでupstream `laraveltest` と同じく、test側が `APP_ENV` などをoverrideしてからframeworkがconfigをbuildできる。zatudanのself-hosted defaultは `APP_ENV` 未指定時だけlocalへ倒し、explicit `APP_ENV` は尊重する。`APP_DEBUG` も unconditional falseではなくframework env解釈へ戻した。

session cookie/lifetime/expire-on-closeはzatudan contractとしてhook内で固定し、injected databaseがある場合はURLと `laravel_sessions` driver/tableを重ねる。env `DATABASE_URL` だけがあるbaselineでもdatabase sessionへ倒れるようにした。storybookのbase path/debug overrideはconstructor overrideとしてhook合成の最後に適用する。baseline appのmemory session/local envと、explicit `APP_ENV=testing` overrideをbootstrap testで固定した。`go test ./bootstrap ./tests/feature ./internal/laravelstory` を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: Laravel seeder registration と laraveltest smoke harness（2026-12-09）

`database/seeders` にupstream shapeの `All []laravel.Seeder` を追加し、`master` / `demo` を `bootstrap.Options()` へ登録した。production startupはzatudanのoperational contractどおりmaster dataを自動適用し続けるが、testと `db:seed` からはnamed seederとして呼べる。demo dataはopt-inのままなので、baseline test harnessには含めない。

root `tests/tests.go` を追加し、upstream skeletonに倣って `laraveltest.Env` + `RefreshDatabase` + `SeedOnce("master")` を持つ `tests.New` を用意した。SQLiteではtestごとのin-memory databaseへ `migrations.All` が適用され、legacy baseline migrationもその経路で動いた。smoke feature testはmaster workspace rowと `/workspaces` の200/HTML renderを確認する。`go test ./tests/feature -run TestLaravelTestHarnessServesSeededWorkspaces` を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: laraveltest harness の初回適用（2026-12-09）

`TestWorkspaceListFragmentAndLiveWiring` をcustom httptest/bootstrap harnessから `tests.New` へ移した。full pageのlive wiringとfragmentのlayout非含有を `webtest` の `AssertSee` / `AssertDontSee` で表し、master data migration/seedも個別setupなしで満たせた。このtestはcanonical production routeだけを使い、trailing slash・outer API adapter・classic comparison fallback・pull repo overrideを必要としないため、移行境界として適している。

この種のread-only canonical route testから順に置き換える。comparison/trailing/API/pull startup overrideが必要なtestはproduction `Options` の責務ではないため、無理に `laraveltest` へ寄せない。`go test ./tests/feature -run 'TestWorkspaceListFragmentAndLiveWiring|TestLaravelTestHarnessServesSeededWorkspaces'` を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: form/CSRF/auth test の移行境界 inventory（2026-12-09）

`webtest` はbrowser同様に `Sec-Fetch-Site: same-origin` を送り、same-host redirectを追跡しつつ最初のresponseとsession error bagをassertionできる。そのためcanonical form validationでは `_token` をHTMLからscrapeする必要がなく、`client.From(form).Post(...).AssertRedirectBackWithErrors(...)` がそのまま使える。`TestWorkspaceStoreValidationRedirectsBackWithErrorsAndOldInput` をこの形へ移し、duplicate slug errorとold inputを確認した。

inventory結果は次の通り。workspace/label/issue/discussion/pullのcanonical validation redirect-back testは同じpatternで移行可能。partial form testも `WithHeader("X-Partial", "1")` で乗る見込み。CSRF negativeはcross-site contractへreframeすれば移せるが、metadata欠落そのものを意図するtestは残す。register/login/logoutのbrowser flowはfactory userとcookie/redirect assertionで順次移せる。file DB restart、remember cookie persistence、legacy fallback/current user互換、outer trailing slash/static/API adapter、SSE timing、pull repo startup override、classic comparison corpusは `bootstrap.Options()` のstatic baselineまたはin-memory isolated DBに乗らないためcustom harnessへ残す。

`go test ./tests/feature -run TestWorkspaceStoreValidationRedirectsBackWithErrorsAndOldInput` を通した。UI surfaceは触っていないため `make test-storybook` はこのsliceでは省略した。

## 実装ログ: login/register form flow の初回 laraveltest 移行（2026-12-09）

`TestLaravelLoginValidationAndFailureUseRedirectBack` と `TestLaravelRegisterRejectsUnsafeNext` を `tests.New` へ移した。既存userは `client.Create(factories.User, ...)` で作り、factoryの低cost hash前提により平文passwordは `password` のまま使う。form POSTでは `_token` scrapingをやめ、webtestのbrowser-like `Sec-Fetch-Site: same-origin` に任せる。

login failureはredirect追跡後のbodyからcredential error、old input、remember checkbox、password非flash、sanitized nextを確認する。register successはwebtestがredirectを自動追跡するため、最初の303 Locationだけを見る `WithoutRedirects()` clientでunsafe nextの `/issues` 化を確認した。restart/persistent file DBやlegacy cookie互換はこのsliceの対象外である。`go test ./tests/feature -run 'TestLaravel(RegisterRejectsUnsafeNext|LoginValidationAndFailureUseRedirectBack)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: logout/session cookie flow の laraveltest 移行判断（2026-12-09）

`TestLaravelLogoutKeepsTokenlessSameOriginContract` を `tests.New` へ移した。login自体はbrowser flowで行い、`WithoutRedirects()` のshared jarでsession cookieを保持する。tokenless same-origin logoutは303 `/issues`後に `@alice` が消え、cross-site logoutは403でsessionが残ることを確認する。`ActingAs` はsessionをbypassするcontext injectionなので、logoutそのものの検証には使わない。

`TestLaravelValidationSessionUsesDatabaseTable` も移した。file DBをraw SQLで開く代わりに、validation redirect-back後の `laravel_sessions` rowを同じtest transaction内でquery builderから数える。これによりproduction file layoutではなく「zatudan configがdatabase session driverを選ぶ」というbehaviorを直接検証する。

remember cookieの脱session再認証とserver restart persistenceはcustom harnessへ残す。前者はsession cookieだけを外してremember cookieを残すbrowser jar操作が必要で、後者はlaraveltestのclientごとのin-memory SQLiteではrestart後も同じfile DBを開くcontractを表せない。legacy cookie/fallback互換も引き続き対象外である。`go test ./tests/feature -run 'TestLaravel(ValidationSessionUsesDatabaseTable|LogoutKeepsTokenlessSameOriginContract)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: login/register成功時のsession cookie flow（2026-12-09）

`TestLaravelLoginIssuesLaravelSession` と `TestLaravelRegisterFlowIssuesLaravelSession` を `tests.New` へ移した。`WithoutRedirects()` で最初の303をassertしつつ、response cookieはshared jarへ入るため、後続 `/workspaces` は手動でcookieを付け直さず実session経路のまま `@alice` を確認できる。`Response.Cookie` はdecrypted valueを返すので、cookie attribute（HttpOnly/SameSite/Secure/MaxAge）だけを個別に確認する。

register側はformのpassword-manager contractとlocalized next carry-overを保ち、trimmed user作成はlegacy storeではなく `AssertDatabaseHas("users", {"name":"alice"})` で確認する。login側はfactory userを使う。remember cookieとserver restartは引き続きcustom harness境界である。`go test ./tests/feature -run 'TestLaravel(RegisterFlowIssuesLaravelSession|LoginIssuesLaravelSession)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: register validation contract の laraveltest 移行（2026-12-09）

`TestLaravelRegisterValidationContract` を `tests.New` へ移した。table-driven caseごとにsubtest内で `tests.New(t)` を作り、factory userはduplicate caseだけが使う。各caseは `AssertRedirectBackWithErrors` でsession error bagを確認しつつ、localized message、trimmed old name、password非flash、safe next hidden inputをbody assertionで確認する。

browserとの差を2つ確認した。`web.Back()` はsession PreviousURLよりRefererを優先するため、`From` には `/register` ではなくquery付きの実際のform URLを渡す必要がある。また `webtest` clientは作った `testing.TB` にfailureを報告するため、table subtestではparent clientを使い回さずsubtestごとに `tests.New(t)` を作る。`go test ./tests/feature -run TestLaravelRegisterValidationContract` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: label create validation/duplicate の laraveltest 移行（2026-12-09）

`TestLabelCreateValidationAndDuplicateUseRedirectBack` を `tests.New` へ移した。master seedのdefault workspaceを使い、invalid createは `AssertRedirectBackWithErrors("name", "color")`、duplicateは同じassertionでsession error bagを確認する。success createはwebtestのredirect追跡に任せ、shared labelは `model.Query` で `workspace_id IS NULL` を確認しつつDB defaultの `version=1` を検証する。

このtestはcanonical labels routeだけを使い、archived shared restoreや `X-Partial` fragmentを必要としないためproduction `Options` にそのまま乗る。kind constantsもlegacy store aliasではなくproduction `models` を使う。`go test ./tests/feature -run TestLabelCreateValidationAndDuplicateUseRedirectBack` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: label partial POST の laraveltest 移行（2026-12-09）

`TestLabelCreatePartialPostUses422FormFragment` と `TestLabelCreatePartialPostReturnsReplacementContent` を `tests.New` へ移した。`X-Partial` は `client.WithHeader("X-Partial", "1")` で表し、CSRF token scrapingとcustom `postPartialForm` helperを外した。422ではform fragment先頭、layout非含有、errorとold input、successでは `labels-content` replacement、pristine form、duplicate partial 422を確認する。

これでlabel createのno-JS redirect-backとJS progressive enhancementの両方が `laraveltest` harnessへ乗った。prefixだけはwebtest assertionにないため `strings.HasPrefix` を残し、意味のあるstatus/body/layout/old-inputはframework assertionへ寄せた。`go test ./tests/feature -run 'TestLabelCreatePartialPost(Uses422FormFragment|ReturnsReplacementContent)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: label restore/version conflict の laraveltest 移行（2026-12-09）

`TestLabelCreateRestoresArchivedLabelThroughModelAction` と `TestLabelUpdateRejectsStaleVersionThroughModelAction` を `tests.New` へ移した。default workspaceはmodel queryで取得し、workspace-scoped labelは `factories.Label.For("workspace", ws)` で作る。archived fixtureにはfactory state、concurrent writeにはproduction `actions.UpdateLabel`、結果確認には `model.Find` を使い、legacy store setupは外した。

restoreはarchived labelのactive化・color更新・version incrementを確認し、stale updateは409とconcurrent write保存を確認する。これでlabel management系のrepresentative write contractはproduction model/action/factoryだけで検証できる。`go test ./tests/feature -run 'TestLabel(CreateRestoresArchivedLabelThroughModelAction|UpdateRejectsStaleVersionThroughModelAction)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: zatu local backend の legacy store embedding 除去（2026-12-09）

`internal/cli` の `localBackend` は全46個の `Backend` methodをproduction load/actionで実装済みで、embedded `Backend` fallbackへ到達するmethodがなかった。そのためembeddingを削除し、default `OpenLocal` / `OpenTokenStore` から `store.FromDB` を外した。direct DB open時のschema準備は `migrations.All` を `db.Migrator` で適用する。legacy `sessions` tableのrepair/sweepはproduction authと関係ないため行わず、migration chainどおりdropされる。

これにより `go list -deps github.com/podhmo/go-classic-mpa-sample/internal/cli` は `internal/store` を含まない。CLIが外部へ返すDTO/error vocabularyはfrozen `legacycontract` のままだが、local write/read semanticsはserverと同じmodel/actionになる。新しいtestはfresh DBでdefault workspace/master labelが使え、production migrationが記録され、legacy sessions tableが再生されないことを確認する。既存CLI testsの多くはまだclassic store seamを使うため、production backend化は次sliceとする。`go test ./internal/cli -run 'TestDefaultLocalBackendPreparesLaravelSchemaWithoutLegacyStore|TestAuthTokenUsesDefaultLaravelTokenStore'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: zatu local CLI testsのproduction backend化（2026-12-09）

`internal/cli` の `localOptions` はdefault `OpenLocal` / `OpenTokenStore` を固定DB pathへ向ける薄いseamへ変え、既存のissue/comment/label/discussion/pull/workspace command testsをproduction localBackendで実行するようにした。`store.Open` はfixture seed用途には残るが、command実行時のread/write backendではない。

この切り替えで `go test ./internal/cli -count=1` は変更なしに通り、frozen CLI output/error contractはproduction semanticsで現行testの範囲を満たすことを確認した。test差分が出なかったため compatibility reframeは不要だった。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: classic comparison API constructor boundary の判断（2026-12-09）

`internal/api` のconstructor/backendsをinventoryした。production pathは `NewLaravel` が `internal/laravelapi` のnarrow adaptersを組み立て、classic pathは `NewClassic` がlegacy storeをworkspace/issue/label/token backendへ直接使い、discussion/pullだけ小さな合成adapterを挟む。`go list -deps` では `internal/api` から `internal/store` へ到達しないため、依存反転としては既に分離できている。

完全なpackage splitには6つのnarrow backend interfaceをexportするか、classic wire testsを別packageへ移す必要がある。frozen `/api/v1` wire handlingを単一ownerに保つ利点に対してchurnが大きいため、このsliceではsplitせず、classic専用interfaceを `ClassicStore` と命名し直し、request handlerから未使用になったwide `store` fieldを削除した。`go test ./internal/api` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: classic storybook の legacycontract alias identity 修正（2026-12-09）

legacy contract owner抽出後、classic storybookはminigo interpret時に `[]store.Label` / `[]legacycontract.Label`、`[]*store.DiscussionComment` / `[]*legacycontract.DiscussionComment` を別型扱いして全storyがtrapしていた。Go compile上はaliasで同一でも、minigoの型identityが追随しない。fixture structのnested field literalとdeep-copy helperだけcanonical `legacycontract` typeへ寄せ、interface method signature側はclassic `store` aliasのまま残した。

これで `make test-storybook` が再び通る。storybook testはclassic comparison laneとLaravel laneの両方を含むため、alias ownerを動かすsliceではUI非変更でも一度実行する必要がある。`make test-storybook` を通した。

## 実装ログ: issue create/edit validation の laraveltest 移行（2026-12-09）

`TestIssueCreateValidationRedirectsBackWithOldInput` を `tests.New` へ移し、browser-like form GET、`From` 付きPOST、session error bag、old input、draft cleanup cookie非発行をwebtest assertionで確認するようにした。最初のredirect responseのcookieを見る必要があるため `WithoutRedirects()` を使い、error renderingは同じjarの次GETで確認する。

`TestIssueEditValidationAndConflict` はvalidationとstale conflictを分けた。validation側は `factories.Issue.For("workspace", ws)` のproduction graphで `TestIssueEditValidationRedirectsBackWithOldInput` として移行し、stale conflict側は `TestIssueEditRejectsStaleVersion` としてcustom harnessに残した。partial create/editも引き続き別境界である。`go test ./tests/feature -run 'TestIssue(CreateValidationRedirectsBackWithOldInput|EditValidationRedirectsBackWithOldInput|EditRejectsStaleVersion)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue stale/partial write の laraveltest 移行（2026-12-09）

`TestIssueEditRejectsStaleVersion` をfactory issue、production `actions.UpdateIssue` concurrent write、`AssertStatus(409)`、model reloadによるcurrent write preservationへ移した。`TestIssueCreatePartialPostUses422FormAndRedirectFragment` / `TestIssueEditPartialPostUses422FormAndRedirectFragment` は `WithHeader("X-Partial", "1")`、factory label/issue、422 fragment assertion、old input非残留、redirect fragment、draft cleanup cookie、`AssertDatabaseHas` / model reloadで検証するようにした。cookie assertionではwire上のescaped valueではなく、`webtest` がbrowserと同じくunescapeしたplaintext draft keyを期待値にする。

`go test ./tests/feature -run 'TestIssue(Create|Edit)PartialPostUses422FormAndRedirectFragment|TestIssueEditRejectsStaleVersion'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue edit canonical route の laraveltest 移行（2026-12-09）

`TestIssueEditUsesLaravelRoutes` を `tests.New`、factory label、production `actions.CreateIssue` によるlabel付きfixtureへ移した。form contract、303 redirect、draft cleanup cookie、version increment、unchecked label replacementをwebtest/model/database assertionで確認する。cookieは `webtest` のunescape済みplaintext contractで検証する。`go test ./tests/feature -run TestIssueEditUsesLaravelRoutes` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue create canonical route の laraveltest 移行（2026-12-09）

`TestIssueCreateUsesLaravelRoutesAndAuthenticatedAuthor` を `tests.New`、factory user/label、webtest login/form POSTへ移した。trim済みtitle、valid label filtering、authenticated author、draft cleanup cookie、production `actions.ListChanges` のissues/workspaces invalidation hintをmodel relation eager loadとaction queryで確認する。`go test ./tests/feature -run TestIssueCreateUsesLaravelRoutesAndAuthenticatedAuthor` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue delete route の laraveltest 移行（2026-12-09）

`TestIssueDeleteUsesLaravelRoutes` をfactory issue、webtest confirm/post、`db.IsNotFound`、production `actions.ListChanges` によるissues delete invalidation assertionへ移した。`go test ./tests/feature -run TestIssueDeleteUsesLaravelRoutes` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue list/filter route の laraveltest 移行（2026-12-09）

`TestIssueListLaravelFiltersPaginationAndLiveWiring` をfactory labelとproduction `actions.CreateIssue` / `SetIssueStatus` の23件fixtureへ移し、pagination、open/closed/all、oldest sort、label filter、`is:closed` query precedence、live fragment URL、clamped page、partial fragment、Speculation-Rules headerをwebtest assertionへ寄せた。`go test ./tests/feature -run TestIssueListLaravelFiltersPaginationAndLiveWiring` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue detail/status route の laraveltest 移行（2026-12-09）

`TestIssueDetailUsesLaravelRouteAndRendersSharedContract` をproduction actionによるlinked issue/comment/label fixtureへ移し、detail HTML contract、markdown endpoint、session cookie、missing 404をwebtest assertionで確認するようにした。`TestIssueStatusUsesLaravelRouteWithCSRFAndPartialArticle` もfactory issueへ移し、CSRF negativeはbrowser-like clientの `Sec-Fetch-Site` をcross-siteへ変えて検証する。same-origin POST、partial article fragment、same-status updated_at不変、invalid status 400をproduction model assertionで確認する。`go test ./tests/feature -run 'TestIssue(DetailUsesLaravelRouteAndRendersSharedContract|StatusUsesLaravelRouteWithCSRFAndPartialArticle)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue comment create route の laraveltest 移行（2026-12-09）

`TestIssueCommentCreateUsesLaravelRouteAndAuthenticatedAuthor` をfactory user/issue、webtest login/form POSTへ移した。trim済みbody、authenticated author relation、initial version、production `actions.LatestChangeSeq` / `ListChanges` のissue comment hint、cross-site CSRF negativeを確認する。これで `tests/feature/issues_test.go` からlegacy password helper importは消えた。`go test ./tests/feature -run TestIssueCommentCreateUsesLaravelRouteAndAuthenticatedAuthor` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue comment partial write の laraveltest 移行（2026-12-09）

`TestIssueCommentPartialPostUsesAppendAndValidationFragments` をfactory issue、`inputlimits.MaxBodyRunes`、`WithHeader("X-Partial", "1")`、model comment queryへ移した。422 comment form fragment、old input非残留、append fragment先頭swap node、anonymous comment persistenceをwebtest/model assertionで確認する。`go test ./tests/feature -run TestIssueCommentPartialPostUsesAppendAndValidationFragments` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue detail fragments/comment validation の laraveltest 移行（2026-12-09）

`TestIssueDetailFragmentsUseLaravelRenderers` をfactory issueとproduction `actions.CreateComment` へ移し、article/comments fragment shape、requested id filtering、invalid ids 400をwebtest assertionで確認する。`TestIssueCommentValidationRedirectsBackWithOldInput` もfactory issueと `inputlimits.MaxBodyRunes` へ移した。comment validation redirectは `#comments` fragmentを持つため、bare Refererとexact比較する `AssertRedirectBackWithErrors` ではなく `AssertRedirect(detail+"#comments").AssertInvalid("body")` を使う。`go test ./tests/feature -run 'TestIssue(DetailFragmentsUseLaravelRenderers|CommentValidationRedirectsBackWithOldInput)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue comment edit route の laraveltest 移行（2026-12-09）

`TestIssueCommentEditUsesLaravelRouteWithValidationConflictAndDraftCleanup` をfactory issueとproduction `actions.CreateComment` へ移した。edit form contract、too-long redirect-back/error re-render、trimmed update、Edited/version increment、draft cleanup cookie、stale version 409をwebtest/model assertionで確認する。draft keyはhard-coded legacy idではなくfixtureのissue/comment idから組み立てる。`go test ./tests/feature -run TestIssueCommentEditUsesLaravelRouteWithValidationConflictAndDraftCleanup` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue comment delete/moderation route の laraveltest 移行（2026-12-09）

`TestIssueCommentDeleteUsesLaravelRouteAndRecordsRemoveHint` と `TestIssueCommentHideUnhideUseLaravelCSRFAndPartialFragments` をfactory issue、production `actions.CreateComment`、production moderation constantsへ移した。deleteでは303 redirect、model not-found、remove invalidation hintを確認する。hide/unhideではpartial fragment shape、nullable hidden reason、full redirect、invalid reason 400をwebtest/model assertionで確認する。`go test ./tests/feature -run 'TestIssueComment(DeleteUsesLaravelRouteAndRecordsRemoveHint|HideUnhideUseLaravelCSRFAndPartialFragments)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: issue markdown/SSE test boundary の分離（2026-12-09）

`TestIssueMarkdownAndDetailEventsUseLaravelRoutes` を通常responseとstreaming boundaryへ分けた。markdown exportは `TestIssueMarkdownUsesLaravelRoute` としてfactory issue/commentとwebtest header/body assertionへ移し、detail SSEは `TestIssueDetailEventsUseLaravelEventStream` としてreal network harnessに残す。SSE testがcustomなのはlegacy fallbackやstore contractのためではなく、open streamをincrementalに読む必要があるためである。`go test ./tests/feature -run 'TestIssue(MarkdownUsesLaravelRoute|DetailEventsUseLaravelEventStream)'` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。

## 実装ログ: discussion list/create/edit/delete test の laraveltest 移行（2026-12-10）

`tests/feature/discussions_test.go` の通常responseを `tests.New` へ移した。list/filter/paginationはworkspace/category master data、factory label、production `actions.CreateDiscussion` / `CreateDiscussionThread` / `SetThreadAnswer` のfixture graphで検証し、create/edit/deleteはfactory graphまたはproduction action setupとwebtest redirect/cookie/assertionへ寄せた。CSRF token scrapingはbrowser-like same-origin form POSTを使う方針へ揃え、DB確認はLaravel model queryとproduction `actions.ListChanges` に置き換えた。open streamをincrementalに読む2つのlist SSE testだけcustom harnessに残る。`go test ./tests/feature -run 'TestDiscussion(ListLaravel|Create|Edit|Delete)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: discussion detail/fragments/post create test の laraveltest 移行（2026-12-10）

`TestDiscussionDetailAndFragmentsUseLaravelRenderers` と `TestDiscussionThreadAndReplyPostsUseLaravelContracts` を `tests.New` へ移した。detail fixtureはfactory discussionとproduction `actions.CreateDiscussionThread` / `CreateDiscussionReply` / `SetThreadAnswer` で作り、article/threads/replies fragment、partial 422/success append、redirect-back validation、invalid thread target、change hint、cross-site CSRF negativeをwebtest/model assertionへ寄せた。fragment付きredirect-backは `AssertRedirect` + `AssertInvalidIn` で明示する。`go test ./tests/feature -run 'TestDiscussion(DetailAndFragments|ThreadAndReplyPosts)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: discussion answer/moderation/markdown/canonical test の laraveltest 移行（2026-12-10）

`TestDiscussionAnswerMarkUsesLaravelPartialSwap`、`TestDiscussionModerationUsesNestedLaravelRoutes`、canonical workspace redirect、markdown exportを `tests.New` へ移した。answer/moderation fixtureはfactory discussion graphとproduction thread/reply actionsで作り、partial swap、optimistic conflict、draft cleanup cookie、hide reasonのnullable model state、nested wrong-discussion 404、thread deleteをwebtest/model assertionで確認する。markdown exportはSSE testから分離し、detail SSEだけreal network harnessに残す。`go test ./tests/feature -run 'TestDiscussion(AnswerMark|Moderation|DetailRedirects|MarkdownUses|DetailEvents)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: stale validation/canonical workspace test の laraveltest 移行（2026-12-10）

`stale_validation_test.go` のissue/discussion/comment/label edit testsと `canonical_workspace_test.go` のissue canonical redirect testを `tests.New` へ移した。stale fixtureはfactory issue/discussion/labelとproduction `actions.Update*` concurrent writeで作り、submitted version preservation、corrected stale write 409、missing version 409、current row preservationをwebtest/model assertionで確認する。canonical redirectはfactory workspace/issueへ移し、GET rebaseとwrong-workspace POST 404を `WithoutRedirects` / webtest assertionで確認する。`go test ./tests/feature -run 'Test(Stale|IssueDetailRedirectsGETToCanonicalWorkspace)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: label edit/archive test の laraveltest 移行（2026-12-10）

`TestLabelManagementUsesLaravelRoutes` を `tests.New` へ移した。workspace-scoped issue labelとshared discussion labelをfactory graphで作り、list/edit/update/archive/missing labelをwebtest assertion、write確認をLaravel model queryへ寄せた。browser-like same-origin form POSTを使うためCSRF token scrapingは残さない。`go test ./tests/feature -run TestLabelManagementUsesLaravelRoutes -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: shell/preview stateless route test の laraveltest 移行（2026-12-10）

`TestShellHomeRedirectsToDefaultThenFirstWorkspace`、`TestShellLocaleCookieAndRefererParity`、`TestMarkdownPreviewUsesLaravelRouteWithoutSessionCSRF`、`TestMarkdownPreviewKeepsCrossOriginProtectionAndBodyLimit` を `tests.New` へ移した。workspace並び替えはfactory graph、default workspace削除はproduction action、redirect/cookie/header/status assertionはwebtestへ寄せた。cross-site negativeは `Sec-Fetch-Site: cross-site` を明示し、same-origin form POSTではCSRF token scrapingを残さない。`go test ./tests/feature -run 'Test(ShellHomeRedirectsToDefaultThenFirstWorkspace|ShellLocaleCookieAndRefererParity|MarkdownPreviewUsesLaravelRouteWithoutSessionCSRF|MarkdownPreviewKeepsCrossOriginProtectionAndBodyLimit)$' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: workspace create/list/delete test の laraveltest 移行（2026-12-10）

workspace作成・件数list・CSRF negative・last workspace削除拒否・削除hintのtestを `tests.New` へ移した。廃止した大きなsmoke testにあったroot redirectとissue comment edit/hideの確認は、先行sliceのshell testおよびissue canonical testの責務に寄せ、workspace testはworkspace routeの責務だけを見る形に分けた。write setup/確認はproduction actionsとLaravel model query、redirect/status/header/error表示はwebtest assertionへ寄せた。cross-site negativeは `Sec-Fetch-Site: cross-site` を明示する。`go test ./tests/feature -run 'Test(WorkspaceStoreUsesLaravelRouteAndRecordsChange|WorkspaceListUsesModelRelationshipCounts|WorkspaceStoreRejectsMissingCSRFToken|WorkspaceDestroyRejectsLastWorkspace|WorkspaceDestroyDeletesThroughModelActionAndRecordsChange)$' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: shell/workspace presentation auth test の laraveltest 移行（2026-12-10）

layoutのauthenticated user表示、nav current、workspace一覧のi18n/auth links、workspace作成validationのcookie localeを `tests.New` へ移した。authenticated userはfactory userと `ActingAs`、localeは `WithCookie` / `WithHeader`、navのtable testはsubtestごとにclientを作る形へ寄せた。`TestWorkspaceStoreValidationUsesLegacyLocale` はlegacy依存がなくなったため `TestWorkspaceStoreValidationUsesCookieLocale` へ改名した。`go test ./tests/feature -run 'Test(WorkspaceLayoutShowsAuthenticatedUser|LaravelNavMarksCurrentSection|WorkspacesI18NAndAuthLinks|WorkspaceStoreValidationUsesCookieLocale)$' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: auth session/error page test の laraveltest 移行（2026-12-10）

`TestLaravelLogoutEndsLaravelSession` と `TestLaravelErrorPageResolvesCurrentUser` を `tests.New` へ移した。logoutはfactory userのbrowser-like login後にtokenless same-origin POSTを送り、error pageは `ActingAs` でauthenticated layoutだけを確認する。remember-me cookie、server restart、legacy session/password migration、fallback 404はreal server・cookie boundary・comparison fallbackの確認なのでcustom harnessに残す。`go test ./tests/feature -run 'Test(LaravelLogoutEndsLaravelSession|LaravelErrorPageResolvesCurrentUser)$' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: styled error route test の laraveltest 移行（2026-12-10）

canonical 404のstyled localized error pageとCSRF failureのstyled error pageを `tests.New` へ移した。localeは `WithCookie`、cross-site negativeは `Sec-Fetch-Site: cross-site` を明示し、status/header/bodyはwebtest assertionへ寄せた。broken databaseによる500強制とpull domain errorはproduction `Options` に乗らない境界またはrepo-dependent pullなのでcustom harnessに残す。`go test ./tests/feature -run 'Test(MigratedNotFoundUsesStyledLocalizedErrorPage|CSRFFailureKeepsTokenMismatchHeaderOnStyledError)$' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: production-owned package test の legacy store fixture 除去（2026-12-10）

`actions/changes_test.go` と `database/seeders/seeders_test.go` がschema初期化のためだけに `store.FromDB` を使っていたのをやめ、`migrations.SchemaBaseline` を `db.Migrator` で適用する形へ移した。これらはproduction-owned packageのtestなので、classic store comparison corpusではなくLaravel migration baselineをschema ownerとして使う。`bootstrap` testに残るstore使用はlegacy database interopそのものの検証なので残す。あわせて、canonical production route testでproduction `Options` に乗る範囲の `tests.New` 移行が完了したため、TODOの `laraveltest harness 移行` parentを完了にした。SSE/comparison fallback/trailing slash/API adapter/repo-dependent pulls/remember cookie/server restart/broken DBは引き続きcustom harness boundaryである。`go test ./actions ./database/seeders -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: discussion post/moderation actions の query-builder 化（2026-12-10）

`actions/discussion_posts.go` と `actions/discussion_moderation.go` のraw SQL update/delete/selectをLaravel query builderへ寄せた。answer markのprevious holder lookup、answer flag移動、discussion activity bump、thread/reply hide/unhide、reply deleteが対象。nested chain検証に必要な `EXISTS` だけ `WhereRaw` fragmentとして残し、単純なCRUD writeは `Where` + `Update` / `Delete` / `Value` を使う。`edited_at` conditionalと `version + 1` のようなatomic expressionはquery builderの `db.Raw` valueとして残る。`go test ./actions ./tests/feature -run 'TestDiscussion(AnswerMark|Moderation)|TestChangeActions' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: issue/comment actions の query-builder 化（2026-12-10）

`actions/issues.go` と `actions/comments.go` のsimple writeをLaravel query builderへ寄せた。issue patchはnil fieldをSQL `COALESCE` で残す代わりに`db.Values`へ入れない形へ変え、status updateのconditional `updated_at`だけを`db.Raw` valueとして残した。commentのissue activity bump、delete、hide/unhideもquery builderの`Update`/`Delete`へ移した。label link replacementのquiet-filteringはsubqueryと`INSERT OR IGNORE ... SELECT`の意味論が強いため、このsliceではraw SQL boundaryとして残す。`go test ./actions ./internal/api ./tests/feature -run 'Test(Issue|Patch|UpdateComment|DeleteComment|HideComment|ChangeActions)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: API token actions の query-builder 化（2026-12-10）

`actions/api_tokens.go` のtoken lookup/list/revokeをraw SQLからLaravel query builderへ移した。token一覧のjoinも `api_tokens as t` + `Join` + explicit select aliasで組み、ordering contractは `created_at desc, id desc` のままにした。plaintext tokenのhash化とstored hashによるrevoke semanticsは変えない。`go test ./actions ./internal/api ./internal/cli -run 'Test.*Token' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: pull comment actions の query-builder 化（2026-12-10）

`actions/pull_comments.go` のpull activity bump、comment delete、hide/unhideをLaravel query builderへ移した。repo-dependentなgit anchor解決やdiff snippet取得はこのsliceの対象外で、DB writeの所有形だけをissue/commentと同じ`Where` + `Update`/`Delete`へ揃えた。`edited_at` conditionalとversion incrementはこれまでどおりatomic expressionの`db.Raw` valueである。`go test ./actions ./tests/feature -run 'TestPull(CommentEditAndDeleteModerationFlow|CommentHidePartialAndUnhideNoJS|CommentCreatePlainPartialNoJSAndCSRF)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: pull transition/merge reservation actions の query-builder 化（2026-12-10）

`actions/pulls.go` のdelete/close/reopen/reserve/releaseをraw SQLからLaravel query builderへ移した。merge leaseのOR条件だけは `(merge_expires_at IS NULL OR merge_expires_at <= ?)` をatomicなstate predicateとして`WhereRaw`に残し、`closed_at`/`merge_token`のexplicit null clearはquery builderの`nil` valueで表現する。git操作とpin repairはこのsliceの対象外。`go test ./actions ./tests/feature -run 'TestPull(Status|Merge|Delete|Close|Reopen)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: change feed actions の query-builder 化（2026-12-10）

`actions/changes.go` のchanges insert/list/purgeをLaravel query builderへ移した。SSE watcherがpollするread pathもquery builderで同じordering contractを保つ。`LatestChangeSeq`の`COALESCE(MAX(seq), 0)`はempty tableを0へ正規化するaggregate expressionとして`SelectRaw`に残した。`go test ./actions ./tests/feature -run 'Test(WorkspaceLifecycle|Discussion|Issue)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: discussion answer clear の query-builder 化（2026-12-10）

`actions/discussions.go` のformat変更時answer解除を`Where` + `Update`へ移した。残るproduction whole-statement raw SQLはissue/discussionのlabel link replacementだけで、quiet-filtering `INSERT OR IGNORE ... SELECT` contractなのでdecisionsへintentional boundaryとして記録した。`go test ./actions ./tests/feature -run 'TestDiscussion' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: change high-water mark read の builder query 化（2026-12-10）

`LatestChangeSeq`をwhole-statement raw SQLから`db.Table("changes").SelectRaw(...)`へ移した。`COALESCE(MAX(seq), 0)`自体はempty tableを0へ正規化するaggregate expressionなのでraw expressionとして残るが、table/read ownershipはbuilder queryに揃った。これでproduction actionに残るwhole-statement raw SQLはlabel link replacementだけである。`go test ./actions ./tests/feature -run 'Test(WorkspaceLifecycle|Discussion|Issue)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: issue list EXISTS filter の builder query 化（2026-12-10）

`support/issueload` のlabel/author/label-id filterを`WhereRaw("EXISTS ...")`から`WhereExists` + correlated subqueryへ移した。shared-or-workspace label scopeは`WhereGroup`で括り、case-insensitive label名比較だけは`lower(...) = lower(?)`のraw expressionとして残す。全文substring検索は`instr(lower(...))`によるliteral semanticsがcontractなので`WhereLike`へは置き換えない。`TestIssueListLaravelFiltersPaginationAndLiveWiring`へ`label:`/`author:` qualifierの回帰を追加し、`go test ./tests/feature -run 'TestIssueListLaravelFiltersPaginationAndLiveWiring' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: discussion reply chain EXISTS の builder query 化（2026-12-10）

`actions/discussion_moderation.go` のreply update/delete/hide共通lookupからnested `EXISTS` raw SQLを外し、`WhereExists` + correlated `discussion_threads` subqueryへ移した。discussion/thread/reply chainを同じSQL条件で絞るsecurity semanticsは変えず、`edited_at` conditionalとversion incrementはこれまでどおりatomic expressionの`db.Raw` valueである。`go test ./actions ./tests/feature -run 'TestDiscussion(Detail|Answer|Moderation|Thread|Reply)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: markdown export package の root ownership 化（2026-12-10）

model projection専用だったmarkdown export serializerを `internal/export` からroot `export` へ移し、production handler、API/CLI compatibility adapter、legacy conversion wrapperのimport pathを更新した。`internal/` にはfrozen machine/classic compatibility境界を残し、production model-only rendererはroot packageへ置くupstream structure.mdの形へ寄せた。`go test ./export ./handlers/issues ./handlers/discussions ./internal/api ./internal/client ./internal/cli -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: gitrepo integration package の root ownership 化（2026-12-10）

pull request用git integrationを `internal/gitrepo` からroot `gitrepo` へ移し、production actions/services/handlers/bootstrap/cmdとmachine compatibility adapterのimport pathを更新した。以前のsliceで「physical locationは変えない」としていたのはinterface ownership分離のscope宣言であり、今回はupstream structure.mdに合わせてproduction integrationをrootへ置く判断へ進めた。`services` は引き続きthin wiringで `gitrepo.PullOperations` を参照するだけである。`go test ./gitrepo ./actions ./handlers/pullfiles ./internal/api ./internal/cli -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: password credential primitive の support ownership 化（2026-12-10）

`internal/auth` のcredential primitiveを `support/passwordauth` へ移し、production actions/handlers/demoseedとfrozen classic store/webのimportを更新した。browser auth flow policyは既存 `support/authflow`、hash/token primitiveは `support/passwordauth` という責務分離にし、legacy Argon2id migrationとbcrypt 72-byte boundaryは変えない。`go test ./support/passwordauth ./actions ./handlers/auth ./internal/store -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: live update contract package の root ownership 化（2026-12-10）

SSE invalidation hint/hubを `internal/events` からroot `liveupdates` へ移した。upstream structure.mdの `events/` はframework event/listenerの場所だが、zatudanのhubはSSE invalidation contractなので同名へは寄せず、domain名 `liveupdates` を選んだ。production actions、frozen classic store、SSE handlers、testsのimportを機械的に更新し、topic/kind/hub semanticsは変えていない。`go test ./liveupdates ./actions ./services ./internal/store ./internal/web -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: pull merge lease predicate の builder query 化（2026-12-10）

pull delete/close/reserve/unowned-mergeのexpiry predicateを`WhereRaw`から`WhereGroup(WhereNull OR <=)`へ移した。OR条件の括弧はmerge lease correctnessなので`WhereGroup`で保持し、時間比較とtoken ownership semanticsは変えない。`go test ./actions ./tests/feature -run 'TestPull(Status|Merge|Delete|Close|Reopen)' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: demo seed の production model/query-builder 化（2026-12-10）

`EnsureDemoData`をplain SQL `demoseed.Seed`から`demoseed.SeedModels`へ切り替え、demo issues/comments/discussions/threads/replies/demo userをmodel create、issue-label pivotをquery builder insertで作るようにした。historical timestampとanswer flag、idempotent re-seed、missing labelのquiet skip、classic plain SQL wrapperは維持する。`TestEnsureDemoDataSeedsDemoCorpusIdempotently`へlabel relation、answer aggregate、bcrypt demo credentialのassertionを足し、`go test ./database/demoseed ./database/seeders -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: master seeder existence check の model query 化（2026-12-10）

`EnsureMasterData`のworkspace/category empty checkをtable countからmodel query countへ寄せた。idempotent insertionとdefault workspace resurrect禁止のcontractは変えない。`go test ./database/seeders -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: production/internal dependency boundary の architecture test 化（2026-12-10）

root `tests` に`go list -deps`ベースのarchitecture testを追加し、production root packagesが`internal/` compatibility packagesへ到達しないこと、bootstrapが`internal/store`/`internal/web`へ到達しないことを固定した。`internal/api`系はfrozen machine compatibility adapterとしてbootstrapのみ到達しうるintentional boundaryである。`go test ./tests -run 'TestProductionPackagesDoNotDependOnInternalCompatibility|TestBootstrapDoesNotDependOnClassicStoreOrWeb' -count=1 -v` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: CLI test fixture の production seed/action 化（2026-12-10）

`internal/cli` testsのfixture準備からfrozen classic `store.Open`を外し、Laravel migration済みDBへproduction actionsでissue/userを投入し、token解決もproduction actionで確認する形へ移した。discussion category fixtureはdemo全量ではなくproduction master seederだけを使う。これに伴い、classic demo dataの存在を前提にしていたusage testはCLIで作った最小fixture discussionを参照する。`go test ./internal/cli -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: custom harness fixture の production action 化（non-pull）（2026-12-10）

`newExperimentServer` がfrozen classic storeをfixture convenienceとして返す形をやめ、`bootstrap.Database`を返す形へ変えた。auth/compat/validation redirect/issue detail SSE/discussion detail SSEのfixture投入はproduction actions/modelsへ移した。legacy storeはcomparison fallback constructionとlegacy session cookie rejectionのexplicit compatibility pathにだけ残る。`go test ./tests/feature -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: CLI local database preparation の master seed 化（2026-12-10）

`zatu` local modeのdatabase preparationをLaravel migrationsだけでなくproduction master seederまで進めた。fresh DBでもmaster labelsとdiscussion categoriesが両方使える。discussion CLI tests側の個別category seed helperは不要になったため削除し、default local backend testにcategory assertionを追加した。`go test ./internal/cli -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: pull custom harness master seed の production seeder 化（2026-12-10）

repo-dependent pull custom harnessのmaster data準備をlegacy `Store.SeedMasterData`からproduction `seeders.EnsureMasterData`へ切り替えた。pull fixture本体とrepo-dependent harness構造はこのsliceでは変えず、master data ownershipだけをproduction側へ寄せた。`go test ./tests/feature -run 'TestPullListFilterAndPagination|TestPullDetailShowsLiveGitStateAndPinWarning' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: legacy password auth fixture の model insert 化（2026-12-10）

legacy password migration testsのuser fixtureをraw SQL insertからproduction model insertへ切り替えた。legacy hashカラム自体はcompat contractなので残し、fixtureの生成経路だけmodelに寄せた。migration後のpassword/password_hash確認はDB assertionとして残る。`go test ./tests/feature -run 'TestLaravelLoginMigratesLegacyArgonPasswordThroughModelAction|TestLaravelLoginSkipsMigrationForLegacyPasswordBeyondBcryptLimit' -count=1 -v` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: README architecture inventory の Laravel Go 更新（2026-12-10）

READMEのarchitecture/test/account/stack記述を現行ownershipへ合わせた。productionはbootstrap/routes/handlers/actions/models/database/resources、frozen classicはinternal/store/internal/web、machine compatibilityはinternal/api/internal/laravelapi/internal/cli/internal/clientという境界を明記した。bcrypt/login-time migration、laravel_sessions、laraveltest feature testsの記述も更新した。docs-onlyのsliceだが、既定どおり `go test ./...`、`go vet ./...`、gofmtを確認する。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: pull custom harness fixture の production action/model 化（2026-12-10）

repo-dependent pull custom harnessからfrozen classic store fixtureを除去した。test-only `pullFixture` がproduction actions/models/pullloadへ委譲し、pull create/close/comment/list/merge reservationとassertion readをカバーする。harness自体はgit repo、pin、SSE incremental read、stub repo timeoutを検証するためcustomのまま残し、laraveltestへは無理に移さない。`go test ./tests/feature -run TestPull -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: SSE custom harness fallback の production fallback 化（2026-12-10）

issue/discussion/workspace list SSEとissue/discussion detail SSEのcustom harnessからclassic `internal/web`/`internal/store` constructionを外し、production styled fallbackへ切り替えた。shared databaseを使うdetail SSEではmaster dataをproduction seederで用意する。これによりfeature tests内のfrozen store依存はauth legacy-session rejectionとfallback comparison testsだけになった。`go test ./tests/feature -run 'TestIssueEventsUsesLaravelEventStream|TestIssueDetailEventsUseLaravelEventStream|TestDiscussionEvents|TestDiscussionDetailEventsUseLaravelEventStream|TestWorkspaceEventsUsesLaravelEventStream' -count=1 -v` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: client API fixture backend の production migration/action 化（2026-12-10）

`internal/client` testsのAPI harnessから `store.FromDB` を外し、Laravel migrationsとproduction master seederでDBを準備する形へ移した。fixture user/token/issue/demo dataはtest-only `clientFixture`経由でproduction actions/seedersを呼ぶ。clientが返すfrozen DTO/error vocabularyはwire contractなので変更しない。`go test ./internal/client -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: production API adapter fixture の migration/action 化（2026-12-10）

`internal/api` production adapter testsから `store.FromDB` schema preparationを外し、Laravel migrations/master seederを使う形へ移した。test-only `apiFixture`がproduction actions/models/seedersへ委譲し、workspace/model-read testのraw category insertもmaster category lookupへ置き換えた。classic pull API testsの `NewClassic` + store constructionはcomparison backend対象として残る。`go test ./internal/api -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: storybook fixture DB write の query-builder 化（2026-12-10）

`internal/laravelstory` のfixture投入をmanual transaction + raw SQL insertからquery-builder transaction + `db.Values` insertへ移した。fixed ID、nullable pull comment fields、hidden moderation fieldsはfixture contractとして残し、production actionへ無理に乗せない。`go test ./internal/laravelstory -count=1` と `cd cmd/storybook && go test ./...` を通した。storybook laneを触ったため `make test-storybook` も最終確認で実行する。
## 実装ログ: static asset routing の Laravel route 化（2026-12-10）

exact `/static/*` assetを `bootstrap.MountStatic` のouter mountから `routes.Web` のexact standard-handler routeへ移した。`resources.StaticPaths` が登録済みasset pathを供給し、unknown `/static/not-present.js` はstyled fallback 404、stale versionはresources handlerの404を保つ。production serverとpull custom harnessから `MountStatic` compositionを外し、bootstrapの関数自体も削除した。`resources` をproduction/internal dependency architecture testへ追加した。`go test ./tests/feature -run TestProductionStaticAssetsUseResourcesHandler -count=1` と `go test ./bootstrap ./routes ./resources ./internal/web -count=1` を通した。static routing ownershipを変えたため `make test-storybook` も最終確認で実行する。
## 実装ログ: static fallback wrapper の除去（2026-12-10）

前sliceでexact static route化した後も `routes.Web` が `fallback.WithStatic` を通していたため、fallback側の重複wrapperを除去した。これでexact assetはLaravel route tableだけがserveし、fallbackはunknown pathのstyled 404専用になる。`internal/web` frozen fallbackがassetをserveしないcontractは変えない。
## 実装ログ: storybook compiled host boundary の再評価（2026-12-10）

open itemだったcompiled host boundaryの存続可否を実験した。`internal/laravelstory` bindingを外すとLaravel storiesが `bootstrap.OpenDatabase` 経由の `sqlite.NewConnector` でruntime trapし、resources/handlers分離後もdirect source interpretationへ移せないことを確認した。storybook command/bookコメントをclassic laneとLaravel compiled host laneの現行形へ合わせた。production codeやUI surfaceは変更していない。
## 実装ログ: resource route model lookup の `model.FromRoute` 化（2026-12-10）

issue/discussion/pull detailのmanual path parameter parseをbuilder `FromRoute`へ移し、issue/pull nested commentもscoped builder `FromRoute`で解決するようにした。wrong-workspace GET canonical redirectはglobal lookup維持、non-GETは404のまま。discussion thread/replyはeager-load済みgraph選択を残す。`go test ./support/issueload ./support/discussionload ./support/pullload ./handlers/issues ./handlers/discussions ./handlers/pulls -count=1` と `go test ./tests/feature -run 'TestIssueDetail|TestIssueCanonical|TestDiscussionDetail|TestDiscussionCanonical|TestPullDetail|TestPullComment' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: workspace route lookup の `model.FromRouteBy` 化（2026-12-10）

`{workspace}` slug解決を `workspace.FromRoute` へ集約し、issue/discussion/label/workspace handlersとloadersのmanual `PathValue` + `BySlug`呼び出しを置き換えた。counts付きreadと404正規化は従来どおり。`go test ./support/workspace ./support/issueload ./support/discussionload ./handlers/issues ./handlers/discussions ./handlers/labels ./handlers/workspaces -count=1` と `go test ./tests/feature -run 'TestWorkspace|TestIssueDetailRedirectsGETToCanonicalWorkspace|TestDiscussionDetailRedirectsGETToCanonicalWorkspace|TestLabel|TestIssueList|TestDiscussionList' -count=1` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: production test assertion read の model/query-builder 化（2026-12-10）

`database/seeders` testsのlabels/workspaces clearを`db.Exec("DELETE ...")`からquery-builder `Delete`へ、legacy password migration testsのpassword/password_hash確認をraw `QueryRowContext`から`model.Query[models.User]`へ移した。`go test ./database/seeders -count=1` と `go test ./tests/feature -run 'TestLaravelLogin(MigratesLegacyArgonPasswordThroughModelAction|SkipsMigrationForLegacyPasswordBeyondBcryptLimit)' -count=1 -v` を通した。UI surfaceは触っていないため `make test-storybook` は省略した。
## 実装ログ: workspace-scoped route table の prefix group 化（2026-12-10）

59件あった `/w/{workspace}` repetitionを `scoped := route.Prefix("/w/{workspace}")` へ集約し、issue/discussion/label/workspace delete/preview registrationをresource-local pathへ短縮した。route name/method/middleware/URL contractは変更していない。`go test ./tests/feature -run 'TestWorkspace|TestIssueList|TestIssueDetail|TestDiscussionList|TestDiscussionDetail|TestLabel' -count=1` を通した。route table構成を変えたため `make test-storybook` も最終確認で実行する。
## 実装ログ: pull route table の nested prefix group 化（2026-12-10）

pull feature middleware group内に `pull := route.Prefix("/pulls")` を入れ、list/create/store/detail/files/comments/status/merge/edit/moderation registrationの `/pulls` repetitionを除去した。route name/method/middleware contractは変更していない。`go test ./tests/feature -run 'TestPull' -count=1` を通した。route table構成を変えたため `make test-storybook` も最終確認で実行する。
## 実装ログ: workspace resource route table の nested prefix group 化（2026-12-10）

workspace scoped groupの内側に `issueRoutes` / `discussionRoutes` / `labelRoutes` を作り、issues/discussions/labelsのcollection rootとnested path repetitionをnested prefixへ集約した。route name/URL/handler contractは変更していない。`go test ./tests/feature -run 'TestIssue|TestDiscussion|TestLabel' -count=1` を通した。route table構成を変えたため `make test-storybook` も最終確認で実行する。
## 実装ログ: view helper URL/ref function ownership の support 化（2026-12-10）

issue/pull list URL builderとstatus/label URL helperをfilter ownerである `support/issueload` / `support/pullload` へ移し、`ShortRef` を `support/pullgit` へ移した。`support/viewfuncs` のhandler依存をなくし、support→handler依存をarchitecture testで禁止した。対象package testとissue/pull list feature testを通した。テンプレート出力とURL semanticsを変えない内部移動のため `make test-storybook` は省略した。
## 実装ログ: resource route name prefix group 化（2026-12-10）

issues/discussions/labels/pullsのnested prefix routerへ `.Name("<resource>.")` を付け、個別登録からresource名のrepetitionを外した。最終nameは従来通り `issues.index` / `discussions.threads.hide` / `pulls.comments.update` 等になることを `routes` testで固定した。一度prefix宣言まで機械置換で空にしてしまいroute duplicate errorになったが、宣言を戻してfeature subsetを通した。route table構成を変えたため `make test-storybook` も最終確認で実行する。
## 実装ログ: workspace collection route table の prefix group 化（2026-12-10）

`/workspaces` collectionのindex/create/store/fragments/eventsをnested prefix+Name prefixへ移した。scoped delete/destroyはcollection pathに属さないためgroup化せず、URL/name contractを維持した。`routes` testにrepresentative workspace fragment name/URI assertionを追加し、workspace feature subsetを通した。route table構成を変えたため `make test-storybook` も最終確認で実行する。
## 実装ログ: label link sync の model/query-builder 化（2026-12-10）

`replaceIssueLabels` / `replaceDiscussionLabels` の重複したraw SQLをshared `replaceLabelLinks` へ集約し、builder subquery delete、model valid-label query、builder insertへ置き換えた。create testではvalid label idのduplicateとbogus idを送ってquiet filteringを確認し、issue edit testではactive link削除とarchived link保持をdatabase assertionで固定した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: schema object listing の query-builder 化（2026-12-10）

`SchemaObjects` のraw sqlite_master readをquery-builder `WhereNotLike` + `OrderBy` + `Pluck`へ置き換えた。`ANALYZE` 後の `sqlite_stat%` とinternal autoindexが漏れず、table/index出力がsort済みであることをactions testで固定した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: classic demo seed SQL の internal compatibility 化（2026-12-10）

plain-SQL `Seed` / `SeedCategories` とclassic seed helpersを `database/demoseed` から `internal/store/seed_demo.go` へ移し、root側は `SeedModels`中心のproduction implementationだけにした。seed corpusはfrozen comparison copyとして意図的に重複させ、classic store testsとproduction seeders testsを通した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: production demo seed implementation の seeders ownership 化（2026-12-10）

`database/demoseed` のmodel/query-builder demo corpusを `database/seeders/demo_data.go` へ移し、exported `SeedModels`をprivate `seedDemoModels`へ畳んだ。architecture inventoryから空になったpackageを外し、classic frozen copy commentも新しいowner名へ更新した。seeders testsとarchitecture testを通した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: route integer parameter parse の `Request.PathInt` 化（2026-12-10）

issues/discussions/labels/pulls/sub-resource handlersとdiscussion load helperに残っていたmanual `strconv.ParseInt(PathValue)`を `Request.PathInt` へ置き換えた。non-integer issue/label/thread/reply idが404になることをfeature assertionsで固定した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: resource list query の framework pagination 化（2026-12-10）

`support/pager` にlegacy capを保つ `ListPage` adapterを追加し、issue/discussion/pull list loaderを `Builder.Paginate` へ置き換えた。eager-loading、sort、total、filter semanticsは変えず、issue/discussion/pull list feature testsを通した。backend query ownership変更だけなので `make test-storybook` は省略した。
## 実装ログ: numeric route parameter constraint 化（2026-12-10）

workspace scoped routesとpull routesに `routing.Number` constraintを付け、non-numeric id/cid/tidがrouter layerで404になるようにした。既存feature assertionは同じ404 contractを確認し、route name testも通した。route table構成を変えたため `make test-storybook` も最終確認で実行する。
## 実装ログ: seeder existence write の `FirstOrCreate` 化（2026-12-10）

master labelとdemo userのcount+createを `model.FirstOrCreate` へ置き換えた。categories/workspaceは個別row idempotenceではなくtable-empty conditional contractなので従来形を残した。seeders testsを通した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: runtime bcrypt auth の framework hash 化（2026-12-10）

`actions.AuthenticateUser` のbcrypt verification/migrationとregister hash生成をframework hashへ切り替え、bcrypt成功時のconfigured-cost rehashを追加した。cost12 fixture userがtest config cost4へlogin時に移ることをfeature assertionで固定した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: bcrypt credential check の `auth.Validate` 化（2026-12-10）

`Options.Users` にname login用のmodel users providerを登録し、`actions.AuthenticateUser` のbcrypt検証/rehashをframework validationへ移した。legacy Argon2id fallbackとmigrationのみactionに残る。login/rehash/legacy migration系feature testを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: bcrypt compatibility helper の frozen internal 分離（2026-12-10）

classic store/web専用のbcrypt helperを `internal/legacybcrypt` へ移し、`support/passwordauth` からframework hashと重複する関数を外した。production-owned demo seedとfeature fixtureはframework hash primitiveを使う。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: pull route model binding の直接利用（2026-12-10）

`pullload.PullFromRoute` を公開し、pull detail/edit/status/pin repairのmanual path parse+ID lookupを置き換えた。routeを持たないCLI/API向けには `PullByID` を残す。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: workspace-scoped mutation route binding（2026-12-10）

`issueload.IssueFromRouteInWorkspace` / `discussionload.DiscussionFromRouteInWorkspace` を追加し、edit/delete/eventsのmanual path parse+workspace lookupを置き換えた。canonical redirect用loaderとCLI/API向けID lookupは残る。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: label route model binding の共有化（2026-12-10）

`labelload.FromRouteVisible` を追加し、label edit/archiveのmanual path parse+scope checkを置き換えた。別workspace-owned labelのedit/archiveが404であることをfeature assertionへ追加した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: API token persistence の model 化（2026-12-10）

`models.APIToken` を追加し、token create/resolve/list/deleteをmodel create・relationship eager load・model queryへ移した。plaintext非保持、hash primary key、missing token no-op/not-found semanticsは変えない。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: label link attach の relationship 化（2026-12-10）

検証済みlabel IDのpivot insertを `model.Attach` へ移した。archived-link retentionのためdelete側はcustom logicのままである。duplicate input toleranceとarchived link retentionのfeature testを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: issue comment write の model builder 化（2026-12-10）

comment update/delete/hideとparent issue touchをtable queryからtype-aware model builderへ移した。optimistic concurrencyとmoderation semanticsは変えない。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: pull comment write の model builder 化（2026-12-10）

pull comment update/delete/hideとparent pull touchをtable queryからtype-aware model builderへ移した。optimistic concurrencyとmoderation semanticsは変えない。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: discussion post write の model builder 化（2026-12-10）

thread/reply/answer/moderation writeをtable queryからtype-aware model builderへ移した。reply chainのcorrelated EXISTSだけaliased raw queryに残る。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: workspace/label write の model builder 化（2026-12-10）

workspace countとlabel optimistic updateをtable queryからtype-aware model builderへ移した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: issue/discussion write の model builder 化（2026-12-10）

issue/discussion update/patch/statusとanswer clearをtable queryからtype-aware model builderへ移した。conditional timestampとoptimistic concurrencyは変えない。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: pull state write の model builder 化（2026-12-10）

pull update/delete/close/reopen/merge completionをtype-aware model builderへ移した。merge reservation acquire/releaseはupdated_atを触らないcontractのためraw queryに残る。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: demo seed pivot の relationship 化（2026-12-10）

demo seedのissue-label pivot insertを `model.Attach` へ移した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: timeline read の relationship 化（2026-12-10）

issue/pull commentとdiscussion threadのread loaderを `model.Related` 経由へ移し、Issue comments relationshipを追加した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: change feed persistence の model 化（2026-12-10）

changes tableのinsert/list/purgeを `models.Change` 経由へ移した。aggregate high-water markだけraw queryに残る。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: issue list filter の relationship 化（2026-12-10）

issue listのlabel/author filterを `WhereHas` へ移し、issue_labels/usersのhand-written correlated subqueryをread pathから除去した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: child timeline create の CreateRelated 化（2026-12-10）

issue/pull commentとdiscussion thread/reply creationを `model.CreateRelated` へ移した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: discussion reply chain の relationship 化（2026-12-10）

reply writeのcorrelated raw EXISTSを `WhereHas("thread")` へ移した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: label retention subquery の model 化（2026-12-10）

archived label subqueryをmodel-generated selectへ移した。dynamic pivot deleteだけraw queryに残る。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: auth view の named route 化（2026-12-10）

`routePath` helperを追加し、login/register viewのform actionとmode switching linkをnamed route生成へ移した。relative URL outputは変えない。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: layout navigation の named route 化（2026-12-10）

layout内のresource/auth/locale linkとlogout actionを `routePath` へ移した。relative URL outputは変えない。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: issue list/form/delete view の named route 化（2026-12-10）

issue collection/show/create/events/destroyへのstatic pathを `routePath` へ移した。detail/comment actionのnested pathは次slice以降。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: issue detail view の named route 化（2026-12-10）

issue detailのedit/status/markdown/delete/comment store/detail events pathを `routePath` へ移した。label filter queryとshared comment action baseは残る。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: server-side routePath ownership の抽出（2026-12-10）

relative named route helperを `support/routepath` へ分離し、issue status redirectへ適用した。backend/internal変更のため `make test-storybook` は省略した。
## 実装ログ: discussion list/form/delete view の named route 化（2026-12-10）

discussion collection/show/create/events/destroyへのstatic pathを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: discussion detail view の named route 化（2026-12-10）

discussion detail/edit/markdown/delete/answer/post create pathを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: workspace view の named route 化（2026-12-10）

workspace collection/create/events/fragment/issue/delete pathを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: label view の named route 化（2026-12-10）

label collection/store/edit/archive pathを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: pull view の named route 化（2026-12-10）

pull collection/show/create/files/events/edit/merge/status/repair/comment pathを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: issue comment mutation redirect の named route 化（2026-12-10）

issue comment create/delete/hide redirectを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: issue mutation URL の named route 化（2026-12-10）

issue create/store/edit/update/destroyのserver-side URLを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: pull state mutation redirect の named route 化（2026-12-10）

pull status/repair/merge redirectを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: pull comment mutation redirect の named route 化（2026-12-10）

pull comment create/delete/hide redirectを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: discussion mutation URL の named route 化（2026-12-10）

discussion create/store/edit/update/destroyのserver-side URLを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: discussion nested mutation redirect の named route 化（2026-12-10）

discussion post/reply/answer/hide/delete redirectを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: issue comment form URL の named route 化（2026-12-10）

issue comment edit/delete form action/cancelを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: pull comment form URL の named route 化（2026-12-10）

pull comment edit/delete form action/cancelを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: discussion post form URL の named route 化（2026-12-10）

discussion thread/reply edit/delete form action/cancelを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: discussion detail URL helper の重複排除（2026-12-10）

未使用化したhardcoded `discussionload.URL` とwrapperを削除した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: label mutation URL の named route 化（2026-12-10）

label store/update/archive redirectとedit form actionを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: workspace entry redirect の named route 化（2026-12-10）

workspace create/home redirectを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: pull mutation URL の named route 化（2026-12-10）

pull create/edit/updateのserver-side URLを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: issue list query URL の named route 化（2026-12-10）

issue status/label/page/fragment query URL生成を `routepath` へ移した。backend/internal変更で出力path/queryは不変のため `make test-storybook` は省略した。
## 実装ログ: pull list query URL の named route 化（2026-12-10）

pull status/page query URL生成を `routepath` へ移した。backend/internal変更で出力path/queryは不変のため `make test-storybook` は省略した。
## 実装ログ: discussion list query URL の named route 化（2026-12-10）

discussion filter/page/fragment query URL生成を `routepath` へ移した。backend/internal変更で出力path/queryは不変のため `make test-storybook` は省略した。
## 実装ログ: pull file line URL の named route 化（2026-12-10）

diff line comment open URLのbaseを `routepath` へ移した。backend/internal変更で出力path/query/fragmentは不変のため `make test-storybook` は省略した。
## 実装ログ: discussion category filter URL の named route 化（2026-12-10）

discussion category badge linkを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: shared comment action URL の named route 化（2026-12-10）

issue/pull comment edit/hide/unhide/deleteリンクを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: discussion post action URL の named route 化（2026-12-10）

thread/reply edit/hide/unhide/deleteリンクを `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: detail live list URL の named route 化（2026-12-10）

issue/discussion detailの `data-live-list` を `routePath` へ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: workspace destroy route binding/redirect の整理（2026-12-10）

workspace削除を `FromRoute` bindingとnamed redirectへ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: pull create form URL の named route 化（2026-12-10）

pull create form action/cancelを `routepath` へ移した。backend/internal変更で出力pathは不変のため `make test-storybook` は省略した。
## 実装ログ: live fragment endpoint の named route 化（2026-12-10）

detail live-updateのfragment URLをbase path連結から個別named routeへ移した。`node --check resources/static/live-updates.js` とfocused feature testsを確認し、template/static surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: detail auxiliary link の route base 化（2026-12-10）

issue label filter/login nextリンクのpath baseをnamed routeへ移した。template surfaceを触ったため `make test-storybook` を実行した。
## 実装ログ: markdown issue reference URL の named route 化（2026-12-10）

production markdownのissue参照link生成を `routepath` へ移し、legacy comparison rendererはcontext-freeなfrozen path生成に残した。storybook専用buildではlinkify自体を無効化するためstub signatureだけ追従した。focused feature testsと `make test-storybook` を実行した。
## 実装ログ: change high-water mark の model aggregate 化（2026-12-10）

`LatestChangeSeq` を `model.Builder.Max[*int64]` へ移し、empty tableが0へ写ることをaction testで固定した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: discussion nested route lookup の relationship query 化（2026-12-10）

thread/reply編集系loaderを全件eager load+scanからsummary parent+relationship queryへ移し、dead化したprivate full-detail route lookup helperを削除した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: pull merge lease write の model builder 化（2026-12-10）

merge reservation acquire/releaseをtype-aware model builderへ移し、`updated_at` self-assignmentで非touch contractを保った。reservation/release後にtimestampが変わらないことをfeature assertionで固定した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: canonical workspace redirect の current route generation 化（2026-12-10）

cross-workspace redirectをpath prefix連結からmatched named route生成へ移した。issue/discussion detail/markdown/fragmentのcanonical redirect testを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: label link replacement の relationship sync 化（2026-12-10）

issue/discussion label replacementをdynamic pivot deleteからrelationship read/detach/attachへ移した。archived link retentionとduplicate/invalid input filteringのfeature testを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: error page classification の route name 化（2026-12-10）

localized error key選択をURL path文字列匹配から `RouteIs` へ移した。focused error/mutation feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: hide reason 入力の declarative validation 化（2026-12-10）

comment moderation endpointのhide reason bindingを `moderation.HideForm` + framework validationへ寄せ、deadになっていたdiscussion detailの旧helperを削除した。issue/discussion moderation feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: enum mutation 入力の declarative validation 化（2026-12-10）

issue/pull status、label archive、discussion answer、merge methodのfinite vocabularyをframework validationへ寄せた。focused issue/discussion/label/pull feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: fragment ID query parsing の共通化（2026-12-10）

live fragment endpointの `ids` 解析を `support/partial.IDSet` へ集約し、issue/discussion/pullの重複parserを削除した。3 resourceのfragment feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: markdown preview URL の route 生成化（2026-12-10）

markdown preview endpointをlocale middlewareでnamed routeから生成し、layoutの `data-preview-url` 経由で `markdown-editor.js` へ渡した。workspace-scoped/workspace-less pageのfeature assertions、preview endpoint tests、`node --check`、`make test-storybook` を確認した。
## 実装ログ: markdown preview 入力境界の確認（2026-12-10）

preview入力をframework bindingへ寄せるsliceを試し、global `TrimStrings` がroute `Without` で外せずmarkdown leading whitespaceが失われることを確認したためraw form再読へ戻した。whitespace preservation regression testを追加し、backend-only確認のため `make test-storybook` は省略した。
## 実装ログ: pull files redirect の named route 化（2026-12-10）

anchored pull comment作成後のfiles redirectを `pulls.files` から生成するようにした。plain/anchored/edge-whitespace comment feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: locale endpoint 判定の route name 化（2026-12-10）

production locale resolutionが `RouteIs("locale")` を使うようにし、fallback側のpath判定はfrozen boundaryへ残した。locale/referer/i18n feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: production authURL template func の退役（2026-12-10）

named route移行後に参照がなくなった `authURL` をproduction viewfuncsから削除した。auth/i18n feature testsを確認し、render output unchangedのbackend cleanupなので `make test-storybook` は省略した。
## 実装ログ: preview workspace lookup の route model binding 化（2026-12-10）

scoped previewのworkspace lookupをcountなし `RefFromRoute` へ移し、unknown workspaceの404 regression testを追加した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: discussion list query の framework binding 化（2026-12-10）

discussion listのanswered/sort/pageを `QueryInto` + validation rulesへ移し、bogus sort/pageがdefaultへ落ちる regression assertionを追加した。backend query parsingのみのため `make test-storybook` は省略した。
## 実装ログ: issue list query の framework binding 化（2026-12-10）

issue listのstatus/sort/page/labelを `QueryInto` + validation rulesへ移し、invalid valuesがlegacy defaultへ落ちる regression assertionを追加した。backend query parsingのみのため `make test-storybook` は省略した。
## 実装ログ: pull list query の framework binding 化（2026-12-10）

pull listのstatus/sort/pageを `QueryInto` + validation rulesへ移し、invalid optional sort/page fallbackとunknown status 404をcustom pull harnessで確認した。repo-dependent pull境界なのでlaraveltest化はせず、backend-only変更として `make test-storybook` は省略した。
## 実装ログ: list fragment query生成の route params 化（2026-12-10）

issue/discussionのfragment URL生成をindex URL文字列の切り出しから共有 `urls.Params` へ移した。既存filter/fragment feature testsを確認し、backend URL生成のみのため `make test-storybook` は省略した。
## 実装ログ: discussion replies thread query の declarative validation 化（2026-12-10）

replies fragmentのrequired `thread` idを `QueryInto` + `rule.Required/rule.Min` へ移し、missing/bogus/zeroの400 regression assertionsを追加した。backend query validationのみのため `make test-storybook` は省略した。
## 実装ログ: issue comment write scope の relationship query 化（2026-12-10）

issue comment update/delete/hideのparent scopeを `model.Related` へ移し、comment CRUD/moderation feature testsを確認した。backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: pull comment write scope の relationship query 化（2026-12-10）

pull comment update/delete/hideのparent scopeを `model.Related` へ移し、comment edit/delete/hide feature testsを確認した。repo-independentなDB write scopeだけの変更で、pull harnessはproduction actionsを共有するため backend-onlyとして `make test-storybook` は省略した。
## 実装ログ: discussion thread write scope の relationship query 化（2026-12-10）

thread update/delete/hide/answer/validation lookupのparent scopeを `model.Related(...,"threads")` へ移した。reply側が持つ `WhereHas("thread")` はdiscussion chain検証として残る。thread post/moderation feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: discussion reply write scope の relationship query 化（2026-12-10）

reply write queryのrootをthreadの `comments` relationshipへ移し、discussion chain検証は `WhereHas("thread")` に残した。あわせてcategory変更時のanswer clear残差も `discussionThreadQuery` へ揃えた。moderation/category-change feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: issue workspace scope の relationship query 化（2026-12-10）

issue list/detail lookupとAPI patch writeのworkspace scopeをworkspace `issues` relationshipへ移した。label visibility内のworkspace条件はlabel ownershipなので残る。canonical workspace redirect/not-foundとlist feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: discussion workspace scope の relationship query 化（2026-12-10）

discussion list/summary/detail lookupをworkspace `discussions` relationshipへ移し、見落としていた `IssueInWorkspace` もrelationship queryへ揃えた。canonical workspace redirectとlist feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: form trim 二重実装の整理（2026-12-10）

auth/label formの手動 `TrimSpace` を削除し、whitespace auth validationとlabel create validation feature testsでglobal middleware semanticsを確認した。backend input handlingのみのため `make test-storybook` は省略した。
## 実装ログ: list search query trim の middleware 一元化（2026-12-10）

issue/discussion/pull listの手動query trimを削除し、leading/trailing space付き検索語のregression assertionsを追加した。backend query handlingのみのため `make test-storybook` は省略した。
## 実装ログ: draft cleanup cookie付与の helper 統一（2026-12-10）

issue/discussion create/editで重複していた `zatudan_draft_posted` cookie literalを `draft.WithCookie` へ寄せ、pullと同じownerへ統一した。draft cleanup assertionsを持つcreate feature testsを確認し、backend response assemblyのみのため `make test-storybook` は省略した。
## 実装ログ: pull file comment query URL の route params 化（2026-12-10）

diff行comment URLをfiles baseへの `url.Values` 手動連結から `pulls.files` named route params生成へ移し、fragmentだけを行側で追加する形にした。diff/open-comment feature testを確認し、backend URL生成のみのため `make test-storybook` は省略した。
## 実装ログ: legacy AuthURL helper の frozen web 移動（2026-12-10）

classic-only `AuthURL` をproduction supportからinternal/webへ移し、frozen auth testsを確認した。backend helper整理のみのため `make test-storybook` は省略した。
## 実装ログ: classic locale middleware/endpoint の frozen web 移動（2026-12-10）

stdlib `WithLocale`/`SetLocale`とrequest context locale stateをinternal/webへ移し、production uimessagesからdeadなcontext ownerを削除した。classic locale testsを確認し、backend boundary整理のみのため `make test-storybook` は省略した。
## 実装ログ: pull open-line query の framework binding 化（2026-12-10）

pull filesのopen-line queryを `QueryInto` / declarative rulesへ移し、invalid sideでformを開かないregression testを追加した。テンプレート/CSSの変更はないため `make test-storybook` は省略した。
## 実装ログ: label archive input の framework binding 化（2026-12-10）

label archive inputを `ValidateInto` へ移し、invalid enumがlabelを変更せず400になるregression testを追加した。テンプレート/CSSの変更はないため `make test-storybook` は省略した。
## 実装ログ: discussion nested route model binding（2026-12-10）

thread/reply編集系の `{tid}`/`{cid}` 抽出をrelationship `FromRoute` へ移し、existing nested route regression testsを確認した。テンプレート/CSSの変更はないため `make test-storybook` は省略した。
## 実装ログ: discussion answer target の relationship route binding 化（2026-12-10）

answer endpointのmanual `PathInt` を削除し、対象threadをdiscussion relationship経由でroute bindingした。別discussionのthread idが404になるregression testを追加した。テンプレート/CSSの変更はないため `make test-storybook` は省略した。
## 実装ログ: path-derived ResolveLocale wrapper の退役（2026-12-10）

production error rendererを `RouteIs("locale")` 版へ寄せ、fallback/internal webは各boundaryでexplicit booleanを渡すようにした。shared `ResolveLocale` wrapperを削除し、localized error/classic locale/fallback feature testsを確認した。テンプレート/CSSの変更はないため `make test-storybook` は省略した。
## 実装ログ: label link replacement の relationship Sync 化（2026-12-10）

active valid inputにarchived linked labelsを畳み込んだdesired keysを `model.Sync` へ渡し、manual detach/attach diffを削除した。archived link retention feature testを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: workspace resource creation の CreateRelated 化（2026-12-10）

issue/discussion insertをworkspace relationship経由へ移し、foreign key assignmentをframework metadataへ委譲した。create/partial/validation feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: workspace label creation の CreateRelated 化（2026-12-10）

workspace scoped label insertを `Workspace.Labels` relationship経由へ移し、shared labelはstandalone createへ残した。label management/duplicate/archived restore feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: Accept-Language parser ownership の shared 化（2026-12-10）

test専用 `WantsJapanese` exportを削除し、q-value table testを `support/uimessages` owner testへ移した。package testsとclassic web testsを確認し、backend boundary整理のみのため `make test-storybook` は省略した。
## 実装ログ: legacy ParsePage helper の退役（2026-12-10）

framework query binding移行後にunusedとなった `pager.ParsePage` を削除した。list feature testsを確認し、backend cleanupのみのため `make test-storybook` は省略した。
## 実装ログ: simple model update の automatic touch 化（2026-12-10）

issue/discussion/pullのunconditional updateとpull reopenから手動 `updated_at` を削除し、builder touchへ委譲した。edit/conflict/reopen feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: forgiving form scalar の typed binding 化（2026-12-10）

issue/discussion label inputを `QuietPositiveID` のsliceとしてbindし、discussion reply `thread_id` をcustom text unmarshalerへ移した。quiet filteringとbody error付け替えはlegacy wire adapterとして残ることをdecisions/pitfallsへ記録した。focused issue/discussion form/reply feature testsを確認し、backend-only変更のため `make test-storybook` は省略した。
## 実装ログ: database-backed validation の declarative rule 化（2026-12-10）

register usernameを `model.Unique`、discussion categoryを `model.Exists` で検証するようにした。action側のrace-safe sentinel errorとの分担と、quiet filteringなlabel inputへ適用しない理由をdecisions/pitfallsへ記録した。unknown categoryのfeature regressionを追加し、register/discussion validation testsを確認した。backend validationのみの変更でtemplate/CSSは触らないため `make test-storybook` は省略した。
## 実装ログ: scoped label uniqueness の declarative rule 化（2026-12-10）

label create/updateのduplicate preflightをkind/workspace scope付きの `model.Unique` へ移した。createのarchived restore例外、updateでimmutable kind/scopeをroute modelから使う理由、action側constraint翻訳を残す境界をdecisions/pitfallsへ記録した。duplicate update regressionを追加し、label create/update/restore/partial feature testsを確認した。template/CSSは変更していないため `make test-storybook` は省略した。
## 実装ログ: machine datetime の Laravel view date 化（2026-12-10）

issue/discussion/pullの `<time datetime>` を `.Format` method直呼びからframeworkの `date` functionへ移した。localizedな人間向け表示は `fmtTime` に残す判断をdecisionsへ記録した。focused list/detail feature testsと `make test-storybook` を確認した。
## 実装ログ: label workspace visibility の model scope 化（2026-12-10）

shared-or-own workspace label条件を `LabelVisibleInWorkspace` parameterized scopeへ集約し、label picker/route lookup/issue search/link replacementから `.Scope` で使うようにした。kind/archivedをscopeへ入れない理由をdecisionsへ記録した。label visibility/search/link retentionのfocused feature testsを確認し、backend query整理のみのため `make test-storybook` は省略した。
## 実装ログ: mutation redirect fragment の response helper 化（2026-12-10）

issue/pull comment作成・moderation、discussion post/answer/reply系のPRG redirectで `#comments` / `#comment-N` / `#thread-N` を手動連結せず、named route生成済みのdetail URLへ `Response.WithFragment` で付けるようにした。validation redirect-backも同じhelperへ揃え、cancel linkやview model hrefはresponse redirectではないため対象外にした。`go test ./...` が通り、template/CSS/JSは変更していないため `make test-storybook` は省略した。
## 実装ログ: label ownership ordering の framework ordering 化（2026-12-10）

visible label name lookupのworkspace-own-first orderingを `(workspace_id IS NULL)` raw expressionから `InOrderOf("workspace_id", wsID, nil)` + `OrderBy("id")` へ移した。visible scope外のworkspaceが候補に入らない前提と、exact equivalentのないsearch predicateへraw SQLを残す境界をdecisionsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。
## 実装ログ: created_at ordering の Latest/Oldest 化（2026-12-10）

issue/pull/discussion list sort、comment/thread/reply timeline、API token listの `created_at` orderingをframeworkの `Latest`/`Oldest` へ移し、id tie-breakとwire sort contractは変えない。label nameのようなchronologicalでないorderingは `OrderBy` に残す判断をdecisionsへ記録した。backend query整理のみのため `make test-storybook` は省略した。
## 実装ログ: existence probe の Exists 化（2026-12-10）

optimistic-concurrency failure後のmissing/conflict判定、answer target ownership確認、API token有無、master/demo seedingのempty判定を `Count`/`First` から `Exists` へ移した。workspace削除制限のようなcardinality queryと、更新対象やformat確認にrow内容が必要な `First`/`Find` は残す判断をdecisionsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。
## 実装ログ: workspace route key の RouteKeyName 化（2026-12-10）

`Workspace.RouteKeyName` をslugへ宣言し、workspace route lookupを `FromRoute` へ寄せた。canonical Workspace modelを持つissue/discussion/label/shell系のnamed route生成ではslug文字列ではなくmodelを渡すようにし、raw path valueやform入力slugだけを持つ境界はstringのまま残した。`go test ./...` が通り、template/CSS/JSは変更していないため `make test-storybook` は省略した。
## 実装ログ: simple equality predicate の WhereEq/OrWhereEq 化（2026-12-10）

production query builderの固定 `=` predicateを `WhereEq`/`OrWhereEq` へ揃え、dynamic column equalityと `sqlite_master` metadata queryも同じvocabularyへ寄せた。substring search、conditional CASE、aliased correlated EXISTSはexact equivalentがないため残し、範囲比較は次sliceへ分ける判断をdecisionsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: simple comparison predicate の comparison helper 化（2026-12-10）

merge lease expiryの `<=` とchange feed pagination/purgeの `>`/`<` を `OrWhereLe`/`WhereGt`/`WhereLt` へ移した。前sliceで範囲比較をoperator formへ残した記録は、helper不存在ではなく slice scope だったとdecisionsで修正した。conditional CASE、column increment、substring search、aliased correlated EXISTSは単純comparisonで表せないため残す。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: merge lease predicate の model scope 化（2026-12-10）

pull delete/close/reserve/unreserved mergeに重複していたmerge lease否定条件を `PullRequestMergeLeaseInactive` parameterized scopeへ集約した。statusやtoken ownershipはcallerごとの組合せが違うためscopeへ入れない判断、および `Builder.Scope` がOR条件を自動groupingするためscope本体へ手動 `WhereGroup` を重ねない判断をdecisions/pitfallsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: discussion answer predicate の scope reuse（2026-12-10）

`is_answer = true` を `DiscussionThreadAnswered` plain model scopeへ切り出し、answer aggregate用relationship methodとanswer mark/clear write queryで共有した。relationship tagがmethod lookupを要求するため薄い `Answered` methodは残す境界をdecisions/pitfallsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: title/body search predicate の model scope 化（2026-12-10）

issue/pull/discussion listに重複していたcase-insensitive title/body substring predicateを、modelごとのparameterized scopeへ集約した。`WhereLike` のwildcard semanticsとgeneric builder制約により型共通scopeにできない境界をdecisions/pitfallsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: 単腕conditional query clause の Builder.When 化（2026-12-10）

optimistic-concurrencyのexpected version、issue/pull/discussion optional filter、workspace count projectionを `Builder.When` へ移した。if/elseやloopを無理に `When` へ入れない境界と、generic builder型をclosureへ明示する理由をdecisionsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: label visibility scope の grouping ownership 正規化（2026-12-10）

`LabelVisibleInWorkspace` 本体に残っていた手動 `WhereGroup` を削除し、`.Scope` の自動groupingへ委譲した。前sliceで記録したscope grouping規約へ既存scopeを揃えるbackend cleanupであり、SQL意味は変えない。`go test ./...` が通り、template/CSS/JSは変更していないため `make test-storybook` は省略した。

## 実装ログ: pull open state predicate の model scope 化（2026-12-10）

close/reserve/unreserved merge/list defaultに重複していたopen pull条件を `PullRequestOpen` scopeへ集約した。closed/mergedやerror classificationをscopeへ入れない判断をdecisionsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: active label predicate の model scope 化（2026-12-10）

link validation/name lookup/demo seedingに重複していたarchivedでないlabel条件を `LabelActive` scopeへ集約した。管理画面のdynamic archived filterとvalidation rule APIを対象外にする判断をdecisionsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: API token primary key delete の model.Delete 化（2026-12-10）

plaintext/stored hashによるAPI token revokeをbuilder queryから `model.Delete` へ移した。endpointごとのmissing semantics翻訳と、relationship-scoped/bulk deleteを対象外にする境界をdecisionsへ記録した。`go test ./...` が通り、backend write整理のみのため `make test-storybook` は省略した。

## 実装ログ: nullable workspace equality の WhereEq nil pointer 化（2026-12-10）

label restore lookupのshared-or-owned workspace分岐を `WhereEq("workspace_id", nullableID(wsID))` へ集約した。frameworkのnil pointer equality semanticsと、explicit null-only queryへ広げない境界をdecisions/pitfallsへ記録した。`go test ./...` が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: primary key read の Builder.Find 化（2026-12-10）

issue/discussion/pull detail loader、nested comment/thread read、discussion delete/answer setupのprimary key equality + `First` を `Builder.Find` / `model.Find` へ移した。relationship-scoped readでもbuilderのscope/eager loadingを保てること、write predicateとexistence probeを対象外にする境界をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: label kind predicate の model scope 化（2026-12-10）

label create/link validation/picker/search/demo seedingに重複していたkind equalityを `LabelOfKind` parameterized scopeへ集約した。active/visibilityと合成しない判断、およびvalidation rule APIへmodel scopeを渡せない境界をdecisionsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: merge reservation ownership predicate の model scope 化（2026-12-10）

pull merge releaseとreservation付きmerge completionに重複していたmerge_token ownership equalityを `PullRequestMergeReservationOwnedBy` parameterized scopeへ集約した。open status/inactive leaseとの合成をcallerへ残す判断と、error classificationを対象外にする境界をdecisionsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend write整理のみのため `make test-storybook` は省略した。

## 実装ログ: workspace ByID lookup の Builder.Find 化（2026-12-10）

`support/workspace` のdynamic column helperを解体し、id readを `Builder.Find`、slug readをexplicit equality、route readを `FromRoute` へ揃えた。count projectionだけを共通query builderへ残す判断と、dynamic lookup helperの落とし穴をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: label create の FirstOrCreate 化（2026-12-10）

`CreateLabel` の手動read-then-createを `model.FirstOrCreate` へ置き換え、kind/name/workspace_idをlookup identity、color/archivedをcreate-only valuesへ分けた。archived label restoreをexplicit updateとして残す判断と、unique index前提の落とし穴をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend write整理のみのため `make test-storybook` は省略した。

## 実装ログ: activity sort ordering の model scope 化（2026-12-10）

issue/discussion/pull listに重複していたnewest/oldest orderingとid tie-breakerをmodel別activity order scopeへ集約した。fixed chronological eager loadingとfrozen classic comparison storeを対象外にする判断、およびgeneric scopeのschema適合限界をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: user name predicate の model scope 化（2026-12-10）

token administration、legacy password migration、issue author filterに重複していたexact `users.name` equalityを `UserNamed` parameterized scopeへ集約した。framework auth内部のcredential lookupを対象外にする境界をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: workspace slug predicate の model scope 化（2026-12-10）

workspace delete/support lookup/demo seedingに重複していたexact `workspaces.slug` equalityを `WorkspaceWithSlug` parameterized scopeへ集約した。`Find`/`FromRoute`/slug scopeの分担と、route key scopeをroute bindingの代わりにしない境界をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: loaded parent activity bump の model.Update 化（2026-12-10）

issue/pull comment作成、discussion post/reply作成、answer移動で、存在確認にload済みのparent modelへ `model.Update` を使い、builderのmanual id equalityを削除した。child `created_at` に揃えるtimestampやanswer移動のexplicit clockはvaluesに残し、conditional status/optimistic concurrency/merge lease/multi-row writeはbuilderへ残す境界をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend write整理のみのため `make test-storybook` は省略した。

## 実装ログ: discussion reply parent predicate の WhereBelongsTo 化（2026-12-10）

discussion reply write chainでthreadがdiscussionへ属することを確認する `discussion_id` equalityを `WhereBelongsTo` へ移し、foreign key名をrelationship metadataへ委譲した。rootのthread/comment scopeとmissing error翻訳はactionへ残す判断をdecisionsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: seed category rows の CreateMany 化（2026-12-10）

master/demo seedingの独立したfixed discussion category rowsを `model.CreateMany` へ移し、lookup-or-create labelsやparent-linked demo graphへ広げない境界と、package-level fixture sliceをcopyして渡す落とし穴をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend seed write整理のみのため `make test-storybook` は省略した。

## 実装ログ: seed graph ownership write の CreateRelated 化（2026-12-10）

demo seedingのworkspace→issues/discussions、issue→comments、discussion→threads、thread→commentsでmanual parent foreign keyをやめ、 `model.CreateRelated` へ移した。category reference keyとlabel `Attach`、fixture timestampは残す境界とparent永続化の落とし穴をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend seed write整理のみのため `make test-storybook` は省略した。

## 実装ログ: discussion category reference の Associate 化（2026-12-10）

discussion create/seedでload済みcategoryから `model.Associate` でbelongs_to referenceを設定し、child literalへのmanual `category_id` copyを削除した。optimistic update/query predicateへは広げない境界と、Associateが保存もvalidationもしない落とし穴をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend write整理のみのため `make test-storybook` は省略した。

## 実装ログ: issue label filter の WhereRelationEq 化（2026-12-10）

issue listのlabel id dropdown filterを `WhereHas` callbackから `WhereRelationEq` へ移した。multi-condition/scopeを持つlabel/author searchとnested write chainはcallbackへ残す判断をdecisionsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: API token create の relationship ownership 化（2026-12-10）

`User.APITokens` has_many metadataを追加し、API token発行のmanual `user_id` assignmentを `CreateRelated` へ移した。hash primary keyとinverse read pathを残す境界をdecisionsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend write整理のみのため `make test-storybook` は省略した。

## 実装ログ: label workspace visibility の relationship predicate 化（2026-12-10）

`LabelVisibleInWorkspace` のworkspace-owned側equalityを `OrWhereBelongsTo` へ移し、shared master rowのNULL条件だけをrelationship外contractとして残す判断をdecisionsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: surrogate key ordering の Oldest 化（2026-12-10）

seed workspace fallbackとlabel duplicate tiebreakでid昇順が「最も古いrowを選ぶ」意味を持つ2箇所を `Oldest("id")` へ移した。lexical orderingやtest-only deterministic orderingへ広げない判断をdecisionsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend query整理のみのため `make test-storybook` は省略した。

## 実装ログ: seed sibling rows の CreateManyRelated 化（2026-12-10）

demo seedingのissue comments、discussion threads、thread repliesをparent配下のbatch createとして `CreateManyRelated` へ移した。cross-table insert groupingをcontractにしない境界とcopyback mutationの落とし穴をdecisions/pitfallsへ記録した。`go test ./...` / `go vet ./...` / gofmt が通り、backend seed write整理のみのため `make test-storybook` は省略した。
