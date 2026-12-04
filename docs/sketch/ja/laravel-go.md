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

beta 注意: 1.0 以前は breaking changes がありうる。`go.mod` は Go `1.27`、framework `go.laravel.com v0.2.0`。application module は convention として常に `app` で、自分の package は `app/models` のように import する（本リポジトリにそのまま適用すると大きな摩擦点）。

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
- storybook をどうするか。Laravel views を同じ story 駆動で見る仕組みは別途必要。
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
