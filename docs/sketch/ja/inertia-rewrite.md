# Inertia への書き換え実験の検討

調査・設計メモ（実装前の検討段階）。PR #166（`devin/1796783595-laravel-go-rearchitecture`）の上に、さらに Inertia + React へ書き換える実験をどう進めるかを整理する。

このメモは Laravel PHP の知識から類推せず、次の一次情報を確認した。

- `laravel/go` application skeleton（確認 commit: `b112e2d`、`.agents/skills/`、`bootstrap/app.go`、`vite.config.ts`、`resources/js/app.tsx`、`resources/views/app.html`、`package.json` / lockfile）
- `laravel/go-framework` v0.3.0（確認 commit: `dd3169b`、`.agents/skills/`、`docs/inertia.md`、`docs/vite.md`、`docs/deployment.md`、`inertia/*.go`、`middleware/csrf.go`）
- skeleton lockfileが実際に解決した `@inertiajs/react` / `@inertiajs/vite` 3.11.0 の配布コード
- このブランチの `bootstrap/app.go`、`routes/web.go`、`handlers/`、`resources/views/`、`resources/static/`、`support/`
- SPA fork `go-spa-sample`（確認 commit: `436226c`）の `web/src/live-updates.ts`、`Markdown.tsx`、`i18n.tsx`、`docs/sketch/ja/production.md`
- `@tanstack/markdown` 1.2.1 のnpm packageと repository（確認 commit: `5048646`、`docs/core-concepts/syntax-profile.md`、`docs/guides/extensions.md`、`docs/guides/react.md`、`docs/core-concepts/security.md`、`reports/sizes.md`）。packageをinstallして出力とcustom extensionの挙動も確認した。
- Inertia v3 routing docs、`laravel/wayfinder`（確認 commit: `83c56ac`）、`laravel/vite-plugin-wayfinder`（確認 commit: `33319df`）、`tighten/ziggy`（確認 commit: `332b33c`）。

## 結論

Inertia 化は「`X-Partial` fragment を別ライブラリへ置き換える」程度の変更ではない。HTML rendering、client navigation、form submission、live update、frontend build、test、deployment の軸が同時に変わる。PR #166 が固定した「classic SSR / no-JS mutation / `X-Partial` / progressive enhancement」とは別系統の実験として扱うべき。

この実験の目的は、no-JSの製品要件を守ることではない。次の3系統を試した上で、その中間に位置するserver-drivenなReact画面遷移を評価することにある（2026-12-10 のPR commentによる明示）。

1. simpleな古典的SSR
2. Laravel for Goを利用した古典的SSR
3. simpleなSPA（`go-spa-sample`）

したがって、Inertia modeではJS必須を許容し、SSRやno-JS fallbackを実験の成功条件にしない。classic系はfallback productというより、比較対象のbaselineとして残る。

実験としての推奨は次。

1. **既存の action/model/POST/PRG は最初は再利用する**。Inertia は JSON API を要求しないので、`go-spa-sample` のように `/api/v1` を browser frontend の正にはしない。
2. **GET page rendering だけを resource 単位で `web.View` から `inertia.Render` へ置き換える**。同じ URL と route name は維持し、classic と Inertia を startup flag で切り替える。
3. **最初の vertical slice は auth/workspaces ではなく、issues の一覧・詳細・作成・編集・コメント投稿まで含める**。簡単なページだけでは markdown、validation error、SSE、draft、optimistic concurrency という実際の難しさを評価できない。
4. **SSE endpoint は残し、fragment GET だけを Inertia partial reload へ置き換える**。最初から Reverb/Echo や Inertia live props は導入しない。
5. **実験は CSR-only と決定する**（2026-12-10 の指示）。Inertia modeではJS必須を許容し、SSR serverとno-JS mutation維持は実験の要件にしない。classic系は比較baselineなので、Inertia mode側でno-JS互換を追わない。
6. **markdownもclient-side rendererを正にする**。`@tanstack/markdown` はGFMの主要部分、alert相当のcallout、URL filtering、React renderer、issue reference用inline extensionを持ち、CSR-only方針と相性がよい。Strangler Fig的な移行期間はGo側renderが残り得るが、二重実装を長期化させない。

最も大きい未決事項は次の5つ。

- frontend build artifact（`public/build`）をどう配備するか。Go binaryにはviewsはembedされるが、framework v0.3.0では `public/` は実行時ディレクトリとして必要。CSR-onlyなのでSSR serverは要件から外せる。
- zatudan の `support/uimessages` の Go struct catalog を、server解決localeと矛盾しない React メッセージ catalog へどう移すか。
- server-side named routes を React props へどう渡すか。Laravel PHPではZiggyよりWayfinder寄りだが、どちらもLaravel for Goでは使えない。初期は公式docsどおりserver生成URLをpropsへ入れ、必要ならWayfinder風TS generatorを検討する。
- `@tanstack/markdown` + custom extensions で、goldmark + カスタム `#N` linkification + hard wrapsの実用parityをどこまで取れるか。
- 現行の homemade storybook が html/template 中心なので、React component の検証基盤をどうするか。

## 現行構成の棚卸し

PR #166時点のブラウザ側は、大きく次の層になっている。

- **GET full page**: handler が view model を組み立て、`web.View("issues.index", page)` などで `resources/views/**/*.html` を render する。
- **POST mutation**: typed input を validate し、成功時は `303 SeeOther` で PRG。失敗時は redirect back + flashed validation errors。
- **`X-Partial` fragment form POST**: `support/partial.Wants` が `X-Partial: 1` を見て、成功時に redirectではなく HTML fragment を返す。
- **fragment GET + SSE**: `resources/static/live-updates.js` が EventSource の hint（内容ではなく「再取得せよ」）を受け、`/fragments/...` を fetchしてDOM差し替えする。
- **server renderの付加価値**: goldmark + GFM + alert blockquote + raw HTML除去 + dangerous scheme neutralize + hard break + workspace内 `#N` issue linkification を `support/markdown` が行う。

`routes/web.go` には約93件の localized route 登録があり、fragment endpoint は10件、SSE endpoint は6件ある。view template は26件、`resources/static` の JS module は24件ある。特に次は単純な置き換えではない。

- `resources/static/markdown-editor.js`: write/preview tab、server-rendered preview、localStorage draft、crash-safe cleanup cookie、Ctrl/Cmd+Enter。
- `resources/static/live-updates.js`: SSE reconnect、visibility制御、event coalescing、DOM差し替え時の reply/moderation draft保存。
- `handlers/pullfiles`: unified diff parse、行番号、side、comment anchor、open line-comment stateを組み合わせた複雑な view model。
- `support/uimessages`: 約330項目の message catalogがGo struct + template funcsとして組み込まれている。

一方で、PR #166後の handler は既に「ページ用データを組み立てる関数」と「HTMLに返す関数」が分かれ始めている。例えば `handlers/issues.Index` は `listPage(r)` を作ってから `web.View` へ渡している。Inertia化でも最初の入口はここで、model/query/action を全面改写する必要はない。

## Laravel for Go v0.3.0 の Inertia の実際

### server側

`inertia.Middleware` は `RootView`、`Share`、`Version`、`ErrorPage`、`EncryptHistory`、`RootID`、`AllErrors` などを持つ。skeletonでは `auth.Session` の後に web middleware へ追加されている。

```go
m.Web.Append(inertia.Middleware{
    Share:     share,
    ErrorPage: "Error",
})
```

`Share` は全 Inertia page にマージされる props を返す。skeletonでは app nameとsession flashの `status` を返している。

`inertia.Render(component, props...)` は component名と propsを受け取る。`inertia.RenderPage` に渡す `inertia.Page` interfaceは `Component() string` を要求するだけで、page struct本体はencoding/jsonでprops化される。props wrapperとして `Always`、`Optional`、`Defer`、`Merge`、`DeepMerge`、`Once`、`Scroll`、`Live` がある。

重要なのは、framework側がHTML templateではなく「page object JSON + root view」を返す点である。Inertia visitではbodyがpage JSON、初回通常GETではroot HTMLの `data-page` に同じpage JSONが入る。HTML fragment renderingはInertia本体の仕事ではない。

### middleware適用範囲

`docs/inertia.md` は web middlewareへ追加する手順を説明するが、implementation上は通常のmiddlewareなのでroute groupへも付けられる。zatudanの実験で全ページを一度に移行しないなら、`inertia.Middleware` をglobal web middlewareへ入れるべきではない。理由は `ErrorPage` を設定したmiddlewareが、Inertia visitかどうかに関係なく 4xx/5xx responseをError pageへ変換する経路を持つため、未移行のclassic pageのerror表示まで変わりうる。

したがって混在期間は、移行済みrouteだけをまとめるgroupに対して付ける。

```go
inertiaRoutes := route.Middleware(inertia.Middleware{
    Share:     inertiaShare,
    ErrorPage: "Error",
    EncryptHistory: true,
})
```

この形なら classic resource と Inertia resource をroute単位で切り替えられる。

### root view / Vite

skeletonの `resources/views/app.html` は root viewで、次をrenderしている。

```html
{{viteReactRefresh}}
{{vite "resources/js/app.tsx" (print "resources/js/pages/" .Component ".tsx")}}
{{.Head}}
...
{{.Body}}
```

`resources/js/app.tsx` は `createInertiaApp({ serverHead: true, progress: ... })` を呼ぶだけで、page resolverを書いていない。これは `@inertiajs/vite` 3.11.0 pluginが `createInertiaApp()` に `pages` / `resolve` が無いことを検出し、`import.meta.glob` を使うresolverをbuild時に注入するため。つまり skeletonの「短い `app.tsx`」は plugin依存の意図した形であって、省略漏れではない。

skeleton lockfileでは `@inertiajs/react` / `@inertiajs/vite` 3.11.0、React 19.3.1、Vite Plus 1.8.0、TypeScript 5.9.3、Tailwind 4.3.5が解決されていた。

### form / Link / SSR（SSRは将来選択肢）

`@inertiajs/react` 3.11.0の実コードでは、`Form` はJS環境ではsubmitを `preventDefault` してInertia requestへ変換する。一方SSR時には実際の `<form action method>` をrenderする。`Form` には `resetOnSuccess`、`setDefaultsOnSuccess`、`transform`、error表示slotなどがある。

`Link` はGETなら実際の `href` を持つ `<a>` として使える。ただし非GETの `Link` は既定でbutton相当であり、no-JS mutation fallbackにはならない。zatudanのmutationは既にPOST中心なので、Inertiaでは `Link method="post"` ではなく `<Form method="post">` を使うほうがnative semanticsに近い。

SSRは既定で無効。有効化は `INERTIA_SSR=true`。local developmentでは `npm run dev` 中にViteがon-demand renderし、productionでは `npm run build:ssr` の後 `node bootstrap/ssr/app.js` を別processで動かす。Go appは既定で `http://127.0.0.1:13714` のSSR serverへpage renderを依頼し、失敗時はCSRへfallbackする。framework deployment docsは Go binaryに加えて `public/`、`storage/`、必要なら `bootstrap/ssr/` を配置すると明記している。CSR-onlyの今回の実験では `INERTIA_SSR` を有効にせず、`build:ssr` / SSR server / `bootstrap/ssr/` は対象外とする。Go binary単体配布の問題は、SSR serverではなく `public/build` assetの扱いに限定して考える。

### CSRF / validation / error

frameworkの `ValidateCSRFToken` は `_token` form field、`X-CSRF-TOKEN` header、または `X-XSRF-TOKEN` headerを受ける。`XSRF-TOKEN` cookieはrefreshされ、cookieが暗号化されていてもサーバ側で処理される。zatudanは既にweb middlewareとしてCSRF validationを使っているので、Inertia formへ移ってもPOST routeの認証・CSRF modelは大きく変えなくてよい。

validation失敗時はredirect backし、session flash経由でpage propsの `errors` に入る。`AllErrors` をtrueにするとfieldごとの全件、falseなら先頭エラー。既存UIがfieldごとに最初のエラー中心なら、初期はfalseのままでよい。

CSRF token mismatchはframework v0.3.0では `403` `middleware.ErrCSRFTokenMismatch` になる。CSRF protectionは `inertia.Middleware` より前で失敗するため、そのままではbuilt-in 403 pageがInertia clientのmodalに表示される。framework docsは、Inertia visitだけredirect back + flash noticeへ変える `renderError`、またはclient側で `httpException` listenerを使う方法を示している。zatudanではsession CSRFを常時使うので、これはoptionalではなく移行タスクに入れるべき。

### head

`head` packageはInertiaでもserver側でhead metadataを組み立てる。root viewが `{{.Head}}` をrenderし、clientは `serverHead: true` でhead propsを反映する。partial reloadでは `head` propが省略されて既存headを維持する。`<Head><title>` を二重に使うとhydration後にserver titleを置き換えるので、title/description/OGの正はserver側 `head.Merge` に寄せるべき。

## zatudanへ適用したときの設計

## 1. 起動モードとroute配置

最初から全routeを書き換えない。`routes.Web` 内でresourceごとに classic registration と Inertia registrationを切り替える。

```go
func Web(route *routing.Router, cfg *config.Config) {
    registerShellAndCompatibility(route)
    registerLabelsClassic(route)
    registerDiscussionsClassic(route)
    registerPullsClassic(route)

    if frontendMode() == "inertia" {
        registerAuthInertia(route)
        registerWorkspacesInertia(route)
        registerIssuesInertia(route)
    } else {
        registerAuthClassic(route)
        registerWorkspacesClassic(route)
        registerIssuesClassic(route)
    }
}
```

route path と `.Name(...)` は変えない。こうすると既存の `routepath`、redirect、test、CLI/API compatibilityを保ったまま、GET renderingだけ差し替えられる。同じmethod+pathを両方登録はできないので、runtimeに両方を同居させるのではなくstartup flagで選ぶ。

`frontendMode` は `cmd/zatudan` / `bootstrap` のstartup contractに入れる。ただし実験初期だけなら環境変数 `ZATUDAN_FRONTEND=inertia` で十分。恒久機能にするかは実験後に決める。

実験場所は、現状の方針どおり **このrepoで進める** のを既定にする。`go-spa-sample` のように別repoへ分ける案もあるが、目的が3系統の中間比較なら、同じaction/model/route/validationを共有できるこのrepo内実験のほうが差分を測りやすい。別repo化は、Inertia lineが大きく育ってclassic lineと依存関係が邪魔になった場合の退避先と考える。

| 配置 | 利点 | 欠点 |
|---|---|---|
| このrepo + startup flag | action/model/POST/PRG/API compatibilityを直接共有でき、classicとのA/B比較がしやすい | 混在期間はview/React/test/buildの二重化がある |
| このrepo内の書き換えbranch | runtime分岐を持たずシンプル | classicとの同時比較や段階rollbackがしにくい |
| `go-spa-sample` 風の別repo | legacy資産に引っ張られずfrontendを作れる | backend/action/routeの複製か共有仕組みが必要で、「Inertiaだから既存server側を再利用できる」という検証自体がぼける |

startup flag自体は比較のための実装手段なので、最終的にInertiaへ寄せる判断をした後は残さなくてよい。

## 2. POST/PRGは最初は変えない

InertiaはJSON APIを要求しない。既存の `Store`/`Update`/`Destroy` handlerは、通常formとInertia formの両方から同じPOST bodyを受けられる。成功時の `303 SeeOther` はInertia middlewareがvisit向けに調整し、通常ブラウザでは従来どおりPRGになる。

したがって最初の変更はGET側だけでよい。

```go
func IndexInertia(r *lweb.Request) *lweb.Response {
    page, err := listPage(r) // 既存query/filter/pagination/model assemblyを再利用
    if err != nil {
        return workspace.Error(err)
    }
    return inertia.RenderPage(toIssueIndexProps(r, page))
}
```

問題は `listPage` がtemplate用の `layout.Base` や `template.HTML`、URL生成済み文字列、helper依存のview structを含むこと。そのままJSON化せず、Inertia専用DTOを作る。

## 3. props DTOはtemplate view modelと分ける

Goのencoding/jsonは `json` tagが無いexported fieldをGo名のまま出力する。既存view structや `pager.Pager` はtemplate向けなので、そのまま返すと `Page` のような大文字keyになり、template.HTMLや内部型も漏れやすい。Inertia専用にsnake_case/camelCaseを決めてDTOを作る。

API/CLI compatibilityのwire contractとは別物なので、公開stable APIとして固定する必要はない。ただしReact側型と一致させるため、resourceごとにGo DTOとTS typeを近い形で管理する。

```go
type issueIndexPage struct {
    Workspace workspaceProps `json:"workspace"`
    Issues    []issueProps   `json:"issues"`
    Filter    filterProps    `json:"filter"`
    Pager     pagerProps     `json:"pager"`
    URLs      issueIndexURLs `json:"urls"`
}

func (issueIndexPage) Component() string { return "Issues/Index" }
```

`Issue` / `Comment` model自体にもjson tagがあるが、browser UIに必要な computed値（`hidden`、`can_hide`、`formatted_time`、action URL）は入っていない。model直返しではなく、handlerまたはhandler近接のmapperでpropsへ変換する。markdownはHTML化せずsourceをpropsへ入れ、client rendererへ渡す。

## 4. URLの渡し方を決める

Reactから `routepath` は呼べない。URL生成をどこへ置くかは、Inertia化で最初に設計が必要な点のひとつ。

### Laravel PHP側はZiggyよりWayfinder寄り

レビューで指摘されたとおり、現在のLaravel PHP + Inertia ecosystemはZiggyよりWayfinder寄りに見える。一次情報で確認した差分は次。

- Inertia v3 routing docsは、まず **server-sideでURLを生成してpropsへ入れる** 方法を示す。この例にはLaravel Go版もあり、`urls.Route` で `edit_url` / `create_url` をpropsへ入れている。
- その後のclient-side helperは「**When using Laravel PHP**」という前提でWayfinderとZiggyを挙げている。Laravel Go向けhelperは示されていない。
- WayfinderはLaravel official package（ただしbeta）で、Laravel PHPのrouter/controllerを解析し、import可能なtyped TypeScript functionsをbuild時生成する。starter kitsではすでに設定済みとInertia docsにも書かれている。
- Wayfinderのgenerated functionは `{ url, method }` を返す。`@inertiajs/react` 3.11.0の `Link` / `Form` はこのUrlMethodPair shapeを直接受けられるので、Inertiaとの相性はよい。
- ZiggyはTighten製で、named routesをruntimeのglobal `route()` helperから引く。type generationもあるが中心はroute名文字列とruntime config。route tableをclientへ出す量やtree-shakingの点ではWayfinderのほうが現代的。

したがって「今はZiggyよりWayfinder」という認識はLaravel PHPでは妥当。ただしWayfinder本体はComposer/PHP artisan/Laravel PHP router introspectionに依存するので、Laravel for Goからそのまま使うことはできない。`laravel/go-framework` v0.3.0内にも `wayfinder` / `ziggy` の記述は見つからなかった。

### zatudanでの選択肢

1. **server生成URLをpropsへ入れる**。show/edit/delete/comment POST/pagination/preview/SSE endpointなどを入れる。正確で、route変更に強い。Inertia公式docsの第一選択肢であり、Laravel Goの例もある。rowごとのURLが多い一覧ではpayloadが増える。
2. **route pattern manifestを共有しclientで埋める**。`/w/{workspace}/issues/{id}` のようなpatternを1回だけ送り、clientがplaceholder置換する。payloadは小さいが、URL生成ロジックがclientへ漏れる。
3. **Wayfinder風のTS route helperをbuild時生成する**。`{url, method}` を返すtype-safe functionを生成すれば、Inertiaの `Link` / `Form` にそのまま渡せる。payloadは減り、importされないrouteはbundleへ入らない。ただしgenerator自体を作る必要がある。

3は完全に不可能ではない。framework v0.3.0は `App.Routes()` を公開し、built-in `route:list --json` は `domain` / `methods` / `uri` / `name` / `handler` / `middleware` を返せる。URI中の `{workspace}` や `{id}` からTS parameter typeを `string | number` 程度で生成し、named routeごとに `resources/js/routes/...` へ関数を出すことはできる。`@inertiajs/react` が `{url,method}` を理解する以上、小さいzatudan独自generatorでも実用になる可能性はある。

ただし現状のzatudanではそのまま `route:list --json` を使えない。`cmd/zatudan` が独自にflag/subcommandを処理し、`route:list` をLaravel consoleへ渡さないため、実際に試すとroute listではなくserverが起動した。generatorを本格化するなら、route tableをdumpする専用commandか、bootstrap内で `App.Routes()` からJSON/TSを出力する小さい仕組みが必要。`route:list --json` 自体も `web.Route.Fields` を出力していないので、model binding由来のparameter typeまでは取れない。

初期実験は1を推奨する。zatudanの一覧は20件/ページで、URL文字列の重複よりroute誤りのほうが痛い。filter/tab/paginationのようなquery stringを伴うURLも、server側でcurrent queryを正しく合成できる1のほうが簡単である。vertical sliceでpayloadやDXの問題が見えたら、まず安定した単純リンクだけを3のWayfinder風generatorへ寄せ、全route manifest方式の2は採用しない。

## 5. shared propsとlocale

shared propsは少なくとも次を返す必要がある。

- `auth.user`: `models.CurrentUser` の最小props
- `locale`: `en` / `ja`
- `status` / flash message
- `appUrls`: logout、locale切替、workspaces rootなどlayout共通URL。page resource URLは `urls` を使うことが多いため、shared側は衝突しない名前にする
- `errors` はframeworkが追加するのでshareへ自前で入れない

注意点はlocale。現在の `i18n.Localize` はroute middlewareで、`i18n.StateFrom(ctx)` をhandler/view向けに設定する。Inertia middlewareの `Share` はhandlerより前にpropsを組み立てるので、`StateFrom` に依存するとmiddleware順序の影響を受ける。`Share`では `uimessages.ResolveLocaleForRoute` を直接使うか、locale解決をInertia middlewareより前のweb middlewareへ移す。`?lang=` redirectとcookie設定の責務を二重化しないことが重要。

React側のmessage catalogは、`go-spa-sample` の `web/src/i18n/en.ts` / `ja.ts` が近いが、そのままではない。go-spa版はmodule初期化で `localStorage` / `navigator` / `document` を触る。CSR-onlyならSSR unsafeさ自体は致命傷ではないが、serverが解決したlocaleとbrowser-local stateがずれる原因にはなる。message tableとformat関数は再利用候補、locale stateは `usePage().props.locale` から供給する形に作り直すほうがよい。

## 6. markdown表示

CSR-only決定により、ここは初期案の「server HTMLをpropsへ入れる」から **client-side markdown rendererを正にする** 方向へ変えるのが自然になった。CSRではSSR/HTML初期表示の利点を取らないので、serverがHTML文字列を返し続ける理由は薄い。server側が担うべきなのは、URL生成に必要なworkspace contextをpropsへ渡すことだけに近づく。

現行 `support/markdown` が持つ semanticsは次。

- goldmark GFM: table、strikethrough、task list、bare URL autolink
- `goldmark-alert`: `> [!WARNING]` などのGitHub風alert
- `html.WithHardWraps`: 単一改行を `<br>` として表示
- raw HTML omission、dangerous URL scheme neutralization
- workspace-awareな `#N` issue linkification。code span/blockや既存linkのlabelは書き換えない

`go-spa-sample` は `react-markdown` + `remark-gfm` + alert extensionを使うが、`#N` linkificationを持たない。またunified/remark系は機能は広いがdependency surfaceが大きい。レビューで挙がった `@tanstack/markdown` を確認すると、こちらのほうがzatudanの小さいfrontend方針に合う可能性が高い。

### TanStack Markdownで確認できたこと

`@tanstack/markdown` 1.2.1の実packageとrepo docsを確認した。要点は次。

- zero runtime dependencies。generated size reportではReact adapterがmin 17,847 bytes / gzip 6,998 bytes（React runtime除く）。callouts extensionはmin 506 bytes / gzip 335 bytes。
- table、task list、strikethroughはbuilt-in。GitHub-style calloutはopt-in extension。bare HTTP(S) autolinkは当初 `autolinksExtension()`。parity調査ではtrailing punctuationや`ftp://`の制御が不足したため、prototypeでは小さいcustom inline parserへ置き換えた。
- raw HTMLはdefaultでescapeされ、`javascript:` / `vbscript:` / `file:` / dangerous `data:` URLは除去される。React rendererは通常のtext/elementを返し、`allowHtml`時だけ `dangerouslySetInnerHTML` を使う。
- 完全なCommonMark/GFM conformanceはproject goalではない。autolinkはgoldmark linkify testdata inventoryで大部分を揃え、numeric character referenceと本文textのfull HTML5 named entity coverageもinline parserで揃えたが、link destination/image alt/title内entity、underscore emphasis内emailのparser-order差が残り、full GFM autolink conformanceは保証しない。attribute内entityはescape解決前のraw source semanticsが必要なため、AST後のapp側decodeはしないと評価した。
- soft newlineは `<br>` にならず、hard breakはbackslash newlineのみ。zatudanの `WithHardWraps` とはdefaultが違う。
- alert outputのclassは `markdown-alert markdown-alert-warning`、`markdown-alert-title`、`markdown-alert-content` で、現行CSSが期待する名前とほぼ同じ。ただしgoldmark-alertが入れるSVG iconは無い。

実際にnpm packageで試した出力でも、task list / strikethrough / alert / HTTP autolinkは動き、`line1\nline2` は `<br>` にならないことを確認した。

### `#N` linkificationとhard wrapはextensionで作れる

公式のextensions guideには、ほぼそのままissue reference用の `inlineParser` 例がある。zatudanではclientへworkspace slugを直接埋め込むより、serverが `routepath` で作った `issue_url_template`（例: `/w/default/issues/__ID__`）をpropsへ入れ、extension側は数値を置き換えるだけにすると、URL生成の正をserverへ残せる。extension hookはcode span、image alt text、link destinationでは実行されず、`inLink` ではskipできる。2026-12-12の評価では、この境界がimage alt/link destination内entity decodeをapp側で正確に実装できない主因であることが確認できた。試作では次の形で `see #12` だけを `/w/default/issues/12` へlink化し、`` `#13` `` と `[#14](/already)` を保護できた。

```ts
const issueReferences = (issueURLTemplate: string): MarkdownExtension => ({
  name: "issue-references",
  inlineParser: {
    markers: "#",
    parse({ source, index, inLink }) {
      if (inLink) return undefined
      const before = index === 0 ? "" : source[index - 1]
      if (before && /[\w#]/.test(before)) return undefined
      const match = /^#([0-9]+)/.exec(source.slice(index))
      if (!match) return undefined
      return {
        length: match[0].length,
        node: {
          type: "link",
          href: issueURLTemplate.replace("__ID__", match[1]),
          children: [{ type: "text", value: match[0] }],
        },
      }
    },
  },
})
```

hard wrapも `transformInline` で実現できることを確認した。text nodeの `\n` を `break` nodeへ分割すれば、`line1\nline2` は `<p>line1<br>line2</p>` になる。

```ts
function hardwrapNodes(nodes: InlineNode[]): InlineNode[] {
  return nodes.flatMap((node) => {
    if (node.type === "text" && node.value.includes("\n")) {
      return node.value.split("\n").flatMap((part, index, parts) => [
        ...(part ? [{ type: "text", value: part } as const] : []),
        ...(index < parts.length - 1 ? [{ type: "break" } as const] : []),
      ])
    }
    if ("children" in node && ["strong", "emphasis", "strike", "link"].includes(node.type)) {
      return [{ ...node, children: hardwrapNodes(node.children) }]
    }
    return [node]
  })
}

const hardwraps: MarkdownExtension = {
  name: "hardwraps",
  transformInline: hardwrapNodes,
}
```

実装時は型と再帰対象をTanStackのpublic ASTへ合わせて整える。少なくともextension API上は、goldmark `WithHardWraps` に近い表示を自作extensionで再現できる。

### client-side化の影響

client-side rendererを正にすると、次が変わる。

- propsには `body_html` ではなくmarkdown sourceを入れる。
- `MarkdownEditor` のpreviewはserver `/preview` を叩かず、同じReact markdown componentでlocal renderできる。`/preview` endpointは移行完了後に削除候補になる。
- server CPUのmarkdown render costはbrowserへ移る。goldmark側のLRU cacheはInertia modeでは不要になる。
- React componentはdefaultではHTML injectionを持たない。raw HTML parityのため `allowHtml` はparserがHTML nodeを認識する目的だけで有効化し、`omitRawHtml` transformがrender前に除去する。このinvariantを外すと `dangerouslySetInnerHTML` 経路が開くので、transformとsetを分けない。
- markdown rendererの配布はJS bundleへ入る。TanStackの実測sizeはunified/remark系より小さい。

残る差分は次なので、byte-for-byteではなく「zatudanが必要とするcorpusでparityを取る」方針がよい。

- raw HTML: prototypeでは `allowHtml` parser認識 + `omitRawHtml` transformでgoldmark同様にomitする。inline tagはtextを残し、空行区切りblockは内容ごと落ちる。段落直下の空行なしtype-6 block tagもgoldmarkのblock interruptionへ寄せた。indent edgeは2026-12-12のprobeで、`@tanstack/markdown` 1.2.1が0/3/4 spaces開始を同じASTへtrimすることが確認できたためapp側では実装しない。goldmarkでは4 spaces continuationのinline HTMLは本文が残り、0-3 spacesはHTML blockへ中断し、block先頭の4 spacesはindented code blockになるが、この区別にはleading indent/source positionかparser本体のblock semanticsが必要である。unterminated constructは2026-12-12に再評価し、block開始位置のcomment/scriptは`html` nodeになる一方、段落中断位置のunterminated comment/processing instruction/declaration/CDATAと`<script`単独行は`inlineHtml`にならずtextとして残ることを確認した。0/3/4 spaces trimとinline wrapper crossingも重なるためapp側text scanでは誤判定する。parser本体がblock-level HTML semanticsを持つか、unterminated construct/source position/leading indentをASTへ出す必要がある。終端行をまたぐinline構造も同じupstream境界に残る。
- autolink: custom inline parserで `www.`/email/HTTP(S)/FTPをlink化し、goldmark linkify testdata 24件のinventoryでは大部分をsemantic parityできた。entity textはnumeric character referenceとfull HTML5 named entityをraw sourceを見るinline parserでdecodeする。link destination、image alt text/title内のentityと、underscore emphasis内emailのparser-order差は残り、full GFM autolink conformanceまでは保証しない。attribute内entityはescaped `\&amp;`とunescaped `&amp;`をAST後で区別できないため、app側post-processでは実装しない。
- entity decodingのscope: 本文textではnumeric referenceに加え、browserのHTML5 tableを使うlazy textarea decoderでfull named entity coverageを持つ。npmの`entities`導入試行は`MarkdownEditor` chunkをminified +32.00kB / gzip +20.64kB増やしたため不採用で、browser decoderではproduction build差がgzip約0.02kBに収まった。legacy semicolonless prefix matchingで`&notit;`が`¬it;`へ化ける問題は、decoded textへsemicolonが残る場合を失敗とみなし、唯一`;`へdecodeされる`&semi;`だけ例外にして避ける。この方法はCSR-only/browser parser依存で、Trusted Types強制環境やSSR/nonbrowser rendererでは使えない。link destination/image alt/title内entityはescape解決前のraw source semanticsが必要なため引き続きupstream境界である。
- alert icon: alert outerをcustom component化し、goldmark-alert相当のSVG pathをtitleへ挿入する。`markdown-alert-content` wrapperはCSS/semantic役割がないのでflattenし、goldmarkと同じbody構造に合わせた。
- hard wrap / issue refs: custom extensionで再現できるが、nested inlineや既存link、code境界のregression testが必要。

したがって、レビューでの「TanStack Markdownを使って全部client sideにするか」という方向は **CSR-only前提では有力で、この実験ではclient-side renderingを正にする** のがよい。server HTML propsは最終形ではなく、Strangler Fig的な移行期間とparity比較のためだけに残す。

## 7. live updateの置き換え

SSE endpointと `liveupdates.Hub` はHTML fragmentに依存しない。event payloadは `{kind,target,parent,seq}` のhintなので、そのままInertia clientで使える。issue statusではoptional `cause`を足し、browser mutationのecho correlationに使う。残すのはSSE、消すのはfragment GETとDOM差し替え。

```ts
useLiveUpdates(eventsUrl, {
  comment: () => router.reload({ only: ["issue", "comments"] }),
  edit: () => router.reload({ only: ["issue", "comments"] }),
  status: () => router.reload({ only: ["issue"] }),
  remove: () => router.reload({ only: ["comments"] }),
  resync: () => router.reload(),
})
```

実装は上の直接対応ではなく、現在の `live-updates.js` とgo-spa `live-updates.ts` にある次の性質をReact hookへ移す必要がある。

- visibilityがhiddenなら接続を閉じ、visible復帰でresyncする
- event burstを250ms程度でcoalesceする
- reconnect後はwhole/partial resyncする
- `delete` hintはdetail pageからlistへ誘導する
- 更新中にtextareaやmoderation `<details>` のdraftを消さない

ReactではDOM replaceではなくreconciliationになるが、server propsを `value` にbindingしたcontrolled textareaはpartial reloadで入力途中を上書きしうる。comment/reply draftはserver propsと分離し、`defaultValue` + local state、または既存localStorage draft機構を正にする。`router.reload` の `preserveState` / `preserveScroll` の挙動をbrowser検証で確認してから決める。

Inertia 3.11にはlive propsがあるが、framework docsどおりEcho/Reverbのようなtransportが必要。zatudanは既存SSEで足りるので、live propsは後の比較対象に留める。

## 8. static JSの対応表

| 現行JS | Inertia/Reactでの方向 |
|---|---|
| `partial-submit.js` | `<Form>` / `useForm` に置き換え。全mutation移行後に削除 |
| `fragments.js` / fragment GET client | `router.reload({ only })` とReact renderingへ置き換え |
| `live-updates.js` / `live-issues.js` / `live-list.js` | SSEを受けるReact hook + partial reload。SSE serverは残す |
| `pagination-transition.js` | Inertia `<Link prefetch>` / client navigationへ置き換え。cross-document VT前提は消える |
| `speculation-rules.json` | Inertia prefetchへ置き換え。JSONファイルは不要になる可能性 |
| `markdown-editor.js` | `MarkdownEditor` React component。parity確立後はpreviewも同じclient rendererでlocal renderし、server `/preview` endpointは移行期間だけ再利用 |
| `leave-guard.js` | Reactのdirty state + `beforeunload`/navigation guard。draft機構と統合設計が必要 |
| `enter-submit.js` | MarkdownEditor内のkey handler |
| `comment-submit-disabled.js` | `<Form processing>` stateによるdisable |
| `form-errors.js` | `<Form>` slotの `errors` / `aria-invalid` / `data-error` へ再実装 |
| `toast.js` / `announcer.js` | singleton polite live region + shared flash `notice` / SSE decisionで再実装。comment投稿/status toggle/comment hide-unhideのnoticeは`popover="manual"` visual toast、named region、Close、focus restore、timed dismissalまで移植し、own status mutationのSSE echo announcementはserver持久化したcausation token一致で抑制 |
| `copy-*.js` / `markdown-export.js` / `diff-collapse.js` 等 | 小さいReact component/hookへ移植。copy markdown/comment permalinkはClipboardItem/fallback付きhelperとvisible live statusで再実装 |
| Invoker Commands `command`/`commandfor` によるconfirm dialog | Reactでは `<dialog>` stateかbutton eventで再実装。native属性利用はmodern-web-guidanceを再確認 |

`X-Partial` はInertia requestでは送られないため、既存handlerの partial branchはInertia clientからは使われない。混在期間はclassic mode用に残り、全resource移行後に削除できる。

## 9. CSP / asset / deployment

現在のCSPは `script-src 'self'`、`connect-src 'self'` などを持つ。production buildならsame-originのVite assetは概ね合う。開発時のVite dev server/HMR/react refreshはinline preambleと `localhost:5173` のmodule/websocketを使うため、prototypeでは `public/hot` 検出時だけrequest nonceとloopback dev-server originを許可する。`public/hot` がないresponseではproduction CSPを変えない。実ブラウザではCSP violationなしでFast Refreshが動いた。

deploymentは大きな論点。framework docsではbuild手順が `npm run build` + `go build` で、binaryの隣に `public/` と `storage/`、SSRなら `bootstrap/ssr/` を置く。CSR-onlyの今回の実験では `bootstrap/ssr/` とNode SSR serverは対象外だが、`public/build` は残る。これは現行zatudanの「単一Go binaryにclassic static/viewをembed」から外れる。

2026-12-11に単一binary性を最小構成で確かめた。`go build ./cmd/zatudan` の約60MiB binaryだけを空directoryへ置くと、`GET /w/default/issues` は200で `data-page` JSONまで返るが、headには `<!-- Vite manifest not found -->` が入り、module scriptは出ず、`/build/assets/...` は404になる。CSR-only画面なので見た目上は「静的shellだけ返るが何も操作できない」状態になる。`public/build` をbinaryの隣へコピーすると、同じbinaryが `/build/assets/app-*.js` を200で返し、manifest hash由来のasset versionも `data-page` に入った。したがって現状のdeploy unitは「binary単体」ではなく「binary + `public/build`」である。

asset応答にも差がある。zatudan classicの `/static` はembed済みassetを起動時にgzipし、ETag/304とimmutable version queryを持つ。Inertia `/build` は当初disk上のfile servingでgzipがなかったが、prototypeではrepo-local handlerへ gzip/encoding別ETag/`Vary`/immutable cache/HEAD/range/root escape防止を足した。gzipはidentityより小さい時だけ使い、現在のentry `app-*.js` は359,024 bytes、network上109,936 bytesだった。asset transfer面ではclassicにかなり近づいたが、fileがembed済みではなくdisk artifactなので、deployment unitとmanifest/tag/version resolutionの差は残る。

deploy順序も無視できない。productionではframeworkのVite manifest cacheが有効で、manifestはprocess内で最初に読んだ値を保持する。`npm run build` 後はserver restartが必要で、新しいasset fileだけ先に置いても旧processは旧manifestを見る。immutable filenameなので旧HTMLと新HTMLの共存自体は可能だが、旧generationのassetを消すと旧HTMLが壊れる。rolling deployでは少なくとも旧process drainageまで旧assetを残すか、versioned artifact directoryをatomicに切り替える必要がある。asset version mismatch時の `409` + full reloadは自己修復の仕組みであり、deployのatomicityを代替しない。

`//go:embed public/build` で単一binaryへ戻すことは技術的には可能だが、asset fileをserveするだけでは足りない。2026-12-12にupstream現状を確認すると、repoが使うgo.laravel.com v0.3.0と `laravel/go-framework` 0.x HEAD `2fa02c2` の `vite.Vite` は同一で、`PublicDir` / `HotFile` をdisk pathとして持ち、entry解析、tags生成、asset version hash、hot file判定を `os.Stat` / `os.ReadFile` 経由で担っている。Inertia middlewareのdefault versionも `vite.From(r).ManifestHash()` なので、zatudan側でasset servingだけembed化してもHTML tagと409 versionはdisk manifestを見に行く。

`routing.Router.Assets` はembedded package assetをserveできるが `/vendor/{namespace}` 固定でcache bustingは `?id=` であり、Vite manifest/tag/asset-versionの責務は解決しない。kernel/routerの通常static servingもdisk path前提である。openな [upstream PR #486](https://github.com/laravel/go-framework/pull/486) は複数build directoryを同じ `PublicDir` から読む提案なので、FS-backed APIではchild buildへのFS伝播も決める必要がある。

embed化するなら次のいずれかが必要になる。

1. zatudan側にmanifest parser/tag renderer/version resolverを独自実装し、embedded FS handlerとセットで保守する。
2. frameworkへFS-backed Vite buildの仕組みを入れ、`vite.Vite` とasset servingが `fs.FS` を受け取れるようにする。
3. embedded FSを起動時にtemporary directoryへ展開し、既存disk前提のまま動かす。

3はsingle file distributionにはなるが、結局writable filesystem・temp cleanup・AV/権限・multi-process起動の問題を抱えるため、Go embedの利点を半分失う。1はprototypeの評価用としては重く、framework helperとの行動差分を自分で追うことになる。また `//go:embed` はcompile時にgenerated filesが必要なので、`npm run build` 前のplain `go build` を壊さないためにはbuild tagやplaceholderなど別の工夫が要る。Vite dev server/HMR経路もembedded production assetとは別扱いになる。

2をupstreamへ提案する場合の最小境界はresolutionとservingの分離である。resolution側は `vite.NewFS` または `Vite.Files fs.FS` のようなadditive APIでmanifest/tag/versionを `fs.FS` 上で計算し、disk modeへfallbackする。serving側は `/build` 専用FS handlerでよい。zatudanはclassic `/static` がembed済みで外部publicには `public/build` しかないため、public全体の `StaticFS` 一般化よりnarrowで十分である。dev hot fileはwritable disk前提なのでFS modeでは無効化/分離し、`public` 全体をembedして `hot` を焼き込まないようにする。gzip/encoding別ETag/`Vary`/immutable cache/HEAD/rangeはrepo-local handlerがquality barになる。embed.FSのfileは `io.Seeker` を実装するがgenericなfs.FSは保証しないので、range対応を全bytes bufferingで行うかseekable interfaceへ限定するかもupstreamが決める必要がある。symlink escapeもgenericなfs.FSでは防げないため、disk modeの `os.Root` security semanticsとimmutable embed modeを混同しないAPI説明が必要である。

したがってprototype段階の判断は、**独自embed adapterを実装しない**こととする。Inertia採用時の現実的なdeploymentは、framework標準どおり `npm run build` → `go build` の順で作り、binaryと同じartifact bundleへ `public/build` を入れる。単一binaryが製品要件として優先されるなら、upstreamへ「manifest/tags/version/asset servingを `fs.FS` 上で完結させる」feature提案をするのが正しい方向であり、repo内でdisk挙動を複製するのは避ける。これはInertia化の小さくない構造的コストであり、最終比較ではclassic SSRの明確な優位点として数える。

## 10. homemade storybook / component検証

現行storybookはGo templateとminigoを中心にしているため、React page/componentをそのままrenderできない。Inertia移行後の検証ループは別途必要。

実験初期の現実的な構成:

- Go feature test: `AssertInertia("Issues/Index")` と `AssertProp` でcomponent名・props形状を確認。`AssertInertia` は対応する `resources/js/pages` fileの存在も確認する。
- frontend static check: `npm run types:check`、`npm run check`、`npm run build`
- component test: go-spaのvitest browser-mode patternを借りる。ただし `useState`禁止などgo-spa固有ruleをそのまま持ち込む必要はない。Inertia propsをfixture化してpresentational componentを先に検証する。
- E2E: 実サーバを `-seed` で起動し、playwright-cliで navigation、validation error、SSE update、draft保持、CSP/console errorを確認。
- React Storybookを入れるかは実験後。まずvitest + fixtureで十分かを見る。

実験後は、component testを `npm run test:components` として導入済みである。system Chrome上のvitest browser-modeで `ConfirmDialog` のdialog semantics/cancelとvisual reference、`MarkdownEditor` のdraft保存・本物 `IssueMarkdown` rendererによるpreview、markdown parity fixtureのvisual referenceまで8 tests約2.4秒で確認できる。`MarkdownEditor` では `useSharedProps()` のmodule mockが必要だった。visual regressionはtest file横のreference PNGと `npm run test:components:update` で運用できる。さらにmanualな反復用として、Vite dev serverだけで開ける `fixtures.html` のdev-only fixture galleryを追加した。Go app/DBなしでMarkdown editor/rendererとConfirm dialogをin-place HMR付きで確認でき、variant hashでvalidation error、empty preview、alert matrix、hard wrap、dialog warning有無をdeep linkできる。processing lifecycle自体はdev-only delayed endpointのPOST 303 redirectとone-time in-memory result tokenで再現でき、ConfirmDialog fixtureもfragmentを保持するsynthetic delete endpointを持つ。submit開始は小さいDOM action logで見られ、document-level Inertia eventによりoverlapping submissionを含むsuccess/error result相関とnon-async interrupted outcome相関を記録し、programmatic visitはbefore detailのmethod/urlからunattributed entryとして補え、network/HTTP failureもcurrent-core event ordering依存のqueueで相関でき、explicit cancelはfinish detailのcancelled flagで記録でき、`<Form>`の`onCancelToken`によるform起因cancelも確認できる。ただしapp page fixture indexはなく、component variant indexのみで、index filterは `#index?q=...` のURL persistenceを持つ。variants grid/arrow key keyboard navigationはnative anchor listのほうが semanticsとfocus orderを単純に保つと評価し、実装しない判断にした。props controlもtext/boolean/select/numberのscalarを手動宣言するだけだが、non-default値のhash serializationとresetは持つ。action loggingはdocument-level Inertia eventによるoverlapping submissionとnon-async interruption相関を持つが、network error/http exception相関はpublic contractではないevent ordering heuristicに限られ、programmatic visitのinitiating component/callback attributionもなく、server validation logic/real session/old inputと実data mutationはfixture外で、delete endpointもfragment保持のsynthetic responseに留まる。direct Vite originなのでGo経由CSPも検証しない。したがってhomemade storybookの完全代替ではなく、CI寄りのfixed visual referenceとmanual寄りのfixture galleryを組み合わせた小さい代替である。

## prototype実施で判明したこと（2026-12-11）

運用・検証・実装上の罠は [inertia-prototype-notes.md](./inertia-prototype-notes.md) に分けて記録する。ここでは設計判断に効く結果だけを残す。

`devin/inertia-csr-prototype` にvertical sliceを実装し、`ZATUDAN_FRONTEND=inertia`、`-seed`、production buildの組み合わせで実ブラウザ確認した。現時点の対象は issue list/detail/new/edit、status toggle、comment create/edit/hide/unhide/delete、comment/issue deleteのnative dialog confirm、client-side markdown、Markdown editor/preview、localStorage draft restore、SSE invalidation、comment/issue editのversion conflict inline表示、login/register page、workspaces index/new/delete page。

確認できたこと:

- 既存POST/actionを変えずに、issue作成・編集・status toggle・comment投稿がInertia `<Form>` から動いた。`label_id[]` checkbox配列も既存binderへ届いた。
- validation redirect-backは動いた。空白だけのtitleではserver-side localized errorがfieldへ表示された。一方、完全に空のrequired inputはbrowser-native validationがnetwork前に止める。server validationのtestではこの差を意識する必要がある。
- fragment付きredirectはInertia visit中に `409` + `X-Inertia-Redirect` へ変換され、clientは最終的に `#comment-N` 付きURLへ着地した。network上で409が見えるのは異常ではなく、framework protocolどおりである。asset mismatchのfull reloadが使う `X-Inertia-Location` とはheaderが違う。
- SSE invalidationは動いた。別processの `zatu issue create --db ...` で作ったissueも、browser側のlistがpartial reloadで更新された。初版hookは常時接続だったため、hidden tabではcloseし、visible復帰時とreconnect時にinvalidateする形へ修正した。実際にtabをhiddenへ切り替えるE2Eでも、詳細commentとlistの新issueが復帰時に手動reloadなしで出現し、server log上の `/events` 切断/再接続も確認できた。issue detailではSSE decisionをevent kindごとに分け、edit/status/new commentだけreload成功後にsingleton polite live regionへannounceする。ただし自分のstatus mutationによる同target echoは、hidden form tokenを`changes.cause`へ永続化してSSE eventへ返し、exact一致する時だけannouncementを抑制する。reloadとcauseなしexternal mutationのannouncementは残し、2秒以内のexternal mutationも黙らない。同時可視な別windowではtokenが違うためannounceされ、hidden tabではSSE切断後のforeground resyncが最新stateをreloadし、issue detailでは `{issue, comments}` のvisible props snapshotが変わった時だけannounceする。2026-12-12にはbefore/after snapshot comparatorを足し、afterにだけ存在するcomment IDがあれば `New comment.`、それ以外は従来どおり `Issue updated.` をannounceする。無変化resyncとremoveはsilentである。comment edit/hideもsilentである。mixed changesやcomment内部変更のkindまでは復元しない。issue list/workspace indexでも、reload前後のvisible props snapshotが変わった時だけ `Updated.` をannounceし、filter外やbody-only editの無変化reloadでは黙る。他人がissueを削除した場合はpartial reloadすると404 HTMLのInertia error modalになるため、clientはreloadせずSSEをcloseしてinline deleted noticeを出す。自分のcomment投稿はSSEに依存せず、Inertia redirectだけsession flash `notice`と一意な `notice_id` を乗せ、landing pageで一度だけ `Comment posted.` をannounceしvisual toastも出す。文字列が同じ連続投稿でも再表示できるよう、React側はnotice文字列ではなくIDで重複判定する。
- `@tanstack/markdown` でhard wrap、`#N` linkification、table/task/strike、fenced code escaping、`https://`/`www.`/email autolink、callout、raw HTML omission、alert SVG icon/body structureが表示できた。代表corpusをgoldmarkと比較し、issue ref直後のhard wrapやcode/link内の`#N`除外もsemantic parityが取れている。autolink境界外の`&amp;`やnumeric reference、本文textのfull HTML5 named entityはinline parserで揃えた。dangerous imageもReactのVDOM制約を避けて空`src` attributeを保持し、goldmarkのneutralized DOMへ揃えた。残る差はindent/unterminated HTML block edge、attribute内entity decoding、underscore emphasis parser-order差である。
- production buildのsame-origin module assetは現行CSPで動いた。少なくともCSR production経路では、inline JSON `<script type="application/json">` と `/build/assets/*.js` がCSP問題を起こさなかった。Vite dev server/HMR経路も、`public/hot` 検出時だけnonceとlocalhost origin/websocketを許可する分離CSPで確認した。
- zatudanでは `public/build` が自動では配信されない。classic fallbackが未知pathを握るため、`/build/{path...}` を明示routeとして登録する必要があった。これはframework skeletonそのままの前提と違う、hybrid app固有の配線である。
- asset version mismatch時は `409` + `X-Inertia-Location` になりfull reloadへ戻る。manifest hashだけを変えたdeploy restart simulationでも、stale pageからのlink clickが409後200のfull reloadへ回復し、new versionのReact pageがconsole/CSP errorなしで描画された。これは期待どおりの自己修復だが、buildとserver restartがずれるdeploy手順では一時的に見えやすい。
- binary単体deployの実験では、`public/build` 不在でもInertia pageのinitial response自体は200で返り、headに `<!-- Vite manifest not found -->` が出るだけだった。CSR-onlyなので実際にはReactが起動しないinert pageであり、HTTP statusだけではdeploy失敗を検出できない。`public/build` を添えたartifact bundleではasset 200とmanifest versionを確認できた。
- `/build` assetはrepo-local handlerでgzip/encoding別ETag/`Vary`/immutable cacheを付けられる。root escape/symlink escape/non-regular fileは `os.Root` とregular file checkで404へ落とし、gzipはidentityより小さい時だけ使う。HEAD/byte range、immutable asset cache、non-immutable fileのsame-size replacement、symlinked release directoryのpinningもtestで固定した。entry bundleはidentity 359,024 bytes、gzip 109,936 bytesで約69%減り、conditional requestの304とencoding跨ぎのfalse 304回避を実サーバで確認した。これでdirect binary deployment時のasset transfer差はほぼ解消したが、manifest/tag/version resolutionはdisk前提のままなのでsingle binary問題は解けない。upstream評価では、必要な設計が「resolution用FS」「`/build` serving FS」「disk-only hot file分離」「immutable embedでのgzip/ETag/range/immutable cache」へ分解できること、通常の `Router.Assets` では責務を満たせないことを確認した。
- shared propsで匿名userをtyped nil mapに入れた初版は `{}` としてserializeされ、client側でtruthyに見えた。`nil interface` として返す必要がある。小さいが実際に踏んだGo/Inertia境界の罠である。
- classic templateのpending validation messageをReact側へそのまま写すと、comment成功後のreset済みformまで「Body is required」が出ているように見えた。Reactではserver `errors`がある時だけerror textを出し、submit前のbrowser validationへFallback textを混ぜないほうがよい。
- page propsとshared propsが同じkeyを持つとpage側がshared側を置き換える。初版は両方 `urls` で、layoutのlogin/register/localeリンクが `undefined?next=...` になった。layout共通URLは `appUrls` へ分けるのが正しい。
- server-generated URLでもrootは特別だった。frameworkのhome routeはtrailing slashなしのabsolute rootとして生成され、browser-relative conversionでは空pathになる。`href=""` はcurrent documentなので、`routepath` 側で `/` へ正規化する必要がある。URL propsの問題はkey namespaceだけでなく、rootの表現差もある。
- 同じpageに複数formがある場合、hidden `_form` と `<Form errorBag>` をformごとに揃えるとserver validationを局所表示できる。comment create (`comment-create`) とinline edit (`comment-edit-{id}`) で、編集エラーが作成formへ漏れないことを確認した。
- comment editとissue本体editのversion conflictは、Inertia visitではraw 409 error pageではなく、fragmentなしredirect-back + localized field/form errorへ変換するほうがReact UXとして自然だった。classic/non-Inertia callerは従来どおり409を返す。fragmentなしを選ぶのは、fragment付きredirectがInertia protocol上full reload相当になり、open form stateを失うためである。issue editではold inputへstale versionも残し、reload/reopenで最新本文をreviewするまで上書きできないfrictionを残す。
- SSE partial reloadはtextarea draftを保持したままpropsを更新する。そのためhidden version inputをlive propsへ直接結ぶとversionだけ自己修復され、利用者が最新本文をreviewしないまま上書きできる。Edit開始時のversionをReact local stateへpinする必要がある。これはoptimistic concurrencyの意味を保つための重要なUI semanticsである。
- destructive confirmはcomment用の一回限りmarkupではなく `ConfirmDialog` として共有できた。issue/commentでtitle/description/confirm labelだけ差し替え、native `<dialog>` のfocus return、Esc、top layer、backdropを再利用できる。Reactでも手動focus trapは不要である。
- Markdown editor/previewはserver `/preview` を使わず、表示本体と同じ `IssueMarkdown` rendererでlocal previewできる。Write/Preview tab、Ctrl+Enter submit、issue create/comment/inline edit、whitespace validation、SSE partial reload中のdraft保持は実ブラウザで確認した。
- classicのlocalStorage draft contractはReactへ移せた。hidden `draft_key` とserver cleanup cookieを再利用しつつ、version付きedit keyでsnapshotをまたぐ復元を防ぐ。comment createは従来server cleanup対象外だったが、同じcontractへ寄せた。
- Inertia `resetOnSuccess` 後はrequired textareaが空でも `:user-invalid` の赤い見た目だけ残ることがあった。Reactのserver error表示とは別問題で、native `form.reset()` をreset listenerへ挟むと成功後の見た目を消せた。validation error自体は引き続き表示される。
- auth login/registerも既存POST/session auth/safe `next` を再利用できた。GET propsにold inputを含めればvalidation redirect-back後のname復元が保て、passwordはserverから再populateしない既存方針をReactでも保てる。実ブラウザでは誤認証、demo login、register duplicate/short-password validation、一意user登録、locale切替まで通った。auth page自身を指す `next` の再帰ネストはclassic layout由来の既存挙動で、Inertia固有ではない。
- workspaces index/new/deleteも同じく既存POSTを再利用できた。indexのSSEはfragment fetchをやめ、`workspaces` propsのpartial reloadで更新できる。last workspace削除だけはclassicが422 confirmation pageを返す特殊経路なので、Inertia visitではredirect-back + `errors.workspace` へ寄せた。optional fieldのold inputはnilで返ることがあり、Go側で空文字へ正規化しないとReactに `<nil>` が出る。delete confirmationのtrusted HTMLはserver側でargs escapingしてからReactへ渡す必要がある。

軌道修正:

- Phase 1のauth/workspacesを先に完了しなくても、issues vertical sliceへ直接入れる。今回のprototypeではこの順序で問題なかった。auth/workspacesはprotocol検証用ではなく、移行coverageを広げる後続taskとして扱う。その後login/registerを移行したが、やはり既存POSTとshared error propsの再利用だけで小さく収まり、protocol上の新しい難所は出なかった。workspace pagesも同じくcoverage拡大だったが、予想どおり難所はworkspace deleteのerror semanticsとold input/validationまわりに集中した。
- asset配信は「skeletonでは動くはず」ではなく、zatudanではexplicit `/build` routeが必須。deployment設計でもこの前提を明示する。
- React component検証はvitest browser-modeで小さく成立した。Vite Plusがrunner依存の多くを持つため依存追加は小さく、初期2 testsで約2.1秒、visual reference追加後の8 testsでも約2.4秒。`toMatchScreenshot` のfixed fixtureはCSS regressionを小さくcoverでき、dev-only `fixtures.html` はmanualなin-place HMR loop、variant別representative state、delayed endpointによる実Inertia processing lifecycleを提供する。ただしgalleryはcomponent variant indexを持つがapp page fixture indexはなく、props controlもscalarな手動宣言で、action loggingもDOM submitとprogrammatic visitのoutcome相関をdocument-level eventで持つ最小代替に留まる。Inertia page context依存componentにはtestではmodule mock、fixtureではsynthetic shared propsが要る。
- Vite dev serverは `npm run dev:vite` + `APP_DEBUG=true` で使える。inline preambleとHMR websocketのため、dev時だけnonce + `http://localhost:5173`/`ws://localhost:5173` をCSPへ加える必要がある。`public/hot` 検出を条件にすればproduction CSPは変えずに済む。
- CSRF mismatchはInertia visitだけ303 redirect-back + localized flash `status` + `WithInput`へ変換し、non-Inertia callerの403は変えない。ただし現行frameworkは `Sec-Fetch-Site: same-origin` でtoken検証をskipするため、モダンブラウザの通常same-origin POSTではこの経路へほぼ到達しない。実効はfetch-metadata非対応環境や非ブラウザclient向けの防御で、よくあるbrowser session切れの主処置ではない。
- gzip配信はrepo-local `/build` handlerで小さく実装できたが、embedによる単一binary復帰はasset bytesの同梱だけでは実現しない。atomic symlink swap時は `os.Root` が旧releaseへpinされ、長寿命processは新manifestを混在配信しない。server restart前提と整合する一方、旧process drain中は旧releaseを残す必要がある。manifest/tag/version resolutionもdisk前提なので、repo独自adapterを作らず、必要ならframeworkへFS-backed Vite buildとして返す。prototypeのdeploy unitはbinary + `public/build` とする。
- SSE replacementはfragment fetchよりかなり薄く書ける。visible propsの更新announceはSSE eventの意味だけでなくreload前後props差分で判定する必要があったが、hook側の小さい拡張で収まった。event kindから決めたannouncementがあるreloadではsnapshot fallbackを出さず、resync専用のfallbackとして扱う。hidden foreground resyncでもbefore/after snapshot comparatorでnew comment IDだけは `New comment.` へ復元できる一方、comment edit/hideや複合変更はgeneric fallbackに残る。hidden tabそのもののE2Eでもresyncでき、partial reload後に `<details>` open stateとcomment draftが保持された。`<details>` はReactが `open` propを制御しないためDOM stateが残る。multi-tabで同じdraft keyを開く場合のlocalStorage共有だけは設計上の留意点として残る。
- draft restoreはReact localStorageへ置き換えられるが、server cleanup cookieを残すとInertia navigationとfull reloadの両方で破棄を完結できる。完全client化せず、既存server contractを移行期の接着剤として使うほうが小さい。
- middlewareはglobalではなくroute scopedが正しいが、issue/workspace route全体へかけるのも広すぎた。Reactが使うGET pageとPOST mutationへ限定し、fragment/SSE/raw markdown/classic confirmation GETはmiddlewareなしのclassic route groupへ分ける。`ErrorPage` 変換がX-Inertiaの有無に関係なくerror responseへ効くこと、X-Inertia付きGETにはasset version checkが効くことが分かった以上、SSE/fragmentを同じscopeへ入れる理由はない。

## 段階計画

2026-12-11時点のprototypeは、Phase 0とPhase 2の大部分（read/create/edit/delete/status/comment moderation/markdown editor/SSE）を先に実施済みである。以下は当初の段階を残すが、厳密な直列順ではなく、残件の大きさを示す分類として読む。

### Phase 0: Inertia shellだけを入れる

目的はまだ画面を置き換えないこと。

1. skeletonから `package.json`、`vite.config.ts`、`tsconfig*`、`resources/js/app.tsx`、`resources/views/app.html` をzatudanに合わせて導入する。Tailwindを入れるかは別判断。既存CSSを活かすなら最初はTailwindなしでもよい。
2. `resources/js/pages/Error.tsx` と最小 `Layout` を作る。
3. 移行済みroute専用groupへ `inertia.Middleware` を付ける形を作る。`RootID`は既定 `app` のまま。
4. `.gitignore` に `node_modules/`、`public/build/`、`bootstrap/ssr/` を追加し、build artifactをcommitしない。
5. `npm run build` と Go app起動でroot viewが落ちないことを確認する。

### Phase 1: 小さい画面でprotocolを通す

対象は login/register/logout、workspaces index/new/delete 程度。ここで次を確認する。

- shared auth/locale/flash props
- `<Form method="post">` から既存POSTへの到達
- validation errorのredirect backとfield表示
- title/head merge
- Inertia asset version mismatch時のreload

この段階ではまだ「Inertiaの価値」は薄い。protocolと配線の確認に留める。

### Phase 2: issues vertical slice

本丸。対象は issue list/detail/new/edit/delete、comment create/edit/hide/delete、status toggle、label選択、client-side markdown previewまで。`/preview` endpoint連携は移行期間の比較用で、最終形にはしない。

初期scopeから外してよいのは discussionとpull。ただし次をacceptanceに入れる。

- issue listのfilter/tab/paginationがURL共有可能
- new/editのvalidation errorがfieldに出る
- コメント投稿後に新commentへfocusまたはscrollし、announcerが読み上げる
- version conflictが上書きを防ぎ、Inertia UIではinline errorとして理解できる。非Inertia callerでは従来どおり409を返す
- SSE eventで他人のcommentがreloadされる
- markdown previewとdraft restoreが壊れず、previewが表示本体と同じclient rendererを使う
- JS無効環境はInertia modeの対象外であることが明示されている（CSR-only決定）

ここまでで「fragment DOM差し替えよりReact propsのほうが簡単か」を初めて評価できる。

### Phase 3: discussions/labels

discussionはnested thread/reply/answer/moderationがあるため、comment tree DTO設計の難しさを測る。labelsは比較的単純だが、shared/workspace scope、color、kind、archiveのform UIが揃っている。

この段階で `X-Partial` の大半が不要になる見通しを付ける。

### Phase 4: pulls

pullは最後。特に `pullfiles` はdiff parser、line number、side、row anchor、line comment form、open state、markdown preview、review comment hidden inputの組み合わせで、React化の最大コストになる。ここをPhase 2より前にやると、Inertia自体の評価前にUI移植で止まりやすい。

### Phase 5: classic資産の削除判断

全resourceを移行しても、すぐに削除しない。次を比較して判断する。

- classic lineを残す理由: simple classical SSR / Laravel classical SSRとの比較baseline、storybook資産、検証容易性、単一binary運用。no-JS fallbackは今回の実験目的ではない。
- classic lineを消す理由: template/React二重実装、validation props二重化、CSS/JS分岐、test二重化

実験が成功しても、PR #166系のclassic lineを置き換えるか、Inertia lineを別ブランチ/別repoとして維持するかは別判断。現状はこのrepo内で進める前提を置き、`go-spa-sample` のように別repoへ分ける案は比較のための選択肢として残す。

## go-spa-sampleから使えるもの / 使わないもの

使えるもの:

- SSE clientの考え方。hintは内容を持たず、`router.invalidate()` 相当の再取得だけを行う。Inertiaでは `router.reload({ only })` に置き換えられる。
- visibility制御、tabごとの接続抑制、fatal close後のmanual reconnectといった運用知識。
- Markdown component化と escaping/unsafe link方針の調査結果。renderer自体は `@tanstack/markdown` を第一候補とし、go-spaの `react-markdown` 構成は比較対象に留める。
- i18n message table。CSR-onlyでもruntimeはserver解決localeを優先する形に作り直す。
- vitest browser-modeによるcomponent-first検証の経験。

そのまま使わないもの:

- TanStack Routerのloader/action構成。Inertiaではserver handlerがpage propsを返し、client routerはInertiaが持つ。
- `/api/v1` をbrowser frontendの正とする構成。InertiaはJSON API不要という点が利点なので、API client層をbrowser用に再導入しない。
- `useState`禁止などgo-spa固有のReact rule。zatudanへ持ち込むなら別途決定が必要。
- cookie/API token/proxy構成。Inertiaではsame-origin web sessionと既存CSRFをそのまま使う。

比較として、go-spa版は「APIサーバ + client router」へ進む形、Inertia版は「server route/handler/validation/PRGを残したままcomponent化」する形。zatudanのAPI/CLI compatibility層を増やさず、React化だけ試すならInertiaのほうが差分は小さい。ただしfrontend build/runtimeとhtml/template検証資産の喪失は共通して大きい。

## 実験で最初に作るReact component案

`pages/` をresource別にし、component名はframework docsの `Users/Index` 形式に合わせる。

```text
resources/js/pages/
  Auth/Login.tsx
  Auth/Register.tsx
  Workspaces/Index.tsx
  Workspaces/Create.tsx
  Workspaces/Delete.tsx
  Issues/Index.tsx
  Issues/Show.tsx
  Issues/Create.tsx
  Issues/Edit.tsx
  Issues/Delete.tsx
  Error.tsx
```

共通component:

```text
resources/js/components/
  Layout.tsx
  Markdown.tsx          # TanStack Markdown + zatudan extensions
  MarkdownEditor.tsx
  CommentList.tsx
  LabelPicker.tsx
  Pagination.tsx
  Flash.tsx
  ConfirmDialog.tsx
```

hooks:

```text
resources/js/hooks/
  useLocale.ts
  useMessages.ts
  useLiveReload.ts
  useLeaveGuard.ts
```

`useMessages` はmessage tableを直importしてもよいが、locale切替が全page propsを通るよう `usePage` からlocaleを読む。module scopeで `navigator` や `localStorage` を読まない。

## Go側handlerの例（擬似コード）

```go
func IndexInertia(r *lweb.Request) *lweb.Response {
    page, err := listPage(r)
    if err != nil {
        return workspace.Error(err)
    }

    props := issueIndexPage{
        Workspace: workspacePropsFromModel(page.Workspace),
        Issues:    issuePropsFromModels(r, page.Issues),
        Filter:    filterPropsFromInput(page),
        Pager:     pagerPropsFromPager(page.Pager),
        URLs: issueIndexURLs{
            Create:  routepath.MustPath(r, "issues.create", "workspace", page.Workspace.Slug),
            Store:   routepath.MustPath(r, "issues.store", "workspace", page.Workspace.Slug),
            Events:  routepath.MustPath(r, "issues.events", "workspace", page.Workspace.Slug),
            Preview: i18n.StateFrom(r.Context()).PreviewURL,
        },
    }
    return inertia.RenderPage(props)
}
```

実装時は `routepath` helperをhandler内で多用しすぎないよう、mapper関数へ寄せる。`PreviewURL`のようにlocale state依存のURLはlocale middleware整理と一緒に扱う。

## React formの例（擬似コード）

```tsx
<Form action={urls.store} method="post" resetOnSuccess>
  {({ errors, processing }) => (
    <>
      <input type="hidden" name="version" value={issue?.version ?? 0} />
      <label htmlFor="title">{m("issue_title")}</label>
      <input id="title" name="title" defaultValue={issue?.title ?? ""} aria-invalid={!!errors.title} />
      {errors.title && <p data-error>{errors.title}</p>}
      <button disabled={processing}>{m("save")}</button>
    </>
  )}
</Form>
```

`version` はoptimistic concurrency用。inline editではrender時点のlive propsではなく、Editを開いた時点のversionをReact local stateへpinする。SSE partial reloadでserver propsだけ更新されても、未review draftがlatest versionを素通し上書きしないようにするためである。server側のsentinel errorや409 semanticsは既存POSTを再利用する限り変えないが、Inertia visitではinline form errorへ変換するadapterを置ける。draft keyはhidden inputで既存server cleanup cookieに合わせる。Reactだけで成功時刻を確実に識別するより、cookieをInertia navigation後のcleanup triggerとして残すほうが小さいことが分かった。

## 実験後の比較結論（2026-12-11）

acceptance 9の観点で、simple classic SSR / Laravel SSR / Inertia CSR / SPAを比較した。ここでのsimple classic SSRはfrozen comparison corpusとして残る元の手書きMPA、Laravel SSRは現在productionで使う `resources/views` + `X-Partial` + SSEのMPAを指す。

| 観点 | simple classic SSR | Laravel SSR | Inertia CSR | SPA |
| --- | --- | --- | --- | --- |
| rendering / navigation | server HTMLをそのまま表示。CRUDはno-JSで成立する | 同じくserver HTMLを表示しつつ、`X-Partial` fragment・SSE・View Transitions・Speculation Rulesを足す | 初回shell + React hydration、その後はdocument reloadなしのvisit | JSONを読んでclient rendering。操作は最もclient側へ寄る |
| server側の再利用 | handler/storeへ直結するがframework構造は弱い | routes/models/actions/validation/sessionをframework構造で使う | URL、POST action、validation、session、CSRF、SSEを再利用できた。browser専用JSON APIは不要 | browser frontend用API contractを別途育てる必要がある。既存 `/api/v1` はCLI向けfrozen contractなので、そのままbrowser UIの正にすると歪む |
| implementation ownership | templateと少量JSで小さいが、interactive化はすべて自前 | template/fragment/live JSの二重構造は残るが、production構造としては整理済み | Go側props + React pageの二重構造。今回の部分的なissues/auth/workspaceだけでもTS/TSX 1,854行、Go Inertia handler/support 764行、feature test 241行を追加し、package lock約3,000行とVite/TS設定を持つ | UI state、routing、loading/error、auth、API型をclient側へ最も多く持つ。component testは作りやすいが総量は最大 |
| test / verification | curlとGo test、 homemade storybookが強い | Go feature testとhomemade storybookのloopを維持できる | `AssertInertia` / `AssertProp` / `ReloadOnly` は有効。vitest browser-modeのbehavior/visual referenceとdev-only fixture galleryも小さく成立したが、DOM state、focus、draft、SSE中の見た目は実ブラウザ依存で、galleryはcomponent variant indexを持つがapp page fixture indexはなく、props controlもcomponent props型へ結び付かないscalarな手動宣言で、action loggingもdocument-level eventによるDOM submit起点のsuccess/error/interrupted相関は持つが、network error/http exceptionのpublic-contract-safe exact相関やprogrammatic visitのinitiating component attributionまで包括しない | vitest browser-modeのcomponent testは相性がよい。反面server API contractとbrowser behaviorの両方をtestする |
| deployment | embed済みsingle binary | embed済みsingle binary。gzip/ETag付き `/static` | binary + `public/build`。repo-local `/build` handlerでgzip/ETag配信はできたが、manifest/tag/versionがdisk前提で、single binaryへ戻すにはframework upstreamのFS-backed Vite buildが要る | static SPAならembed配信しやすく、同一originならsingle binary化はInertiaより容易。別配備ならCORS/CSRF/Bearer運用が重い |
| JS要件 / fallback | mutationまでno-JSで成立 | mutationまでno-JSで成立し、JSはenhancement | JS必須。asset欠落時は200のinert shellになりうる | JS必須。API error/loading/offlineもclient側で設計する |
| zatudanとの適合 | 思想には合うが、手書きinfrastructureへ戻る理由はない | 現行の正。固定軸と矛盾しない | server-driven Reactとしては成立するが、固定軸とdeployment哲学に反する | 高度なclient UIには強いが、このrepoのbrowser UIには過剰 |

seedデータ上のpayloadも参考になった。local measurementなので速度そのものではなくresponse sizeの比較である。

| response | bytes（非圧縮） |
| --- | ---: |
| Laravel SSR issue list initial HTML | 8,687 |
| Laravel SSR issue detail initial HTML | 13,654 |
| Laravel SSR issue list fragment | 3,204 |
| Inertia issue list initial shell（`data-page`込み、JS assetを除く） | 4,610 |
| Inertia issue detail initial shell（同上） | 5,842 |
| Inertia issue list X-Inertia visit JSON | 3,968 |
| Inertia issue detail X-Inertia visit JSON | 5,094 |
| Inertia issue list `issues` only partial reload | 1,444 |
| Inertia issue list初回に必要なJS assets合計 | 367,102 |
| Inertia issue detail初回に必要なJS assets合計 | 394,430 |

この数字は「Inertiaのほうが常に速い」ことは示さない。initial shellは小さいが、最初の操作までにReact entryとpage chunkを読む必要がある。2回目以降のvisit JSONはclassic full HTMLより小さい一方、classic SSRは既にHTMLを直接描画でき、Speculation RulesとView Transitionsで遷移を滑らかにしている。SSE更新もclassicはhint + fragment GET、Inertiaはhint + partial reloadでrequest数は同じで、今回の例ではpartial reloadのほうが小さいが桁が変わる差ではない。したがってUI応答の優位は「document reloadを避けられる」ことにはあるが、現在のenhanced MPAを置き換えるほど決定的ではなかった。

むしろ実装で効いたのはstate semanticsの違いである。Inertiaでは `<details>` やtextarea draftがpartial reloadをまたいで残る。これは便利だが、version付きinline editではlive propsがhidden versionを更新しないようpinしないとoptimistic concurrencyを壊す。error bag、shared/page propsのkey衝突、old input nil、reset後の `:user-invalid`、fragment付きredirectの409、middleware scopeも個別には小さいが、server-driven formとclient stateの境界を常に意識する必要がある。markdownもcustom extension/componentを足すと代表corpusのparityは取れたが、link destination/image alt/title内entity、underscore emphasis parser-order差、indent/unterminated HTML block edgeなどの小さい差を個別に許容する判断は残る。script/pre/style/textarea/comment/processing instruction/declaration/CDATAの代表caseはdocument transformで揃えたが、inline transform済みASTでblock-level line semanticsを復元するcostが出た。

結論として、**Inertia CSRは技術的には成立するが、現行zatudanのproduction migration先としては採用しない**。理由はReactの表現力不足ではなく、no-JS mutation・single binary・homemade storybook・古典的SSRを固定軸にするこのrepoでは、得られるUI応答差より失う運用・検証・deployment上の単純さが大きいためである。新規にJS必須のReact productをLaravel Go上で作るなら、SPAほどbrowser APIを二重化せずserver validation/PRGを再利用できるInertiaは有力な中間案である。gzip asset自体はrepo-local handlerで小さく補えたが、zatudanへ部分的に採用する場合でも、少なくともFS-backed Vite resolution/serving、visual fixtureを含むReact検証基盤、markdown parity方針が先に必要である。CSRF mismatchのInertia向けredirect-back自体はprototypeへ実装済みだが、modern browserではfetch metadataにより実効範囲が限られる点はupstream設計として把握しておく。

次の場合だけ再評価する価値がある。

- 高度なclient stateを持つ画面（例: collaborative editor、複雑なdrag/drop、offline queue）がproduct要件になる。
- frameworkがFS-backed Vite buildとproduction asset servingを提供し、single binary + gzip配信へ戻せる。
- 今回のfixed visual referenceとvariant付きfixture galleryを超えて、react-docgen/Storybook相当のtoolingでcomponent props型から意味のあるtyped controlを生成でき、app page fixture index・initiating component attributionやpublic-contract-safeなnetwork failure kind相関まで含むaction loggingを持つ検証ができ、homemade storybook喪失を埋められる。

逆にdiscussions/labels/pullsへ移行を広げるだけでは、issues sliceで見えた構造コストは増えるが評価上の新情報は少ない。markdown残差分の縮小、fixed visual reference、variant付きinteractive fixture gallery、delayed POST 303 redirect endpointによるprocessing harness、`/build` asset gzip serving、asset version mismatch recoveryの評価は済んだ。fixture galleryはGo app/DBなしのin-place HMR loopとrepresentative state確認として成立し、component variant indexも持つが、app page fixture indexはなく、props controlもscalarな手動宣言で、component props型からの自動生成はUI metadata不足とcompiler/docgen tooling costにより実装しない判断まで済んだ。action loggingもdocument-level Inertia eventによるoverlap-safeなsuccess/error/interrupted相関とprogrammatic visitのunattributed outcome相関、current-core event ordering依存のnetwork/HTTP failure相関を持つ最小代替である。CSRF mismatchとVite dev/HMRは実装・検証済みで、前者は実効範囲が限られるprotocol例外として文書化した。

## acceptance criteria

2026-12-11のprototype時点では、1〜6はseedデータ上の実ブラウザ確認済み、7は代表testと実ブラウザ検証で確認済み、8〜9は文書化済みである。4はhidden tab自体のE2Eでも詳細comment/list issueのresyncを確認した。2はissue listのfilter/status/sort/label/pagination matrixで、Inertia XHR遷移、Back/Forward、direct reload、label付きpager URLの保持まで確認した。7には `TestInertiaIssuePages` などの代表testに加え、auth/workspace validation、comment error bag、`ReloadOnly` partial reload、middleware scope exclusion、CSRF mismatch redirect-back/localization/non-Inertia 403、`/build` asset gzip/route hardening、React message key coverage、issue list pager URL filter保持のtestを追加済みである。

Inertia実験を「成功した」と言うための最低条件:

1. `ZATUDAN_FRONTEND=inertia` で起動し、issues vertical sliceがseedデータで操作できる。
2. 通常ナビゲーションがfull reloadではなくInertia visitとして進む一方、URLは共有/ reload可能。
3. validation errorが server-side localized messageでfieldに出る。
4. SSE hintでcomments/issue stateが更新される。hidden tabで接続が閉じ、visible復帰でresyncする。
5. markdown本文とpreviewが同じclient rendererで表示され、hard wrap、`#N` linkification、table/task/strike/alert/autolinkについてclassicとの差分がcorpus testで説明できる。
6. no console error、no CSP violation。
7. `go test ./tests/feature` に少なくとも `AssertInertia` / `AssertProp` を使う代表testが入り、`npm run types:check` / `npm run build` が通る。
8. deployment差分が文書化される。CSR-onlyならSSR runtimeは不要なので、`public/` が必要なままか、embed化/upstream変更で単一binaryへ戻せるかを評価する。
9. classic modeとの比較として、実装量・UI応答・test容易性・JS必須化の影響を評価した結論がdecisionsへ書ける。

## 主なリスク

- **no-JSとの矛盾**: CSR-onlyなのでInertia modeではno-JS form fallbackは失われる。これは解消するリスクではなく、今回受け入れるtrade-off。classic lineはfallback productではなく比較baselineとして扱い、残すかどうかはPhase 5で別判断とする。
- **二重実装期間の長さ**: 全resource移行まで classic viewとReact componentを両方維持する必要がある。
- **markdown parity**: `@tanstack/markdown` + custom extension/componentでhard wrap、`#N` linkification、table/task/strike、`www.`/email autolink、raw HTML omission、alert icon/body structureまで代表corpusのsemantic parityは取れた。entity textもnumeric referenceと本文textのfull HTML5 named entityをinline parserで揃えた。残るのはindent/unterminated HTML block edge、attribute内entity decoding、underscore emphasis parser-order差なので、production移行判断ではこれらを許容するかupstream/custom parserでさらに埋めるかを決める必要がある。indent edgeはASTへleading indent/source positionを残すかparser本体がCommonMark block semanticsを持たない限りapp側複製になると評価した。dangerous imageの空`src`はCSR-only rendererのref callbackで保持する実装にしたが、SSRを将来導入するならinitial HTMLへ出ない点を再評価する必要がある。autolinkはgoldmark scanner形状を写すcustom inline parserで代表edgeを埋められたが、upstreamに細かいhookがないためapp側へ小さいparser複製を置くcostが出た。underscore emphasis差はdelimiter contextを失うparser-order問題なので、repo-local extensionではなくupstream parser拡張かforkが必要である。
- **draft/state消失**: issue詳細ではpartial reloadをまたぐtextarea draftと `<details>` open state保持を確認した。ただしlocalStorage draftはbrowser内で共有されるため、multi-tab editingでは別tabの投稿成功が同じkeyの保存draftを消す。開いているeditorのin-memory stateは残るが、今後の複雑なformではstate保持を個別確認する必要がある。
- **asset deployment**: CSR-onlyでも `public/build` が必要なら、現在の単一binary配布哲学と衝突する。gzip/ETag配信はrepo-local handlerで補えたが、manifest/tag/version resolutionを含むsingle binary復帰は未実装である。upstream評価で必要なAPI境界は明確化したが、framework側にFS-backed Vite resolution/servingはまだない。SSR serverは今回の要件ではない。
- **storybook喪失**: homemade storybookの高速loopをそのまま使えない。fixed visual referenceとdev-only interactive fixture galleryでrepresentative stateとprocessing lifecycleまで一部は埋められたが、app page fixture indexはなく、props controlもscalarな手動宣言で、component props型からの自動生成はcustom extractorではなくreact-docgen/Storybook相当のtooling境界と評価した。action loggingはdocument-level eventでoverlapping success/errorとnon-async interruptionまで追うが、network error/http exceptionはcurrent-core event ordering依存のdev-only heuristicでしか相関できず、programmatic visitのinitiating component attributionはできない。
- **i18n/message選択の手動二重化**: 現在のprototypeはGo struct catalogを単一sourceとし、locale解決済みの必要keyだけを `messages` / `pageMessages` としてReactへ送る。TS catalog全体は持たないためgo-spa型のcatalog乖離は避けられる一方、pageごとの必要key列挙がGo/React間で手動二重化になる。実際に `IssuesFilterAria` が漏れ、React fallbackによりaria-labelへraw keyが出た。coverage testはliteral/ternary keyと既知のdynamic Tab keyに加え、静的なlocal import/exportを辿って子componentのkeyも見る近似監査へ強化済みだが、dynamic import、TS path alias、任意template key、catalog ownershipまでは追えない。長期的には型付き生成またはコンパイル時解決が必要である。

## 推奨する最初の合意事項

実装を始める前に、次だけ決めておくと途中の分岐が少ない。

1. ~~実験では **JS必須を許容する** か、それとも **no-JS mutation維持を必須** にするか~~ → **CSR-only（JS必須）と決定**。
2. ~~Inertia実験はこのrepo内のmode切替で行うか、別repo/branchで大きく書き換えるか~~ → 現状は **このrepoで進める** 方針。`go-spa-sample` のように別repoへ分ける案は比較選択肢として残す。
3. ~~markdownは初期 **server-rendered HTML props** でよいか~~ → **client-side renderingを正にする**。Strangler Fig的な移行期間だけGo側renderを併用し得るが、二重実装を長期化させない。
4. `public/build` を持つ配備を許容し、単一binary復帰は後続課題にするか。
5. 最初のvertical sliceを issues core まで含めるか。

現在の推奨は、1はCSR-only決定済み、2はこのrepoで進める、3はTanStack Markdown中心のclient-side rendering、4は許容、5はissues coreまで含める、である。classic lineはno-JS fallbackとしてではなく、simple classical SSR / Laravel classical SSR / simple SPAと比較するためのbaselineとして扱う。
