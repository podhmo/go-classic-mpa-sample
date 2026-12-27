# Laravel Go 調査メモ — zatudan 移植実験

調査日: 2026-12-04。対象は公開初週の beta で、一次情報は次の3系統。

- 公式紹介記事: <https://laravel.com/blog/introducing-laravel-for-go>（2026-12-02、Taylor Otwell）
- 公式アプリケーション skeleton: <https://github.com/laravel/go>（default branch `0.x`）
- module docs / API docs: <https://pkg.go.dev/go.laravel.com>（調査時点 `v0.2.0`、2026-12-04 publish）。加えて module 同梱の version-matched Markdown docs（`$(go env GOPATH)/pkg/mod/go.laravel.com@v0.2.0/docs`）を読んだ。

> [!NOTE]
> 元仕様（`docs/ja/prompts.md`）は「no web frameworks, no ORM」だった。本メモと実験は、その制約を意図的に外す移行実験として扱う。mainline に採用するかは別判断。

## 1. Laravel Go の positional

Laravel Go は Laravel の conventions を idiomatic Go へ移した full-stack framework。標準 `net/http` と goroutine の上に構築され、third-party web framework は使われていない。application 自体が `http.Handler` で、`*web.Request` は標準 `*http.Request` を embed する。

blog 上の主張:

- routing, middleware, sessions, authentication, models, queues, workflows, mail, Inertia などを同梱する。
- Laravel Rust より syntax/macro の magic が少なく、compile が速く、agent が書きやすい Go syntax を重視する。
- 新規 app には agent skills が同梱され、coding agent が version に合った docs を読む運用になっている。

beta 注意: 1.0 以前は breaking changes がありうる。初回調査時の skeleton/framework は v0.2.0 だったが、2026-12-09 に本リポジトリの実験は `go.laravel.com v0.3.0` へ追従した。`go.mod` は Go `1.27`。application module は convention として常に `app` で、自分の package は `app/models` のように import する（本リポジトリにそのまま適用すると大きな摩擦点）。

## 2. 公式 skeleton の構造

`laravel/go` clone は framework 本体ではなく application skeleton。主な配置:

| path | 役割 |
| --- | --- |
| `main.go` | `laravel.Run(bootstrap.Options())` |
| `bootstrap/app.go` | routes, middleware, DB drivers, migrations, seeders, commands, schedule, listeners, jobs, services の explicit wiring |
| `routes/web.go`, `routes/api.go` | route 定義。api routes は `/api` prefix |
| `handlers/<resource>/` | resource ごとの handler package。CRUD action は `Index/Create/Store/Show/Edit/Update/Destroy` |
| `models/` | plain Go struct の ORM model |
| `services/services.go` | app-wide dependencies の構築と `services.From(ctx)` |
| `database/migrations/` | forward-only migration。`migrations.All` に登録 |
| `resources/views/` | server-rendered views。`resources/resources.go` で embed |
| `resources/js/pages/` | Inertia React page（skeleton default） |
| `tests/feature/` | HTTP feature test |

重要な点: `laravel.Run` は CLI entrypoint として server / migrate / route:list 等を dispatch するが、`laravel.New(options)` は `http.Handler` を返す。したがって既存 `cmd/zatudan` の flag parsing・`http.Server` lifecycle を保ったまま、Laravel app を front controller として embed できる。

## 3. 今回の MPA と相性がよい部分

### 3.1 server-rendered views

Inertia + React が default だが、views は第一級にサポートされる。`resources/views/*.html` は Go `html/template` ベースで、`web.View("users.index", data)` で render する。dot notation は directory 区切り（`users/index.html` → `users.index`）。

layout は Laravel 独自拡張の `{{block "content" .}}` を使うが、template の基本 syntax は `html/template`。fragment render もあり、`web.View(...).Fragment("form")` で named block だけ返せる。これは既存の `X-Partial` / fragment 再取得と方向が近い。

### 3.2 routing / handler

- handler signature は `func(r *web.Request) *web.Response`。
- routing は `route.Get("/posts/{post}", posts.Show).Name("posts.show")`。
- wildcard `{path...}`、optional parameter、resource routes、group/middleware、fallback を持つ。
- `web.Redirect`, `web.JSON`, `web.View`, `web.Fail`, `web.Abort` を返す。

既存コードが `net/http` の `http.Handler` に深く依存していても、framework に `web.WrapHandler` がある。これは standard handler を Laravel handler へ adapter する。fallback へ現行 `web.New(...)` を mount すれば、strangler fig 方式で 1 route ずつ移せる。

### 3.3 validation / forms

`r.Validate[Input]()` は typed struct へ form/json body を decode し、`validation.For` + `rule.Field` で validate する。validation error は redirect back + old input/error helpers と統合される。現在の手書き form validation を段階的に置き換えられる。

### 3.4 database / models

- SQLite は first-party (`go.laravel.com/db/sqlite`)。pure Go driver で C compiler 不要。
- migration は forward-only。rollback はなく、変更は新 migration を足す。
- model は code generation なしの plain struct。nullable は pointer、`db:",default"` 等で制御。
- query/model は `context.Context` から DB connection/transaction を引く。handler では `r` を渡す。

## 4. 摩擦点・移行コスト

### 4.1 schema の時間表現が合わない

現行 schema は timestamp を UTC unix seconds の INTEGER で保存している。Laravel ORM/model は `time.Time` と precision 付き datetime を前提する。既存 DB をそのまま idiomatic model 化するより、初期は既存 `internal/store` を service として使い、model 移行は別途 schema conversion を設計するべき。

### 4.2 session/auth/CSRF が二重になる

現行アプリは独自 users/sessions/api_tokens、cookie auth、`net/http` `CrossOriginProtection`、独自 CSP/security headers を持つ。Laravel の web middleware group も session/CSRF/auth を持つ。全面移行時にはどちらを authoritative にするか決める必要がある。段階移行で既存 handler へ fallback する間は、Laravel の session middleware を入れると cookie/session semantics が競合し得るので、まずは framework default のまま auth integration しないほうが安全。

### 4.3 renderer / template funcs の資産が大きい

現行 renderer は locale ごとに template set を parse し、`{{IssuesTitle}}` のような message function、`staticURL`, `pullsOn`, `markdown`, pager 等を compile-time に近い形で束ねている。Laravel views へ移すには、これらを `Options.ViewFuncs` に移すか、view model 側へ畳み込む必要がある。`layout.html` も `{{template "content" .Data}}` ではなく Laravel の `{{block "content" .}}` 構造へ直す必要がある。

### 4.4 partial updates / SSE は写経ではない

現行の部分更新は独自 `X-Partial` header + fragment endpoint + SSE hint。Laravel fragments はあるが、SSE は `web.StreamEvents` に置き換える必要がある。クライアント JS (`live-updates.js`, `partial-submit.js`) の contract も同時に見直す必要がある。

### 4.5 package layout と module path

Laravel convention は repository root の `routes/`, `handlers/`, `models/`, `bootstrap/`。現在は `internal/web`, `internal/store`, `cmd/zatudan` 中心。完全移行すると大半の package path と dependency direction が変わる。`internal/` を使い続けることは技術的には可能だが、Laravel の docs/skills が前提とする配置から外れる。

### 4.6 test infrastructure

Laravel testing は `tests.New(t)` + feature test が中心。現在は store contract tests, in-memory storyStore, `httptest` ベースの E2E, storybook がある。移行中は二重写しになるため、まず「Laravel route 経由でも現行 fallback が同じ応答を返す」ことを固定する必要がある。

## 5. 実験で採る移行戦略

現実的なのは greenfield rewrite ではなく strangler fig 方式。

1. `internal/laravelapp` に Laravel app wiring を置く。
2. Laravel route は原則として新規/移行済み route だけ登録する。
3. `route.Handle("/{fallback...}", legacy)` で現行 `internal/web.New` を残す。
4. 既存 `cmd/zatudan` は flag/store/repo/hub 初期化を保持し、`http.Server.Handler` だけ Laravel app へ差し替える。
5. 最初の vertical slice は UI 依存の薄い workspace 一覧などを Laravel handler + Laravel view で実装し、route を legacy から切り離す。
6. その後は resource ごとに store service → validation → template function → partial/SSE の順で置き換える。

この方式なら、一度に全機能を書き直さなくても「Laravel Go が front controller として動いている」状態を維持できる。fallback は temporary で、移行済み route 数が増えたら消す。

## 6. 判断が必要な論点

- auth/session を Laravel へ移すか、現行認証を adapter として残すか。移すなら `users`, `sessions` schema と password hash 形式の migration が必要。
- ORM へ移すか、store 層を service として残すか。model 化するなら timestamp schema conversion が前提。
- Inertia/React へ行かず server-rendered views を使うか。classic MPA を保つなら views のままが自然。
- storybook をどうするか。Laravel views を同じ story 駆動で見る仕組みはできたが、browser-only semantics と multi-book export は別途残る。
- CLI (`cmd/zatu`) は JSON API client なので、API surface を現行どおり `/api/v1` に保つか、Laravel resource API へ改めるか。

## 7. 参考にした docs

version-matched docs のうち特に参照したもの:

- `documentation.md` — 全体目次
- `structure.md` — skeleton layout、`laravel.New` / `laravel.Run` の位置づけ
- `routing.md` — route params, wildcard, fallback, resource routes
- `handlers.md` — lean CRUD handler / input / model lookup
- `responses.md` — `web.View`, `web.JSON`, redirects, streams, `WrapHandler` 関連の response model
- `views.md`, `templates.md` — server-rendered view, layout/block, fragments
- `validation.md` — typed input/rules/error handling
- `database.md`, `models.md`, `migrations.md` — SQLite driver, model convention, forward-only migration
- `middleware.md`, `session.md`, `csrf.md`, `authentication.md` — 現行実装と二重になる領域
- `testing.md` — feature test / RefreshDatabase / test client

## 8. vertical slice 実装で分かったこと（2026-12-04）

- `laravel.New` を既存 `http.Server` の handler に据える構成は成立した。`cmd/zatudan` の flag/store/SSE/repo 初期化を変えずに、Laravel が front controller になっている。
- `route.Fallback(web.WrapHandler(legacy))` でも GET/POST の両方を既存 app へ流せたが、route handler 前の `ParseInput()` により malformed JSON が legacy API の JSON error contract ではなく Laravel HTML 400 になった。最終的には standard handler 扱いになる `route.Handle("/{fallback...}", legacy)` が必要だった。
- ただし fallback に Laravel web middleware group をそのまま適用すると、静的ファイルへ Laravel session cookie が付く、legacy POST が Laravel CSRF で 419 になる、といった干渉がある。fallback route では `EncryptCookies` / `StartSession` / `ValidateCSRFToken` を外す必要があった。
- legacy wildcard route の `.Without` は web group 用で、global middleware は対象外。`HandleCORS` は zero value で `/api/*` を全 origin に開き、`SpoofMethods` は `_method` で legacy POST の routing を変えるため、strangler fig 期間は `m.Global.Remove` で外す必要があった。
- Laravel 側で render した route には legacy の security header middleware が自動では効かない。header policy は `internal/web.ApplySecurityHeaders` に集約し、Laravel middleware から同じ値を response header へ書く形にした。
- production mode では `APP_URL` と異なる host を 400 にする。zatudan は operator が `-addr` を決める self-hosted app で、`httptest` も random port なので、現段階では local mode + debug false が適合した。
- Laravel kernel は trailing slashを routing 前に削る。legacy mux は `/w/default/issues/` を 404 にするため、互換性が必要な間は `PreserveLegacyTrailingSlash` で Laravel の外側から legacy へ直送する。
- workspace slice では Laravel session/CSRF validation、`{{block}}` layout、`old` / `error` helper、custom `rule.Func` の slug uniqueness check、legacy session user の表示まで動作確認できた。
- parity 回収として、legacy の `ResolveLocale` / message catalog / `staticURL` を共有し、Laravel view 側でも i18n、language switcher、login/register の `next` URL、pulls navigation、content-versioned static asset URL を出せるようにした。validation message も legacy catalog の日本語/英語文言へ寄せた。
- `Options.ViewFuncs` は startup 時に空 context で一度呼ばれ function name discovery に使われる。そのため locale を closure へ固定せず、返した template func が呼ばれるたびに request context から locale を引く dynamic function にする必要があった。
- `EncryptCookies` は response の custom cookie も暗号化する。legacy と共有する `lang` / `session` cookie は middleware replacement の `Except` に入れないと legacy 側が読めない暗号化 cookie になる。
- 残る大きな差分は storybook/partial update/SSE と、Unix timestamp schema を持つ既存 DB を Laravel ORM に載せるかどうか、auth/session の所有者をどちらへ寄せるかである。

## 9. storybook / partial update / SSE の vertical slice 設計（2026-12-05）

workspace slice に対して、移行後の UI 検証と live update を次の責務に分ける。

### 9.1 storybook coverage

- Laravel view の story は `internal/laravelstory/stories/story_pages.go` に置く。story 自体は minigo で解釈するが、Laravel app の構築と fixture store は compiled host boundary (`internal/laravelstory`) へ寄せる。
- これは覆盖率を落とすためではなく、framework 境界の分離。Laravel は起動時の terminal detection 経由で `syscall.Signal` など低レイヤ依存へ到達し、minigo source interpretation の対象にすると storybook 本来の fixture/template 検証より runtime 互換性の問題が前面に出る。`laravelstory.RenderPage` は production と同じ routing/view wiring を通すが、storybook 用 constructor (`laravelapp.NewStorybook`) では Laravel の debug view loader を使い、`resources/views` を disk から読む。production server は引き続き debug page を無効化し embedded views を使う。
- 2026-12-08 時点では minigo `x/storybook.Library`（podhmo/minigo#1499/#1500）を consumer 側へ接続済みで、`make storybook-library` / `make storybook-library-watch` が classic (`internal/web`) と Laravel (`internal/laravelstory/stories`) を1つの index に束ねる。個別 lane (`make storybook`, `make storybook-laravel`) は残るが、比較や UI-only iteration に2 server は不要になった。
- print story は full page の状態違い（一覧、empty、作成フォーム、削除確認）を見る。handler story は `/workspaces/fragments/list` を replay し、layout を含まないことと status/header を確認できるようにする。

### 9.2 partial update の移行方針

- Laravel では既存の `X-Partial` POST を写経せず、まず view の named block を `Response.Fragment(...)` で返す GET endpoint に分ける。workspace slice では full page と fragment の両方が `workspace-list` block を使うため、fragment 用 template の二重管理はしない。
- 最初の vertical slice は form submit の partial 化ではなく、SSE invalidation 後の list fragment 再取得に絞る。workspace create/delete は従来どおり POST → 303 → GET の PRG を保つ。`X-Partial` form POST は validation error の redirect-back/old-input contract と結合しており、Laravel 側の `InputError` / `WithErrors` / 422 fragment を設計してから別 resource で扱う。
- クライアント側も「fragment をどう DOM へ反映するか」は既存資産 (`parseFragment`, scoped transition helper) を再利用する。Laravel/React/Inertia へは移さず、classic MPA + progressive enhancement を保つ。

### 9.3 SSE の移行方針

- SSE endpoint は Laravel handler で `web.StreamEvents` を返す。最初の対象は `/workspaces/events`。
- event payload は既存 contract と同じく invalidation hint (`kind/target`) で、HTML や render 済み data は流さない。client は `/workspaces/fragments/list` を再取得して `#workspace-list` を置き換える。
- store の changes table には `workspaces` topic を追加し、workspace create/delete と、件数表示が変わる issue/discussion create/delete を記録する。cross-process writer は既存どおり `WatchChanges` で拾う。
- Laravel `web.Event` は `id` と `event` を送れるが、既存実装が先頭に送っていた `retry:` directive は v0.2.0 の API では出せない。browser default の reconnect delay は 3 秒で現行値と同じなので、実害が出た場合に upstream API の要否を判断する。
- client (`live-workspaces.js`) は hidden tab で EventSource を閉じ、visible への復帰後は subscription 後に fragment resync する。missed hint の replay はしない。

### 9.4 この slice で残す限界

- `/workspaces` 以外の list topic は未移行。issues/discussions/pulls では、対象 workspace scope、filter、pagination、delete の扱いが入るため、workspace list の単純な全件置換をそのまま写経しない。
- storybook の統合 index は `x/storybook.Library` 経由で解消済み。残る制約は、multi-book static export が upstream 未実装なこと、shared `/static/` が entry 順の first-match なこと、application fallback が same-origin path 衝突を避けるため classic 側だけに mount されることである。
- form-driven partial POST (`X-Partial`) は未移行。legacy detail pages は引き続き fallback 側の実装を使う。

### 9.5 第2 resource: labels（2026-12-05）

workspace live-update slice の次に labels 管理を移した。対象は list/create/edit/update/archive で、URL は legacy と同じ `/w/{workspace}/labels*` を保つ。

- store/schema は変えず、handler/view だけを `internal/laravelapp/labels.go` と `resources/views/labels/` へ移す。shared/workspace scope、kind、archive/restore、optimistic locking の意味は legacy のまま。
- form validation は `validation.For` + `rule.Field` で表し、validation error は Laravel の redirect-back + flashed old input に寄せる。duplicate name だけ store error を `InputError` へ写像する。
- inline archive/restore form も Laravel route へ移したため、CSRF token は一覧の各行 form にも必要。一覧は GET、mutation は POST + 303 を保つ。
- storybook fixture store は workspace だけでなく label の read model も持つ。story は label list と edit formを追加し、shared/workspace/archived row を同時に確認できるようにする。
- legacy template の `modulePreloads`、`labelKind`、`labelScope` は view-layer の表示関数であり、framework 移行対象の business logic ではない。必要なものだけ `internal/web` から narrow export して Laravel `ViewFuncs` に供給する。

残る差分: label list 自体はまだ live update 対象ではない。label mutation が issue/discussion picker/filter に及ぼす invalidation topic を設計してから、picker 側移行と一緒に扱う。

## 10. auth/session ownership と最初の auth slice（2026-12-05）

ownership は段階移行中も legacy `internal/store` の `users` / `sessions` に残す。Laravel Go 標準の `auth.Session` / model-backed users は password hash（現行 argon2、Laravel 標準 bcrypt）と session schema の両方を要求し、workspace/issue/comment の author 解決まで同時に書き換える必要がある。strangler 期間に2系統の login state を作るほうが危険なので、Laravel 側は browser route と view だけを所有し、認証判定・session 発行・失効は legacy store API を呼ぶ。

最初に移した対象は login/logout で、session 表示は既に workspace slice で legacy session cookie を読めていた。その後 register も同じ ownership 境界で移した。login は credential check、session issuance、safe `next` redirect、logout の session revocation、register は password policy・重複名処理・即時 session issuance を検証できる。

実装上の contract:

- `/login` GET/POST、`/logout` POST、`/register` GET/POST は Laravel route。
- session cookie 名 `session`、plaintext value、HttpOnly、SameSite=Lax、Secure なし、browser-session cookie、server-side TTL 30日は legacy と同一。
- login 成功は 303 で sanitized same-site `next` へ。unsafe/empty target は `/issues`。
- validation error と credential mismatch は Laravel の redirect-back + old input を使う。password は framework の DontFlash により戻さない。credential mismatch は従来どおり name/password のどちらが wrongかを伏せ、200ms の遅延を残す。
- logout は POST + legacy と同じ stdlib cross-origin check で session row を消し、cookie を expire して `/issues` へ 303。Laravel layout の logout form には `csrfField` があるが、未移行 legacy layout は token を持たないため、全 layout 移行までは `/logout` だけ Laravel session/CSRF を外す。cross-site browser POST は引き続き拒否する。
- register は name を trim し、100文字上限、password 8–256文字、重複 name を legacy message catalog で検証する。成功時は legacy `users` row を作り、すぐ legacy session row/cookie を発行して sanitized same-site `next` へ 303 する。validation/duplicate error は Laravel の redirect-back + old input に寄せるが、framework は raw request input を flash するため、name は trim 済み値、next は sanitize 済み値だけを明示的に flash する。password は flash しない。

## 11. 第3 resource: issues list（2026-12-05）

issues と discussions を比較し、handler/store 行数が小さい issues list を先に移した。対象は list、list fragment、list SSE、delete confirmation/delete POST。create/edit/detail/comment は引き続き legacy fallback。

既存 contract との比較結果:

- filter は open default、`is:open` / `is:closed` search qualifier、label ID、newest/oldest sort、invalid status fallback、invalid page fallbackを legacy と同じ正規化に写した。URL は implicit `status=open` を省略し、status tab/label click は page を 1 に戻す。
- pagination は 20件/page、total pages を超えた page は last page へ clamp して再取得する。`Showing x–y of z` / `Page x of y` / prev/next URL contract を feature testで固定した。
- delete は legacy と同じく GET confirm → POST → 303 `/w/{workspace}/issues`。違いは Laravel route になったため CSRF `_token` が必須になったことで、ブラウザ form は `csrfField` を出す。cross-site POST は legacy の CrossOriginProtection に加えて token でも拒否される。
- list live update は `/w/{workspace}/issues/events` + `/w/{workspace}/issues/fragments/list`。SSE payload は従来どおり invalidation hint で HTML を流さず、client は現在の filter query を保った fragment URL を再取得する。hidden tab では disconnectし、visible 復帰後の open resyncで missed hint を回復する。
- store の changes table は既に issue create/delete を `issues` topicへ記録していたが、edit/status は detail topic だけだった。list は title/label/status badge/tab count を表示するため、Update/Patch/SetStatus でも `issues` topic へ hint を記録するようにした。topic はworkspace scopedではないので別workspaceの mutationでも余分なrefreshが起きうるが、hint は volatile で correctness には影響しない。
- issue create/edit/status/detail 自体は未移行なので、mutation 後の full page navigation は legacy pageへ戻る。list と detail の renderer が混在するのは strangler 期間の意図した状態。

## 12. 第4 resource: discussions list（2026-12-05）

issues list と対称になるよう、discussions も list、list fragment、list SSE、delete confirmation/delete POST を Laravel へ移した。create/edit/detail/thread/comment は引き続き legacy fallback。

legacy contract との比較結果:

- filter は category slug、answered yes/no、trimmed q substring、newest/oldest sort、invalid page fallbackを `internal/web/discussions.go` と同じ正規化に写した。answered は yes/no 以外を空扱いし、sort は oldest 以外を newest default へ戻す。
- pagination は 20件/page、total pages を超えた page は last page へ clamp して再取得する。fragment URL は現在の filter query を保つ。
- delete は GET confirm → POST → 303 `/w/{workspace}/discussions`。discussion は global ID lookup 後に workspace ID を照合し、別 workspace の URL では 404 にする。
- list live update は `/w/{workspace}/discussions/events` + `/w/{workspace}/discussions/fragments/list`。issues 用だった client logic は `live-list.js` の shared refresher に分け、`live-issues.js` / `live-discussions.js` が target id と購読 kind だけを渡す薄い entry point になった。CSP 上 inline script は増やさず、全て `/static/` module のまま。
- store hint は create/delete に加えて、list-visible state を変える mutation で `discussions` topic へ記録するようにした。具体的には discussion edit（title/category/labels）、answer mark/unmark、answered thread の delete。thread/reply 作成は updated_at と detail にだけ影響し、現在の list は title/category/labels/answered/created_at を表示するため list hint は増やしていない。

## 13. form-driven partial POST と validation fragment（2026-12-05）

`X-Partial` は browser 向け JSON API にせず、通常 form POST の progressive enhancement として HTML fragment を返す既存 contract を維持する。JS が無効なら同じ route が classic POST → 303 PRG で動き、JS が有効なら `partial-submit.js` が `X-Partial: 1` を付けて fetch する。

Laravel 側の対応は次の二分岐に固定する。

- **validation/store error + `X-Partial`**: `InputError` を redirect-back へ流さず、`web.View(...).Fragment("...").WithErrors(invalid).WithStatus(422)` で form fragment だけを即時再描画する。old input は redirect では使われないため、同じ request の render 前に必要 field だけを current-request-only の session data として写す。`FlashInput` だと次の full-page GET に一度残るため、partial fragment では `Session.Now` を使う。password のような秘情報を含む form では framework 側の scrubbed input 経路を使い、独自 map に平文を入れない。
- **成功 + `X-Partial`**: 303 にせず、更新後の read model を `Fragment` で返す。client の `data-partial-mode="replace"` に合わせ、返却 fragment の root id は現在ページの置換対象 id と一致させる。form を reset したい create form は form 自体を含む container fragment を返す。
- **no `X-Partial`**: Laravel 標準の redirect-back + flashed errors/old input + 303 PRG を変えない。これは fallback であり、partial 対応後も必ず feature test で確認する。

最初の実装対象は labels create form。小さい1フォームで required validation、duplicate store error、成功時の一覧更新、scope/kind/color/name の old input を一通り検証できるため。`labels.index` は `label-create-form` と `labels-content` の2 fragment に分け、422 は前者、成功は後者を返す。labels create で見つかった既存差分として、Laravel 側が `scope=shared` を無視していたため legacy と同じく shared は workspace ID 0 で作成するよう修正した。

第二 form への適用時に `wantsPartial`、`InputError` 判定、field error 組み立て、old-input flash + 422 form fragment render を `partial_forms.go` の shared helper へ引き上げた。helper は request ごとの form 名や成功 fragment を知らず、呼び出し側が old-input map と render closure だけを渡す。

## 14. 第5 resource: discussion create（2026-12-05）

discussions list/delete に続き、create form と POST だけを Laravel へ移した。detail/edit/thread/comment は引き続き legacy fallback。create は workspace 取得、category/label 選択、markdown textarea、client-side draft cleanup、validation error の old input 復元までを1画面で検証できる小さい write slice として選んだ。

- URL は legacy と同じ `GET /w/{workspace}/discussions/new` / `POST /w/{workspace}/discussions`。成功時も同じく 303 で `/w/{workspace}/discussions/{id}` へ redirect する。detail renderer 自体は未移行なので、作成後は Laravel route から legacy detail へ戻る。
- validation は `validation.For` + `rule.Field` で表し、title required/200 runes、body 10000 runes、category required/positive を既存 message catalog と store constant から組み立てる。重複した数値や文面は Laravel 側へ写さない。
- invalid input は labels/auth で採用した Laravel contract に合わせ、422 の即時再描画ではなく redirect-back + flashed errors/old input にする。作成フォームでは title/body/category/labels が flashed old input から復元される。
- repeated checkbox は Laravel input nesting に合わせ `label_id[]` にする。Laravel の input tree は bracket 形式を配列へ入れ、legacy の非 bracket repeated key とは form wire format が変わる。配列値は string のまま受け、正整数だけ store input へ写すことで、legacy が不正 ID を無視していた挙動を保つ。
- client draft cleanup cookie `zatudan_draft_posted` は JavaScript から plaintext で読む contract なので、Laravel の `EncryptCookies` exception に追加する。Laravel response cookie writer は値を URL encode するため、handler 側では raw draft key を入れ、legacy の `url.QueryEscape` 済み値を再代入しない。
- `page-form.js`・markdown preview・Ctrl+Enter submit・leave guard・pending validation error の reserved space は legacy discussion form と同じ external `/static/` asset を再利用する。CSP 上の inline script は増やさない。

form-driven partial POST も適用した。navigation-level create では DOM 差し替え後も最終的に detail URL へ進む必要があるため、成功 fragment は更新済み UI を差し込むのではなく `data-partial-redirect` を持つ小さな fragment を返し、`partial-submit.js` が same-origin に限って `location.assign` する。validation は 422 form fragment、no-JS fallback は redirect-back + old input + 303 PRG を保つ。draft cleanup は edit 系 partial form だけ opt-in にし、labels のようにその場でフォームを reset する form には hidden `draft_key` を付けない。

残る差分: detail/thread/comment renderer と preview endpoint の ownership は legacy のまま。

## 15. 第6 resource: discussion edit（2026-12-05）

detail/thread/edit を比較した。detail は thread tree、comment composer、answer mark、SSE detail topic を含み境界が最大。thread/comment は tree rendering と reply ownership を持ち、form だけ切り出しても detail renderer との往復が残る。edit は form page + POST + optimistic locking + store update events に閉じ、detail renderer を移さずに成功後 303 で legacy detail へ戻れるため、最初に edit を移した。

legacy contract との差分確認:

- validation error は legacy の即時 422 再描画ではなく、Laravel slice の共通 contract である redirect-back + flashed errors/old input。`X-Partial` では shared helper により 422 form fragment。
- form wire format は create と同じく `label_id[]`。positive integer 以外は store input へ入れず、legacy の不正 ID 無視を保つ。hidden `version` は `ExpectedVersion` に入り、stale write は 409。
- markdown editor/preview/Ctrl+Enter/leave guard/draft cleanup は同じ external asset。edit の draft key には version が含まれ、別 snapshot の下書きを新版へ誤復元しない。
- author/session ownership は変更しない。legacy edit にも author-only 制限はなく、Laravel も同じく session user resolution は表示 context のためだけに使い、更新権限は現行 contract のままにする。
- live update topic は handler へ複製しない。`store.UpdateDiscussion` が detail topic `discussion:{id}` の edit hintと list topic `discussions` の edit hint（category format 変更時は resync も）を記録するため、Laravel/legacy のどちらの write path でも同じ差分になる。
- workspace scope は global id lookup 後に workspace ID を照合し、別 workspace URL では 404。成功・partial redirect とも `/w/{workspace}/discussions/{id}` へ戻る。

実ブラウザでは edit form の CSRF/version hidden、markdown preview、validation 422 fragment + old input、成功 fragment から legacy detail への遷移、draft key cleanup、no-JS redirect-back/old input、console/CSP error 0（422 自体の network log は除く）を確認した。初回検証で redirect fragment 遷移が dirty form の beforeunload に止められ、それに伴って draft cleanup が不安定に見えたため、成功済み入力を leave guard から外す同期イベントを追加した。partial 409 も generic comment error ではなく version conflict 文言へ分けた。server-side feature testでは更新結果、label replacement、redirect-back/old input、409 conflict を固定した。

## 16. 第7 resource: issue edit（2026-12-05）

次 resource の比較では、discussion detail は thread tree・composer・answer mark・detail SSE topic・fragment endpoints を束ねる最大境界、thread/comment edit は nested resource の lookup に加えて detail renderer・reply form・moderation/hide 状態との整合が必要な中境界だった。labels edit は既に移行済みで、issues edit は単一 form + update + optimistic locking + store event に閉じ、detail/comments/status renderer を移さず成功後に legacy detail へ戻れる最小境界だったため選んだ。

legacy contract との差分確認:

- validation は title required/200 runes、body 10000 runesを既存 message catalog/store constant から組み立てる。 malformed `version` は legacy の黙って 0 扱い（unconditional update）ではなく、Laravel typed input binding の field error になる。hidden input とはいえ改ざん可能なので、この方向は legacy より安全側だが互換差分として記録する。
- invalid input は no-JS で Laravel 標準の redirect-back（framework 実装は 302）+ flashed errors/old input、成功時は従来どおり 303 detail redirect。`X-Partial` では 422 form fragment / 成功 redirect fragment に分かれる。
- repeated checkbox は discussion form と同じく `label_id[]`。official docs の nested form input の例どおり bracket 形式を配列へ bind し、`checked "label_id"` は base field 名を見る。正整数以外は store input に入れず、legacy の不正 ID 無視を保つ。
- CSRF は Laravel route なので `_token` を必須にし、markdown editor/preview/Ctrl+Enter/leave guard/draft cleanup は同じ external `/static/` asset。edit draft key には version が含まれ、成功 response だけ `zatudan_draft_posted` cookie を返す。
- author/session ownership は変えない。legacy issue edit にも author-only 制限はなく、session user は layout/将来の author context の解決に使うだけで、更新権限は現行 contract のまま。
- live update topic は handler に複製しない。`store.UpdateIssue` が detail topic `issue:{id}` と list topic `issues` の edit hintを記録するため、Laravel/legacy どちらの write path でも同じ。detail renderer 自体は未移行。
- workspace scope は `GetIssueInWorkspace` で workspace 内に限定し、別 workspace URL は 404。

official `laravel/go` skeleton と `go.laravel.com@v0.2.0` の bundled docs/source を読み直し、既存方針も確認した。`route.Handle` は standard handler の body を自動 parse しないと source コメントに明記されており、legacy fallback を verb route ではなく `Handle` にした判断は正しかった。`View(...).Fragment(...).WithErrors(...).WithStatus(422)` は docs 明示の htmx/partial form patternで、repeated checkbox の `name="tags[]"` + `checked "tags"` も docs 明示どおり。一方 fragment 即時再描画では framework が old input を flash しないため、docs では typed input を view data へ渡す例になっている。現状は `checked/selected` helper に旧 input を読ませるため必要 field だけを `_old_input` へ `Session.Now` で入れる。`FlashInput` では次の full-page GET に rejected input が一度残ることを browser E2E で確認したため、この shared helper 固有の workaround にする。`_old_input` key が public API として露出していない点は framework 側の摩擦として記録する。

server-side feature testでは GET edit の CSRF/version/label wire format、更新結果、label replacement、draft cleanup cookie、redirect-back/old input、409 conflict、partial 422 form fragment、partial success redirect fragment を固定した。実ブラウザでは validation 422 fragment が同じ URL で old input と checked label を保ち、成功 partial が legacy detail `/w/default/issues/1` へ遷移し、version hidden が 2 へ進み、markdown preview が server-rendered HTML を表示し、localStorage draft key が消え、console error/CSP violation が 0 だった（422 自体の network resource log を除く）。

## 17. 第8 resource: issue create（2026-12-05）

次 resource の比較では、discussion detail は thread tree・comment composer・answer mark・detail SSE topic・fragment endpoints を束ねる最大境界、thread/comment は nested resource lookup と detail renderer との整合が必要な中境界だった。issue status は POST handler だけ見ると小さいが、form markup は legacy detail renderer に埋め込まれている。Laravel route へ切り出すと `_token` が必要になる一方、legacy detail template は Laravel session tokenを知らないため、detail か token bridge まで同時移行が必要になり境界は小さくない。issue create は GET/POST が独立し、成功後に legacy detail へ戻れるため、最も小さい境界として移した。

legacy contract との差分確認:

- validation は title required/200 runes、body 10000 runes。legacy handler が trim してから store validation していたのに対し、Laravel 側では framework の `TrimStrings` middleware と `rule.Required` の whitespace-only rejection に乗る。上限文言は既存 message catalog/store constant から組み立てる。
- invalid input は no-JS で Laravel 標準の redirect-back（framework 実装は 302）+ flashed errors/old input、成功時は従来どおり 303 detail redirect。`X-Partial` では 422 form fragment / 成功 redirect fragment に分かれる。
- partial 422 の old input は issue edit と同じく `FlashInput` ではなく `Session.Now("_old_input", ...)`。必要 field（title/body/label_id）だけを current request に置き、次の full-page GET へ残さない。この退行だけは避ける。
- repeated checkbox は discussion create/edit、issue edit と同じく `label_id[]`。正整数以外は store input へ入れず、legacy の不正 ID 無視を保つ。
- CSRF は Laravel route なので `_token` を必須にし、markdown editor/preview/Ctrl+Enter/leave guard/draft cleanup は同じ external `/static/` asset。create の draft key は form action `/w/{workspace}/issues` ベースで、success response だけ `zatudan_draft_posted` cookie を返す。
- author/session ownership は変えない。legacy users/sessions が system of record で、anonymous post を許す現行 contract のまま。login session がある場合だけ `workspacePage.User.ID` を `CreateIssue` の author ID へ渡す。
- live update topic は handler に複製しない。`store.CreateIssue` が list topic `issues` と workspace count hintを記録するため、Laravel/legacy どちらの write path でも同じ。detail renderer 自体は未移行。
- workspace scope は `WorkspaceBySlug` で解決し、成功・partial redirect とも `/w/{workspace}/issues/{id}` へ戻る。別 workspace URL は workspace lookup の時点で 404。

official `laravel/go` skeleton clone（`/home/ubuntu/repos/laravel-go`）と `go.laravel.com@v0.2.0` の bundled docs/source を再確認した。handler 分割は `Index/Create/Store/Edit/Update/Destroy` の resource convention に合い、form checkbox の `tags[]`/`checked "tags"`、validation error の redirect-back + old input、fragment 即時再描画時に old input を明示的に view 側へ渡す必要がある点は docs 明示どおりだった。現在の `_old_input` workaround は public API 化されていない internal key へ依存する点だけが残る摩擦で、upstream API が出たら置き換えたい。

server-side feature testでは GET create の CSRF/label wire format/partial wiring、作成結果、label attachment、legacy session user の author 記録、draft cleanup cookie、redirect-back/old input、partial 422 form fragment、partial validation input が次の full-page GET に残らないこと、partial success redirect fragment を固定した。実ブラウザでは validation 422 fragment が同じ URL で old input と checked label を保ち、markdown preview が server-rendered HTML を表示し、成功 partial が legacy detail `/w/default/issues/8` へ遷移し、localStorage draft key が消え、console error/CSP violation が 0 だった（検証中の 422 network resource logは期待どおり）。

## 18. 第9 resource: issue detail/comment + status/article fragment（2026-12-05）

候補は issue status、issue detail/comment、discussion detail/thread/comment だった。POST 単体では status が最小に見えるが、version-matched docs（`go.laravel.com@v0.2.0/docs/csrf.md`）は `Sec-Fetch-Site` を使えない古い browser や plain HTTP では `_token` が必要と明示している。zatudan は通常 localhost の plain HTTP で使うため、legacy detail renderer 内の status form に Laravel session の token を注入できない status-only 移行は成立しにくい。かといって legacy renderer へ Laravel session を逆注入すると、fallback 境界のほうが大きくなる。

そこで最小の coherent な境界は issue detail/comment と判断した。issue detail は flat comment timeline だけで、discussion detail の thread tree・reply composer・answer mark・thread/reply fragment を伴わない。ただし detail renderer を移すと status form と delete dialog も同じ article fragment に住むため、実装上は status POST と article/comments fragment GET も同じ slice で移した。comment edit/delete/hide/unhide、markdown export、detail SSE stream は legacy fallback に残る。

legacy contract との対応:

- detail GET は issue・comments・labels・markdown render・moderation controls・copy markdown・delete dialog を同じ DOM構造で出す。markdown rendering と issue reference linkify は legacy `internal/web` の helper を export して共有し、訳文・`fmtTime`・author display・hide reason・noun も legacy catalog 側を使う。
- comment POST は legacy session cookie の user を author に使い、anonymous post も許す。認可契約は変えない。body は Laravel middleware が trim し、required / max body runes を legacy message catalog で validation する。
- no-JS validation は Laravel contract の redirect-back + flashed errors/old input。`X-Partial` validation は 422 comment form fragment で、old input は `FlashInput` ではなく `Session.Now("_old_input", ...)` の current-request-only を維持する。成功 partial は issue meta の `data-swap` node + new comment `<li>` の append fragmentを返す。
- status POST は open/closed 以外を 400 にし、成功時は no-JS 303、partial では post-state を読み直した whole article fragmentを返す。badge/meta/toggle/delete dialog/markdown が同時に変わる legacy contractを保つ。
- CSRF は migrated form に `csrfField` を出す。`Sec-Fetch-Site: same-origin` だけに依存しない。legacy fallback に残る moderation form は従来どおり token なしで legacy `CrossOriginProtection` に任せる。
- live update topic は handler から再発行しない。`CreateComment` / `SetIssueStatus` が commit 時に `issue:{id}` へ記録する store contractを使う。SSE stream は legacy fallbackのままだが、article/comments fragment GET は Laravel render へ移し、live refresh で `_token` や markup が欠けないようにした。
- comment composer には markdown editor の draft key がないため、draft cleanup cookie はこの slice の対象外。markdown editor/draft cleanup contract は issue/discussion create/edit slice側に残る。

session driver は `memory` に変えた。Laravel session は CSRF/flash 用だけで login session ownership は legacy store にあり、experiment の encryption key は restart ごとに ephemeral だった。cookie driver だと long markdown body を flash した時に 4KB cookie limit を超えるため、同じ durability で溢れない memory driver のほうが contract に合う。

## 19. 第10 resource: issue detail remaining write slice（2026-12-05）

対象は comment edit/delete/hide/unhide、markdown export、detail SSE。分割候補として markdown export と detail SSE は read-only に見えるが、どちらも前回移行した issue detail renderer/read model に属する。moderation form と partial fragment は `issues.show` の named block を共有し、detail SSE はその fragment endpoint を再取得させる hint stream なので、SSE だけ legacy に残すと token なし legacy markup への退行経路になる。export 単体は小さいが、切り出しても残り moderation が大きさを変えないため、1つの detail ownership として移した。

legacy contract との対応:

- nested lookup は workspace slug → issue → comment の順で行い、別 workspace URL や別 issue の comment id は404。legacy `requireComment` と同じ境界。
- edit GET は version hidden と body を出し、POST は required/max body を legacy message catalog/store constant で validation する。invalid input は Laravel contract の redirect-back + flashed errors/old input。success は303 + `#comment-{id}` で、markdown editor の draft key cleanup cookieだけを追加する。malformed version は typed input binding の field error になり、legacy の黙って0扱いとは安全側へずれる。
- edit/delete/hide/unhide に author-only 制限は新設しない。anonymous session でも legacy と同じく操作できる現行 contract のまま。
- delete GET は excerpt confirmation、POST は削除後303で detail へ戻る。store commit が `issue:{id}` の remove hintを記録するため handler は再発行しない。
- hide/unhide POST は CSRF 必須。invalid reason は400、nonpartial は303 + anchor、`X-Partial` では保存後の comment を読み直して `issue_comment` fragment を返す。fragment 内の次操作 form にも `_token` を入れる。
- markdown export は `export.IssueMarkdown` を shared implementation のまま使い、`text/markdown; charset=utf-8` と inline filename を返す。
- detail SSE は `web.EventStream` で `issue:{id}` topic を subscribe し、25秒 keepalive、`id`/`event`/JSON `data` frame を返す。legacy が手書きしていた `retry: 3000` だけ Laravel API では出せないが、EventSource の browser default reconnect delay が3秒なので実効差分はない判断にした。
- live update topic はすべて store commit contractを信頼する。comment edit/delete/hide/unhide は `UpdateCommentVersion` / `DeleteComment` / `SetCommentHidden` が `issue:{id}` hintを記録するため、handler 側の二重 publish はしない。
- partial 422 invariant は変更しない。この slice の edit form は data-partial form ではないが、既存 shared helper の `X-Partial` 422 は引き続き `FlashInput` ではなく `Session.Now("_old_input", ...)` を使う。

version-matched docs/source の確認では、`web.EventStream` は `KeepAlive`/`End`/`WithoutEndEvent`/`Stream` を持ち、retry directive API はなかった。`View(...).Fragment("issue_comment")` は named template block を layout なしで返せた。validation typed input と redirect-back contract も既存 sliceと同じだった。

server-side feature testでは comment edit の CSRF/version/markdown editor、redirect-back/old input、success redirect + draft cleanup cookie、trim/edit marker/version increment、409 conflict、delete confirmation/delete/remove hint、hide/unhide の CSRF、invalid reason 400、partial fragment、markdown header/body、SSE frame/topic を固定した。storybook には comment edit/delete storyを追加した。実ブラウザでは空 body validation の error復元、markdown edit保存、`edited` 表示、localStorage draft cleanup、hide/unhide の partial更新、detail SSE `/events` と fragment refetch、copy markdown の `GET /markdown` + Copied status、delete confirmation/削除後 empty comments、console error/CSP violation 0 を確認した。minigo/x/storybook には今回新しい迂回・不足・バグは出ず、既存の compiled host boundary だけを使った。

## 20. 第11 resource: markdown preview（2026-12-05）

`POST /preview` と `POST /w/{workspace}/preview` を1つの stateless endpoint として Laravel へ移した。state を変更せず、migrated/legacy 両方の markdown editor が shared `/static/` asset 経由で呼ぶため、Laravel session と CSRF token は要求しない。browser cross-site POST は legacy outer middleware と同じ logic になるよう、`http.NewCrossOriginProtection().Check` を route middleware から呼ぶ。body limit は legacy 1 MiB のままにし、legacy constantを export して route `Limits.Body` に渡した。

version-matched docs/source の確認で、Laravel v0.2.0 では input transform が `TrimStrings` middleware として global に入り、route単位で外しても persisted form側の既存挙動との兼ね合いが難しいことが分かった。preview は永続化しないため trim してはいけない（4つの leading spaces は markdown code block）ので、framework input binding ではなく raw bodyの form parseで `r.PostFormValue("body")` を読む。`ParseInput` 後も framework が bodyを bufferingして readerへ戻す実装を確認済みだが、ここは public API として「input transform を適用しない typed form」がない framework friction と判断した。`TrimStrings` の `Except` を `body` にすると create/edit の persisted markdown body まで trim されなくなるため採用していない。

workspace 指定ありでは `WorkspaceRefBySlug` で解決し、workspaceless `/preview` は legacy `navWorkspace` と同じく最初の workspaceを使う。markdown rendering/linkify は shared legacy helperを使い、wrapper も `<div class="markdown-body">...</div>` のまま。unknown workspace は404、same-origin POSTは200、cross-site/mismatched Originは403、body over 1 MiBは413。

server-side feature testでは workspace-scoped linkify、wrapper/Content-Type、session cookieを返さないこと、workspaceless `/preview`、leading whitespace preservation、cross-origin rejection、same-origin acceptance、1 MiB over rejectionを固定した。実ブラウザでは Laravel-rendered `/w/default/issues/new` の Preview tabが `POST /w/default/preview` 200 を発行し、bold/issueリンク/leading spaces code blockを描画した。legacy discussion detail `/w/default/discussions/1` の shared markdown editorでも同じ endpointと描画を確認した。browser console error/warning・CSP violation・failed requestは0。`POST /preview` は browser editorから直接使われないため curl で補助確認した。minigo/x/storybook には今回新しい迂回・不足・バグは出ていない。


## 21. workspaceless compatibility routes（2026-12-09）

`/issues`・`/issues/{rest...}`・`/discussions`・`/discussions/{rest...}` を Laravel router へ移した。これらは workspace 導入前の URL を canonical `/w/{workspace}/...` へ forwarding する compatibility shim で、画面 render や typed input validation を持たない。

version-matched docs v0.2.0 では `route.Match` が複数 method、`{rest...}` wildcard、standard `http.Handler` の `route.Handle` をサポートする。通常の Laravel handler では route handler 前に body parse が起きるが、legacy redirect は body を検査せず 307 で canonical route へ forward するのが contract なので、`route.Handle` を使う。`route.Redirect` は全 method 対象で常に 302 になり、POST/PUT/PATCH/DELETE を 307 に分ける legacy contract を表せないため採用しない。

実装上の contract:

- GET/HEAD は 302、POST/PUT/PATCH/DELETE は 307。query string はそのまま引き継ぐ。
- collection と `new` は default workspace へ、ID 付き path は issue/discussion の実所属 workspace へ向ける。
- session/CSRF/cookie middleware は付けない。redirect 自体は state を変えないが、browser cross-site mutation は legacy outer middleware と同じ stdlib `http.CrossOriginProtection` で拒否する。
- malformed ID、missing resource/workspace、store error などの error path だけ direct legacy handler へ delegate し、styled 404/500 を共有する。成功 path は Laravel router ownership。
- normal handler との違いを固定するため、malformed JSON body を持つ POST でも 400 にならず 307 を返す regression test を追加した。

## 22. go.laravel.com v0.3.0 upgrade（2026-12-09）

`laravel/go` skeleton clone が v0.3.0 へ進んでいたため、pulls slice へ入る前に `go.laravel.com` を v0.2.0 から v0.3.0 へ上げた。upgrade guide 上の影響は次のとおり。

- CSRF mismatch は 419 から 403 + `X-CSRF-Error: token-mismatch` へ変わる。zatudan は Inertia 側の 419 handling を持たないため、server-side test の expectation を共有 helper (`assertCSRFMismatch`) へ集約して更新した。
- maintenance mode removal は影響なし。zatudan は `IsDownForMaintenance` / `PreventRequestsDuringMaintenance` / down-up command を使っていない。
- Laravel 標準 auth の `auth.Authenticatable` interface 化も影響なし。login session ownership は legacy store にあり、`auth.Session` / `auth.ModelUsers` / `laravel.Users` は使っていない。
- `route.Fallback` が GET/HEAD 専用になったが、zatudan は legacy fallback を `route.Handle("/{fallback...}", legacy)` にしている。これは全 method を legacy へ流す必要があるためで、v0.3.0 でも `EncryptCookies` / `StartSession` / `ValidateCSRFToken` を外す方針は変わらない。
- v0.2.0 時代の調査ログに残る 419 や version 表記は当時の記録として読む。現在の framework version は go.mod の v0.3.0 を正とする。

`go test ./internal/laravelapp` は v0.3.0 で通過。full suite の検証結果は PR へ記載する。

## 23. pulls browser slice の分割（2026-12-09）

pulls は issues/discussions より境界が大きい。browser page が DB metadata/comment、live git read、repo write（merge/pin）をまたぐため、vertical slice を route 数ではなく coupling で分ける。

| slice | routes | 主な oracle |
|---|---|---|
| metadata shell | `GET /pulls`、`GET /pulls/new`、`POST /pulls`、`GET/POST /pulls/{id}/edit` | list filter/pagination、ref normalization、same-ref/duplicate、create pin、edit version conflict、CSRF 403+header |
| detail live/moderation | `GET /pulls/{id}`、events、article/comments fragments、comment edit/delete/hide/unhide | live commit/mergeability display、pin warning、SSE invalidation、fragment upsert/resync、moderation partial/no-JS flow |
| files/comment creation | `GET /pulls/{id}/files`、`POST /pulls/{id}/comments` | per-file diff、truncation fallback、binary/rename、left/right anchor validation、snippet snapshot、partial append、CSRF |
| git mutation | status、repair-pin、merge GET/POST | close/reopen pin semantics、repair CAS、merge reservation/timeout、conflict/dirty/concurrent re-render、PRG |
| cleanup | legacy browser pulls 削除 | API/CLI unchanged、repo nil で route/nav なし、browser contract final parity |

分割で特に重要なのは `POST /pulls/{id}/comments` の扱い。plain conversation comment と anchored review comment は同じ endpoint に optional field を載せる設計なので、detail 側だけ先に移すことができない。legacy files page には Laravel session の CSRF token を埋め込む bridge を持たないため、comment POST を CSRF 必須の Laravel route にすると files page からの投稿が壊れる。したがって files page と comment POST を同じ slice にする。移行途中に Laravel-rendered form から legacy endpoint へ `_token` 付きで POST される分には、legacy が unknown field を無視するため問題ない。

repo dependency は `cmd/zatudan` で解決した `*gitrepo.Repo` を Laravel app へ渡し、handler 側は必要な git operation だけの consumer-defined interface に依存させる。git subprocess の ownership は `internal/gitrepo` に残し、Laravel handler から直接 `os/exec` しない。storybook や unit test では fake repo を差せるようにするが、contract test は実 git repo を使う。

layout の workspace 取り扱いも既存と異なる。pulls は workspace-independent で URL は `/pulls` 直下だが、header の Issues/Discussions link には workspace slug が要る。legacy と同じく default workspace を nav 専用データとして渡し、resource scope とはみなさない。

## 24. pulls metadata shell slice（2026-12-09）

`GET /pulls`、`GET /pulls/new` + `POST /pulls`、`GET/POST /pulls/{id}/edit` を Laravel route/view へ移した。detail 自体はまだ legacy fallback のため、作成/更新成功後の 303 は legacy detail へ進む strangler 期間の形になる。

実装メモ:

- `laravelapp.New` の `pullsOn bool` をやめ、metadata shell が必要とする `Refs` / `CurrentBranch` / `NormalizeRef` / `RevParse` / `PinHead` だけを持つ `PullRepo` interface を受けるようにした。production では `*gitrepo.Repo`、storybook では fixed refs を返す fake repo を使う。`*gitrepo.Repo` nil を直接 interface へ入れると non-nil interface になるため、`cmd/zatudan` では nil check 後に代入する。
- list の status/q/sort/page contract は legacy と同じ。未知 status は 404、out-of-range page は last page clamp、1ページ20件。row は workspace-independent な PR のまま、layout の Issues/Discussions link 用にだけ default workspace（なければ先頭）を view model へ載せる。legacy `navWorkspace` はコメント上 default と書きつつ実装は slug 昇順の先頭だったため、ここだけ意図的に default 優先へ寄せた。残存 legacy pulls page との一時差分は bugs.md #44 に記録した。
- create form の base は `refs/heads/main` → `refs/heads/master`、head は current branch を既定にする。POST では short ref も `NormalizeRef` で canonical 化し、base/head SHA resolve 後に store row を作り、作成直後に `refs/zatudan/pr/<id>/head` へ pin する。
- create validation は共通 contract に寄せた。no-JS では redirect-back + flashed errors/old input、`X-Partial` では 422 form fragment + current-request-only old input。成功 partial は `data-partial-redirect` fragment。refs だけ typed validation では表しにくいので、git lookup 後の error を `InputError` field `refs` へ写像した。
- edit は base/head immutable のまま title/body/version だけを更新する。missing/non-positive version は unconditional update にせず 409、stale positive version は store の version conflict として 409。
- duplicate open pair は 409、same normalized ref は 422。現状は framework generic error page で、legacy styled error body の完全 parity ではない。detail/mutation slice で error rendering を扱うかは後続判断とする。

server-side feature test では、GET form の CSRF/select options、CSRF mismatch 403 + `X-CSRF-Error`、short ref normalization、作成 pin、duplicate/same-ref status、validation redirect-back/old input、partial 422 fragment、partial success redirect fragment、filter/search/pagination clamp、edit version hidden、更新結果、version conflict を固定した。storybook には pull list/create/edit storyを追加し、fake repo/fake fixture で render できるようにした。`make test-storybook` も通過。

upgrade 後の追加摩擦として、root `go.mod` を v0.3.0 に上げても `cmd/storybook/go.mod` の indirect `go.laravel.com` は v0.2.0 のまま残り、nested module test が `go mod tidy` を要求した。今回は storybook module も v0.3.0 へ tidy した。framework upgrade 時は root だけでなく nested module まで確認する必要がある。

minigo/x/storybook 側の新しい不足は出なかった。compiled host boundary のまま fake repo を constructor injection できたため、pulls fixture のために minigo 側へ迂回は追加していない。

## 25. pulls detail live/moderation slice（2026-12-09）

`GET /pulls/{id}`、detail SSE、article/comments fragments、comment edit/delete/hide/unhide を Laravel route/view へ移した。`POST /pulls/{id}/comments` は予定どおりまだ legacy endpoint のままで、Laravel detail の comment form は `_token` を出しつつ legacy へ POST する。legacy は未知 field を無視するため no-JS 投稿は壊れない。

実装メモ:

- `PullRepo` interface を detail が必要とする `RevParsePair` / `Log` / `CheckMergeResolved` / `PinRepairState` へ広げた。open PR は live ref resolve 後の SHA で log/merge check を行い、closed/merged PR は recorded SHA と pin ref の archive range を使う。git error は legacy と同じく degraded display（commit/merge status なし）で、detail自体は render する。
- pin repair warning も legacy contract を移した。open PR は pin 存在だけ、closed/merged PR は `HeadSHA` 一致を見る。repair form はまだ legacy endpoint へ向くが、後続 slice に備えて `_token` は既に埋めてある。
- comments fragment は `ids` なしで全件 resync、`ids` ありで対象 `<li>` だけ返す。malformed id は 400。先頭に `pr_meta` swap node を載せる形は legacy と同じ。
- comment edit/delete の full page は issue 用 view を再利用し、action/cancel URL だけ PR 向け model に差し替えた。edit は positive version 必須で、missing/non-positive は 409、stale version は store conflict として 409。delete は確認 GET + POST 303。
- hide/unhide は store commit event に任せ、handler から二重 publish しない。invalid hide reason は 400、no-JS は detail anchor へ 303、`X-Partial` は updated row を読み直して `pr_comment` fragment を返す。
- detail SSE は `events.PullRequestTopic(id)` を subscribe し、invalidation hint を `id/event/data` 付きで流す。payload render はせず、fragment endpoint 側が store/live git data を読み直す。
- moderation controls は初め `issues.show` の `comment_actions` block を直接参照しようとして missing template になった。Laravel view closure は別 view の `{{define}}` を借用しないため、`resources/views/shared/comment_actions.html` を独立 view file として追加し、issue/pull 両方から `shared.comment_actions` を参照する形にした。この挙動は pitfalls.md に記録した。

server-side feature test では、live commit subject/clean merge/pin warning、article fragment が full HTML を含まないこと、comments fragment の CSRF token・ids filter・bad ids 400、edit GET/POST/ edited marker/version conflict、delete confirm/POST、hide invalid reason/partial fragment/unhide no-JS redirect、SSE frame/topic を固定した。fixture/storybook には open PR detail、conversation/anchored/hidden comments、pin warning、fake merge state、fake commit log を追加した。`make storybook-library` で `StoryLaravelPullDetail` を curl し、live fragment proxy `/pulls/601/fragments/comments` も 200 を確認した。

移行途中の既知 edge として、Laravel detail から legacy comment create へ partial POST すると、即時 append される `<li>` は legacy renderer 由来なので moderation form に `_token` がない瞬間がありうる。store commit event が detail SSE へ流れ、Laravel comments fragment へ置き換われば解消するが、SSE 到着前に hide/unhide すると CSRF 403 になりうる。次の files/comment creation slice で create POST 自体を Laravel へ移すまでの transitional mismatch とする。boundary 自体は feature test で固定し、`_token` 付き no-JS POST は 303、`X-Partial` POST は legacy fragment 200 で comment row が作られることを確認した。

storybook 側では unified library fallback が `/pulls` top-level live endpoint を Laravel fixture へ流せず、consumer の narrow proxy に fixture ID whitelist を追加した。minigo/x/storybook の不具合というより per-book absolute path routing hook がない friction なので、詳細は `storybook-with-minigo.md` に記録した。別途、detail meta が legacy から `· · Last updated` と二重中点になる既存表示バグを見つけたため bugs.md #45 に記録した。今回は parity を優先して直していない。

## 26. pulls files/comment creation slice（2026-12-09）

`GET /pulls/{id}/files` と `POST /pulls/{id}/comments` を Laravel route/view へ移し、detail slice で残っていた transitional mismatch（Laravel detail から legacy create への POST）を解消した。files page からの line comment、detail の conversation comment、no-JS/partial、CSRF が同じ Laravel endpoint に集約された。

実装メモ:

- diff 表示の range は detail と同じで、open PR は live merge-base → live head、closed/merged PR は recorded SHA / pin ref の archive range を使う。combined diff は `ChangedFiles` の path と `diff --git` header を対応付けて file ごとに分割し、8MiB truncation 時だけ per-file diff へ fallback する。binary file 判定、rename の `old → new`、delete の `/dev/null` 表示も legacy contract を写した。
- unified diff parsing/annotation は legacy `internal/web` 側の unexported helper を写経した。pulls migration 中の temporary duplication とし、共通化するか legacy cleanup で消すかは後続 slice に送る。写経中に既存 bug を2件見つけ、legacy/Laravel 両方で直した。1件は `RowID` を代入する前に `CommentURL` を組み立てていて fragment が空になる問題、もう1件は rename 以外でも `path → path` と二重表示される問題（bugs.md #46/#47）。
- line anchor は deletion だけ left side（old path/old line number）、context/addition は right side（new path/new line number）へ向ける。rename では old/new 両 path に付いた anchored comments を1つの file card へ集め、作成時刻順に並べる。left side comment は rename 前の old path を保持する。
- `POST /pulls/{id}/comments` は plain/anchored を optional field で分岐する。body は typed input validation、anchor は `gitrepo.ValidatePath` + positive line + side 検証に加えて、対象 path が `ChangedFiles` に含まれることを確認する。open PR では live head SHA を `AnchorSHA` とし、left side なら live merge-base、right side なら live head の blob から前後2行の `DiffSnippet` を保存する。closed/merged PR では recorded SHA / merge-base を使う。
- validation error の no-JS 応答は既存 Laravel slice と同じ redirect-back + flashed errors/old input、`X-Partial` 応答は 422 `pr_comment_form` fragment。成功時の `X-Partial` は conversation append 用の `pr_comment_append` fragment。no-JS 成功は plain なら detail anchor、anchored/`back=files` なら files anchor へ 303。
- files page の line-comment form は legacy と同じく `data-partial` を付けない。append fragment は conversation `<li>` であり、diff table row へ挿入する形ではないため。これは partial submit の漏れではなく response shape の違いによる。
- malformed anchor は 400、diff 外 path は 422 だが、styled legacy error page ではなく framework generic error page になる。metadata shell の duplicate/same-ref error と同じく、pulls cleanup slice で error parity を判断する。

server-side feature test では、files page の diff rows/open form/CSRF token、plain comment の CSRF 403+header・partial 422・partial append・no-JS 303、left/right anchored comment の validation・redirect・`AnchorSHA`/`DiffSnippet` snapshot、rename file の header と old path/left line anchor を固定した。rename test では 100% rename だと差分行がなく anchor を検証できないため、類似度を保ったまま1行だけ変更する fixture を作った。storybook fixture には fixed merge-base、changed file、diff、snippet を追加し、`StoryLaravelPullFiles` で open line-comment form を render できるようにした。`make test-storybook` を含む full validation は通過。

minigo/x/storybook 側の新しい不足や迂回は出なかった。fixture は compiled host boundary のまま `PullRepo` fake を満たすだけで足りた。

## 27. pulls git mutation slice（2026-12-09）

`POST /pulls/{id}/status`、`POST /pulls/{id}/repair-pin`、`GET/POST /pulls/{id}/merge` を Laravel route/view へ移した。これで browser pulls の読み書き route は一通り Laravel ownership になり、legacy pulls に残る browser handler は cleanup 対象になった。

実装メモ:

- close は legacy と同じ write ordering を保つ。open であることを先に確認し、live head を resolve、head があるときだけ pin を update、その後に merge-base を解決して store へ `head_sha`/`merge_base_sha` を記録する。pin update に失敗した close は DB だけ archive しないようエラーにする。reopen は store transition に任せ、merged からの reopen や open からの close retry は 409。
- repair-pin は detail の warning で使う `PinRepairState` と同じ expected SHA rule を使い、healthy なら git write せず detail へ戻る。open PR は live head、closed/merged PR は recorded head SHA を target にし、観測した current pin（missing なら空）に対する compare-and-swapで修復する。concurrent update は 409。
- merge confirmation は legacy template を Laravel view へ移し、clean/conflict/unknown の表示、method radio、CSRF hidden field を持つ。conflict 中は legacy と同じく form を出さず back linkだけ表示する。したがって conflict 状態の response 自体からは CSRF token を取れないが、これは retry不可状態を表示しているだけで、解消後の GET では form が戻る。
- merge POST は DB reservation 取得後に git merge を実行し、reservation は defer で解放する。git merge の context には `store.MergeGitTimeout`（2分）を付け、5分の DB lease より先に git operation が終わる構成を保つ。成功時は pin を更新し、merge SHA/method/head/merge-baseを reservation token 付きで store へ記録する。pin 更新失敗は git merge 確定後なので log-only。
- merge conflict、dirty worktree、base moved（concurrent update）は 409 で confirmation を再表示する。テストでは conflict/dirty 後に `ReserveMerge` が再度取れることを確認し、timeout は2分待つのではなく stub repo が受け取る context deadline を検査した。concurrent update は stub repo で `gitrepo.ErrConcurrentUpdate` を返し、base moved error を含む 409 re-render と reservation releaseを確認した。
- status/repair/merge form は `data-partial` を付けず classic POST → 303 PRG のまま。live update は従来どおり store mutation event → SSE invalidation → fragment refetch が担う。

server-side feature test では、status CSRF 403+header、close 時の pin/head/merge-base archive、repeated close 409、reopen、unknown status 400、missing pin と stale closed pin の repair、merge form の clean preview/CSRF/method radio、squash merge後の DB row/pin/base SHA、conflict/dirty re-renderと reservation release、unknown method 400、merge/close の reservation conflict、closed PR merge 409、merge context deadline、concurrent update re-renderを固定した。storybook には `StoryLaravelPullMerge` を追加し、fake repo/store interfaceを mutation 対応へ広げた。`make test-storybook` を含む full validation は通過。

minigo/x/storybook 側の新しい不足や迂回は出なかった。`make test-storybook` は upstream minigo を fast-forward したが、storybook の挙動差や新しい回避策は観測しなかった。

## 28. pulls legacy browser cleanup slice（2026-12-09）

legacy `internal/web` の pulls browser handlers/routes/templates/renderers/stories を削除し、browser `/pulls` ownership を Laravel 側だけにした。API/CLI 側の `internal/api` / `internal/client` / store contract は変えていない。

実装メモ:

- 削除対象は `internal/web/pulls.go`、`templates/pull*.html`、`renderPull*`、legacy storybook の pull page stories。message catalog と CSS/JS は削除しなかった。message catalog は Laravel view の `DynamicMessageFuncs` からも参照する共有 catalog で、CSS/JS の `.line-comment-form` や diff table style は migrated Laravel pages が同じ static asset 経由で使うため。
- `internal/web.Store` の PR methods は browser dead code ではない。legacy handler 内で `api.New(st, ...)` を mount する都合上、静的には同じ Store interface が API methods まで要求する。interface を browser/API に分離するかは残存 shell/static/API 境界の判断へ送る。
- diff parsing/annotation は package 抽出せず、`internal/laravelapp/pull_files.go` の実装だけを残した。API diff endpoint は raw unified diff を返し HTML 行分解を使わないため、共有化する consumer がいない。`splitUnifiedDiffs` の changed-file order regression test は Laravel package 側へ移した。
- `navWorkspace` は pulls pages からは消えたが、unscoped markdown preview が workspace linkify に使うため `internal/web/workspaces.go` へ移した。ついでに comment と違って slug 昇順の先頭を返していた bug #44 を直し、default workspace 優先・なければ先頭 fallback に揃えた。
- repo なしの最終 contract を test 化した。Laravel front controller では `/pulls`、`/pulls/new`、`/pulls/{id}`、files、merge が 404 で issues page の nav に pulls link が出ない。repo ありでも legacy handler だけを直接立てた場合の `/pulls` は 404 になる。production は必ず FrontController なのでこれは意図した inversion で、legacy direct mount は fallback/storybook 用と割り切る。

検証では、legacy direct `/pulls` 404、repo-less Laravel `/pulls` 系 404/nav 非表示、移した diff splitter、既存 Laravel pulls feature tests、API/CLI tests、storybook tests を通した。full `go test ./...` と `make test-storybook` は通過。さらに `tools/demo-pr-history.sh` の fixture DB/repo を使って実サーバーを起動し、`/pulls?status=all` に merged/closed の2件、detail/files/article/comments fragments が 200 で出ることを curl で確認した。`ZATUDAN_REPO=off` の実サーバーでは `/pulls`・new/detail/files/merge が 404 で issues nav の pulls link も 0 件だった。gofmt 確認は削除 file を stage する前の `git ls-files` が deleted path を返すため一度 `lstat` で失敗した。この gotcha は pitfalls.md へ記録した。

minigo/x/storybook 側の新しい不足や迂回は出なかった。legacy storybook から旧 pull page stories を消しても unified library の Laravel pull storiesが残り、`make test-storybook` が通ることを確認した。

## 29. 残存 shell/static/API 境界の判断（2026-12-09）

pulls cleanup 後に残る legacy ownership を inventory した。browser resource page はほぼ Laravel route へ移った一方、home、`/locale`、`/static/`、JSON API、styled 404 fallback が残っている。

判断:

- home と `/locale` は Laravel へ移す。root redirect は default workspace → first workspace → `/workspaces` の小さい分岐、`/locale` は valid lang + same-origin Referer へ戻るだけなので、framework 移行のコストより front controller 側へ揃える利益が大きい。legacy direct mount/storybook 用の実装はすぐには消さない。
- `/static/` は legacy/stdlib ownership に残す。Laravel v0.3.0 の docs では fallback 前に public directory の physical file を serve するが、zatudan の asset は embed.FS 上の exact path で、content hash query、immutable cache、ETag/304、gzip variant、speculationrules の特殊 media typeを持つ。これを Laravel handler へ移しても abstraction の利より custom response 再実装が増える。
- JSON API は Laravel へ移さない。`internal/api` は token auth、versioned `/api/v1` wire、JSON error shape、CLI compatibility を持ち、browser MPA migration の成果とは独立している。Laravel API routes は `/api/v1` prefix と JSON error をサポートするが、全 endpoint を写しても CLI contract を変えない限り学びが薄い。
- 404 fallback は static/API を legacy に残す間は legacy shell ownershipに残す。`route.Handle("/{fallback...}", legacy)` は一時的な scaffold というより、stdlib mux の method/trailing slash/static/API/styled 404 semantics を保つ adapter。なお、migrated Laravel route 自身が `Abort` した場合の error page は framework generic のままで legacy styled page と異なる。これは fallback ownership とは別問題なので、error page parity slice として TODO へ分けた。

この判断自体は docs-only で、minigo/x/storybook 側の新しい不足や迂回は出ていない。framework docs 側でも、public file serving・API prefix/JSON errors・fallback が GET/HEAD only・custom error renderingという今回必要な仕様は確認できた。次は home/locale slice を実装する。

## 30. shell home/locale slice（2026-12-09）

shell boundary判断に従い、`GET /` と `GET /locale` を Laravel route へ移した。legacy implementation は direct mount/storybook 用に残し、production の front controller では Laravel route が先にマッチする。

実装メモ:

- root redirect の workspace lookup は legacy compatibility redirect と同じ default workspace → first workspace fallback が必要だったため、`lookupDefaultWorkspace` へ共通化した。workspace が1つも無い場合だけ `/workspaces` へ行く既存分岐も保つ。
- `/locale` は `legacyweb.NormalizeLang` を使い、invalid lang は Accept-Language や既存 cookie に関係なく default `en` へ落とす legacy contract を保つ。Referer は same-origin absolute path だけを採用し、cross-origin/scheme-relative では `/` へ戻す。
- 初回の実サーバー検証で、Laravel web group に入れた redirect endpoint から `zatudan_laravel_session` と `XSRF-TOKEN` が出ていた。legacy endpoint は stateless なので、home/locale では `StartSession` / `ValidateCSRFToken` を外し、Set-Cookie が `/` では0個、`/locale` では plaintext `lang` だけになることを実サーバーでも確認した。この挙動は pitfalls.md に記録した。
- `lang` は `EncryptCookies` exception に既に入っていたため、追加の cookie 例外は不要だった。`SameSite=Lax` と `Max-Age` も legacy `LangCookie` をそのまま返す。

server-side feature test では root の default workspace redirect、default 削除後の first workspace fallback、stateless redirect に cookie が出ないこと、`/locale` の 303/Referer query 保持/plaintext lang cookie/cross-origin Referer fallback/invalid lang の default 化を固定した。full `go test ./...`、実サーバー curl、`make test-storybook` を通した。minigo/x/storybook 側の新しい不足や迂回は出ていない。

## 31. Laravel error page parity slice（2026-12-09）

migrated Laravel routes の error page を調査し、framework generic page のままだった browser HTML error を legacy styled error page へ寄せた。対象は fallback legacy handler が返すものではなく、Laravel handler 自身が `Abort`/`Fail` した response。

調査結果:

- 404 は missing issue/discussion/pull/comment などで legacy `ErrNotFoundH/M` を失い、framework reason phrase だけになっていた。
- 409 は version conflict、PR transition、duplicate PR、merge reservation/pin conflict で heading/message が消えていた。特に pulls は同じ 409 でも update conflict・invalid transition・not mergeable の3系統に分かれる。
- 422 は same ref、anchor path outside diff、answer不可、last workspace delete で別 copy を持つ。validation `InputError` の 422 とは別物で、後者は redirect-back contract がある。
- 400 は invalid status/hide reason/archive value/ids/merge method/anchor/reply targetなど endpoint 固有 copy を持つ。500 は underlying error を出さず、localized generic copyだけを出すのが legacy contract。
- automatic `errors/4xx.html`/`5xx.html` も使えるが、受け取るのは `web.ErrorPage` のみ。layout へ user を渡し、409/422 の domain copy を error identity から解決する必要があったため、今回は `web.Errors.Render` を選んだ。

実装メモ:

- `errors.error` view は legacy `error.html` と同じ構造で、`error-page card`、status code、heading、message、`/issues` への戻り link を持つ。workspace nav state は legacy error page と同じく持たせず、有効な legacy session user だけ header へ残す。
- handler で localized string を焼かず、message key と cause を持つ `localizedError` を error chain に入れる。renderer が現在 locale で key を解決するため、日本語 cookie でも同じ error path が localized copy になる。
- pulls の store sentinel mapping、missing optimistic-concurrency token、pin/merge/status/anchor errors、issues/discussions/labels の代表 400 errors を exact legacy copy へ寄せた。path だけでは判別できない invalid thread id と invalid ids は呼び出し側で分けた。
- framework custom Render は validation redirect より先に呼ばれる。最初に全 error を styled view にしたところ、既存の form validation が redirect-back 302 ではなく styled 422 になり大量 regression になった。`InputError` は nil を返して framework 側へ戻すことで解消した。
- custom Render が response を返すと default error renderer による `web.Error.Header` copy が走らない。CSRF test で `X-CSRF-Error` が落ち得ることが分かったため、custom responseへ header を引き継ぐ。これは framework docs の custom Render 例だけでは気づきにくい落とし穴だった。
- `ExpectsJSON` は framework JSON error に任せる。browser parity と JSON API contract を混ぜない。

server-side feature test では、styled/localized 404（英語・日本語）、500 で underlying error を隠すこと、same-ref 422、duplicate PR 409、CSRF mismatch header を固定した。storybook 側には missing issue を通る styled 404 render test を追加し、disk-backed view loaderでも error view が読めることを確認した。full `go test ./...` と `make test-storybook` は通過。実サーバーでは `/w/default/issues/999` の英語/日本語 404 が styled page であること、tokenless POST が 403 + `X-CSRF-Error: token-mismatch` を保つことを curl 相当の HTTP client で確認した。`make test-storybook` は upstream minigo を `e6282e1` から `ef153a0` へ fast-forward したが、storybook の挙動差や新しい回避策は観測しなかった。

## 32. Laravel ORM/model 移行判断（2026-12-09）

TODO の最後の判断項目として、既存 `internal/store` を残すか Laravel ORM/model へ移すかを小さな sqlite probe で確認した。結論は **ORM/model へ移さず、`internal/store` を system of record として残す**。

probe の結果:

- Unix seconds INTEGER の `created_at` を持つ row を `model.Query[Workspace]().Get(ctx)` で読むと、`sql: Scan error ... db: a time column holds a time or text, but this one holds a int64` になった。Laravel model の `time.Time` は SQLite 上 text datetime を期待する。
- 同じ INTEGER declared column に `model.Create` で insert すると、Laravel は `2026-12-09 02:01:15.350986` のような text datetime を書き、model から読み返せた。SQLite dynamic typing では動くが、既存 integer row と混在する。
- 既存 row を `update ... set created_at = datetime(created_at, 'unixepoch')` で変換すると、table rebuild なしでも model から読めた。したがって timestamp conversion 自体は不可能ではない。
- ただし `merging_at` は wall-clock timestamp ではなく Unix nano lease token なので、この変換へ巻き込んではいけない。session expiry、moderation timestamps、PR closed/merge timestamps、changes.created_at など変換対象の分類は必要。

移行しない理由:

- conversion の難しさだけが理由ではない。store の核心は simple CRUD ではなく、optimistic concurrency の conditional update、moderation state machine、merge reservation lease、label join/aggregation、search query、mutation と `changes` hint の atomic transaction、CLI からの cross-process watch である。model 化してもこれらは raw SQL/query builder か専用 transaction 設計に残る。
- partial migration では Laravel DB connection と既存 store pool が分かれ、mutation と `changes` hint を同じ transaction に入れられない。`db.From(ctx)` 前提に store を再設計すると、model 移行ではなく persistence layer 全体の書き換えになる。
- API/CLI/legacy fallback/live updates が同じ store contract に乗っている。browser slice の学びを深める目的に対して、永続化全体を揺らすリスクが大きい。
- users/sessions/password hash は既に legacy store ownership と決めている。認証を残したまま一部 table だけ model 化すると、ownership が増えるだけで framework convention にも近づかない。

この判断は docs-only でコード変更なし。`docs/ja/decisions.md` には最終判断と将来再検討するときの入口を記録した。minigo/x/storybook 側の論点ではなく、新しい不足や迂回も出ていない。

## 33. PR review 指摘の path trim / file anchor 修正（2026-12-09）

Devin Review が pull files slice に2件の実害バグを見つけた。どちらも Laravel migration 固有ではあるが、framework bug ではなく input normalization と id encoding の使い方の問題だった。

- `TrimStrings` は hidden field の `path` も trim する。git のファイル名は byte-exact なので、末尾空白を含む `space.txt ` への行コメントが `space.txt` として扱われ、同名の別ファイルへ付くか diff 外として 422 になる。framework docs 通り `TrimStrings{Except: []string{"path"}}` で field 単位に除外し、POST 経路の regression test を追加した。GET の open query は `r.URL.Query()` を直接読んでいたため影響しなかったが、body input は `ValidateInto` 経由で transform 済みだった。
- file anchor は非英数字を全部 `-` へ潰していたため、`docs-api.md` と `docs/api.md` のような別 path が同じ HTML id になった。非英数字 byte を `-xx` hex escape し、`-` 自身も escape する injective encoding に変えた。結果として `a.txt` の anchor は `f-a-2etxt` のように readable ではなくなるが、リンクの一意性を優先する。

この修正で気づいた framework 側の不足や storybook/minigo 側の迂回はない。`Except` API が用意されていたため、raw body を読み直す必要はなかった。
