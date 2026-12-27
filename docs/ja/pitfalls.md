# 落とし穴・ハマりどころ（Pitfalls）

このドキュメントは実装中に遭遇した（あるいは事前に把握した）落とし穴を記録する。

## 環境・作業開始時

- **`prompts.md` はリポジトリルートではなく `docs/ja/prompts.md` にあった**。タスク仕様書の場所は先に `find` で確認する。
- **Go 1.27 の確認**: 要求は Go 1.27+。環境は go1.27.3 で問題なし。`http.ServeMux` のメソッド付きパターン（Go 1.22+）と `http.NewCrossOriginProtection`（Go 1.25+）が使える。

## minigo / storybook

- **minigo runtimeはGo type aliasを同一型として扱えないことがある**: `internal/store` の `type Label = legacycontract.Label` 経由で作ったsliceを `legacycontract` owner側fieldへ入れると、Go本体はcompileできてもstorybook interpreterでは `cannot use []store.Label as []Label` になる（2026-12-09、PR #166 base `74ab361` で再現）。classic storybookのalias大量書き換えはreal Goでは意味を持たないため、局所workaroundではなくminigo側のalias handlingかcontract owner移行完了後に再評価する。


- **`:memory:` DB は `database/sql` のコネクションプールで壊れる**: `sql.Open("sqlite", ":memory:")` では接続ごとに別の空DBが作られるため、スキーマ初期化した接続とクエリの接続が別物になり `no such table` になる。対策: memory DSN を `file:<name>?mode=memory&cache=shared` にする、または `db.SetMaxOpenConns(1)`（`SetMaxIdleConns` も併用してアイドル時にDBが破棄されないようにする）。store 側で検出して処理する方針。
- **外部キーは PRAGMA 必須**: SQLite はデフォルトで FK 無効。`PRAGMA foreign_keys = ON` を接続ごとに有効化しないと `ON DELETE CASCADE` が効かない。DSN の `_pragma` オプション（modernc.org/sqlite は `_pragma=foreign_keys(1)` 等が使える）か、接続後に PRAGMA を発行する。単に `db.Exec("PRAGMA foreign_keys=ON")` だけだとプール内の他接続に効かない点に注意 → DSN 指定が確実。
- **`schemaDDL` への追加だけでは既存 DB に届かない**: `migrate` は未適用の version だけを実行する。新しいテーブル・カラム・index を既存 DB にも届けるには、`schemaDDL` を更新するだけでなく、対応する `migrateVN` にも同じ DDL 適用を書く。
- **Laravel Go の `session.CreateTable` migration helperはconfig依存**: app contextなしで `db.Migrator` を実行すると `Session.Table` が読めず既定の `sessions` を作る。zatudanのように `laravel_sessions` へ固定している場合はmigrationでtable名を明示しないと、app constructor経由とoperational migration経由でDDLが変わる（2026-12-09、`bootstrap.PrepareDatabase` 導入時に `table "sessions" already exists` で発覚）。
- **`AUTOINCREMENT` を付けないと id が再利用される**: 通常の `INTEGER PRIMARY KEY` は最大id削除後に再利用されうる。Issue番号の再利用禁止要件のため `AUTOINCREMENT` 必須。
- **`CreateComment` の FK 違反検知**: 存在しない issue へのコメント挿入は FK エラーになるが、ドライバのエラー型判定に依存するより先に `SELECT 1` で存在確認して `ErrNotFound` を返すほうが素直。
- **N+1 回避**: 一覧で各 issue のラベルを取る際、1 issue 1 クエリにしない。issue_id 単位のグループ化クエリ1本でまとめて取得する。

## net/http・Web

- **CSRF は標準 `http.NewCrossOriginProtection()` で**: Go 1.25+。Sec-Fetch-Site/Origin ヘッダベースのため、テストでは `Sec-Fetch-Site: cross-site` を付けたPOSTが403になることを確認すればよい。トークン方式を自前実装する必要はない（ローカルデモの範囲では）。
- **HTMLフォームは GET/POST しか出せない**: PUT/PATCH/DELETE は使わず、更新・削除・状態切替はすべて POST + PRG（303）に寄せる。
- **削除確認ページ**: `GET /issues/{id}/delete` は確認画面の表示のみ。GET で削除しない。
- **非数値の `{id}`**: `strconv.ParseInt` 失敗は 400 ではなく 404 寄りで扱う（仕様: 存在しない Issue は 404）。
- **ページングの total**: `LIMIT/OFFSET` の結果とは別に同じ WHERE で `COUNT(*)` を取らないと総ページ数が出せない。
- **`html/template` は自動エスケープされるが油断しない**: `<script>` を含むタイトルが `&lt;script&gt;` で出力されることをテストで担保する。
- **本文の改行**: プレーンテキストをそのまま出すと改行が潰れる。`white-space: pre-wrap` をCSSで指定する。

## 並行作業（サブエージェント分割）

- **契約未固定だと並行実装が破綻する**: web層がstore実装を待つと逐次になる。先にstore APIの型・シグネチャ・意味論をスケルトンとしてコミットし、web側は consumer-side interface + fake でテストする構成にした。
- **worktree はリポジトリ内 `.worktrees/` に置く**: サンドボックスの権限範囲をまたがないため。`.gitignore` への追加を忘れないこと。

## Markdown（goldmark）

- **v1 と v2 で API が別物**: v1 は `goldmark.New(WithExtensions(...)).Convert()` の facade、v2 は `parser.New(parser.WithExtensions(...))` と `html.New(html.WithExtensions(...))` を個別に組み、`p.Parse(src)` → `r.Render(&buf, src, doc)` と手動で繋ぐ。拡張も `extension.NewGFMParser()` / `NewGFMHTMLRenderer()` のように parser 側・renderer 側に分離している。サードパーティ拡張を選ぶときは対応メジャーを確認すること（`yuin/goldmark-alert` は v2 専用、`zmtcreative/gm-alert-callouts` は v1 用）。
- **生 HTML は「エスケープ表示」ではなく「コメントに置換」される**: `html.WithUnsafe` なしのデフォルトでは `<script>` などの生 HTML が出力上 `<!-- raw HTML omitted -->` になる。ユーザーが `<details>` などを書いても表示されず消える — 「見えない」挙動なのでテストでは「生タグが出ない」ことだけを assert する。`<b>` のようなインライン HTML でもタグだけが omitted コメントになり中身のテキストは残る。
- **危険スキームは goldmark が潰す**: `[x](javascript:...)` → `href=""`、`![i](javascript:...)` → `src=""`。`data:` も同様。別 sanitizer は不要だった（v1.8.7 と v2.1.15 で実測確認）。
- **`template.HTML` を返す箇所は最小化**: `renderMarkdown` だけが HTML を生成し、テンプレート側は `{{markdown .Body}}` と書くだけ。フォーム再表示用の生テキスト（`CommentDraft`・`Input.Body`）は markdown を通さないこと — 二重変換・エスケープ崩れのもと。
- **`pre-wrap` を外し忘れると段落間が二重に空く**: markdown 出力は `<p>` 等のブロック要素なので、旧来の `white-space: pre-wrap` を残すと `<!-- raw HTML omitted -->` コメント由来の空行含め見た目が崩れる。`.markdown-body` にスタイルを集約した。
- **goldmark-alert の SVG アイコンは `fill` 未指定**: `GithubAlertIcons` の SVG に fill 属性がないため `fill: currentColor` を CSS で与えないとアイコンだけ黒になる。タイトル文字色と揃えるのが GitHub 流。

## 実際にハマったところ

- **`go mod tidy` は未使用依存を落とす**: スケルトン時点で `go get modernc.org/sqlite` しても、スタブが import していないため `tidy` で require から消える。実装マージ後に再度 `go mod tidy` すれば戻るので実害はないが、「依存をピン留めしたつもり」にならないよう注意。
- **`exec` の `&` + `kill %1` は呼び出しをまたぐと効かない**: バックグラウンド起動したサーバーを別コマンド呼び出しで `kill %1` しようとしてもジョブ参照が切れ、プロセスが残ってポートバインド失敗（`bind: address already in use`）になった。対策: `pkill -f <pattern>` や `lsof -ti:<port> | xargs kill` で確実に殺す。
- **検証結果の見誤り**: 上記の残存プロセスが応答し続けたため「再起動後の永続化確認」のつもりが旧プロセスへのリクエストになっていた。再起動検証では必ず `pgrep`/`lsof` で旧プロセスの死を確認してから結果を信用する。
- **`mux.HandleFunc("/", h)` は全メソッドの405を飲み込む**: Go 1.22+ mux で、メソッド無指定の `"/"` キャッチオールを登録すると PUT/DELETE 等の「パスは存在するがメソッドが違う」リクエストまで catch-all に流れ、自動405（`Allow` ヘッダ付き）が出なくなる。styled 404 を返したい場合は `GET /` と `POST /` を別々に登録し、メソッド不一致は mux の 405 に任せるのが正解。実装時は「404 で返っても安全」に見えるが仕様（不正メソッドは405）を崩すので要注意。
- **`UPDATE ... SET col=CASE WHEN...` の句順**: `SetIssueStatus` で `status=?` を先に書くと、SQLite は代入前の値で CASE を評価するが、DB/文法依存の心配を避けるため `updated_at=CASE WHEN status != ?` を `status` 代入より先に置く書き方にした（防御的記述）。
- **`git add -A` は無関係な大きなファイルを拾う**: 作業ディレクトリに残っていた 129MB の `playwright-cli` バイナリを誤ってコミットしかけた（amend で除去）。`.gitignore` されていない実行バイナリ・スクラッチはコミット前に `git status` で目視確認する。
- **HTML5 `required` はサーバー側バリデーションを無効化する**: 「バリデーションはサーバー側で」という要件のフォームに素の `required` を付けると、ブラウザが送信自体をブロックしてネイティブバブルを出し、設計した 422+インラインエラーの UI に到達しない。curl/httptest では絶対に見えないバグ — **実ブラウザでの手動・自動検証が必須**。対策は `<form novalidate>`（`required` 属性は aria 的な意味として残してよい）。
- **`go run` を pkill しても子プロセスが残る**: `go run ./cmd/zatudan` は親が go toolchain、実際にポートを握るのは `go-build/.../exe/` 配下の子バイナリ。`pkill -f 'go run'` は親しか殺さず、旧バージョンのサーバーが応答し続ける。`lsof -ti:<port>` で実際の PID を殺すのが確実（二度目の遭遇）。実ブラウザ検証では `tools/dev-server.sh` を使い、一時 binary を直接起動して記録した PID だけを止める。
- **embed.FS の変更はプロセス再起動が必要**: テンプレート/CSS を embed しているため、`go run` 中に HTML を直しても反映されない。ブラウザ検証では「今動いているバイナリが最新か」をまず確認する（今回は旧サーバーが `required` 付きテンプレートを返し続けていた）。
- **`html/template` は `+` を `&#43;` にエスケープする**: UTF-7 XSS 対策のため。`"10,000+ records"` のような文字列はレンダリング後に verbatim で現れない — テストでタイトル文字列をそのまま assert すると落ちる。テストではエスケープされない部分文字列で assert する。
- **`var()` を含む CSS 宣言は「後勝ちフォールバック」にならない**: `color: #000; color: contrast-color(var(--bg));` と書いても、`var()` を含む宣言は parse 時には常に有効扱いされ、未対応関数だと計算値時点で無効（IACVT）→ `unset`（`color` なら親から継承）になり、前の `#000` には戻らない。新しい色関数を custom property と組み合わせるときは `@supports (color: contrast-color(red))` のように宣言ごと囲う。
- **出荷済みの Blink 機能は `--disable-blink-features` で無効化できない**: Invoker Commands / `sibling-index()` 非対応ブラウザを Chromium で再現しようとフラグを渡しても、ランタイムフラグが既に削除されていて効かない（Chrome 156）。CSS の `@supports` 分岐を確かめるなら、Playwright の `page.route` で `app.css` を差し替え、条件の関数名を未知の名前に書き換えるほうが確実。
- **form 内の `<button commandfor>` は `type="button"` を明示する**: form owner があると `type="submit"` は command より送信が優先され、`type` 省略は Chrome 156 では送信も command もしない（コンソールに "Buttons associated with forms that include command or commandfor attributes are ambiguous, and require a type=button attribute. No action will be taken."）。「非対応ブラウザでは submit、対応ブラウザでは command」という type 省略の二刀流は成立しない。
- **Playwright の `selectOption` では `:user-invalid` が立たない**: `fill` で空にしたテキスト欄は `:user-invalid` になるが、`<select>` に `selectOption` で値を入れ直しても Chromium 156 ではマッチしなかった（ユーザー操作扱いにならない）。select の検証表示を確かめるときは `focus` → `ArrowDown`/`ArrowUp` → `Tab` のキーボード操作で行う。
- **フォーム送信直後のスクリーンショットは view transition の途中を撮る**: POST→422 のページ表示にもクロスフェード（0.18s）がかかるため、`waitForLoadState()` 直後だと新旧ページが重なった画像になる。数百 ms 待ってから撮る。
- **fullPage screenshot は撮影前に scroll position を reset する**: サーバーエラー form の `autofocus` はページロード時に下へスクロールし、sticky/fixed 要素が fullPage 画像の中間へ写り込んで巨大な偽差分になる。`document.fonts.ready` 後に `scrollTo(0, 0)` してから撮る。
- **`page.goto` では cross-document view transition が発火しない**: `pagereveal` の `e.viewTransition` で検証する場合、Playwright の `page.goto` 遷移では viewTransition が falsy のまま（pagereveal 自体は来る）。リンクの `page.click` 遷移では true になる。「発火しない = 壊れている」と読み違えないこと（CSP 導入時に一回誤診しかけた）。
- **CSP 導入後のブラウザ検証は「意図したブロック」と「壊れ」を分けて読む**: `script-src 'none'` でも Playwright の `page.evaluate` は動く（CDP/隔離ワールド経由）が、eval で注入した `<style>`/`<img>` のリソース処理はページの CSP に従う。注入物がブロックされること自体が CSP 有効の証拠になる — コンソールの違反ログは必ずしもバグではない。

- **`<fieldset>` は既定で `min-inline-size: min-content`**: 中身（例: `white-space: nowrap` のラベルバッジ）が長いと fieldset が親より広がり、ページ全体が横スクロールする。ellipsis で切り詰めたい要素を fieldset に入れるときは fieldset に `min-inline-size: 0` を付ける（`.label-picker`）。
- **`.field > label { display: block }` が `.label-option` に勝つ**: ラベル選択の `<label class="label-option">` は `.field` 直下なので、`.label-option { display: … }` は詳細度で負ける。`.label-picker > .label-option` のように詳細度を上げる。flex にした checkbox は縮むので `flex: none` も要る。
- **ブラウザの既定文字サイズを変えた確認は CDP の `Page.setFontSizes` で**: Playwright にはブラウザの「文字サイズ」設定を変えるオプションが無く、ページズーム（`deviceScaleFactor`）では rem/px の差が出ない。`context.newCDPSession(page)` で `Page.setFontSizes({ fontSizes: { standard: 24 } })` を送ってから遷移すると、rem は追従し px は追従しないことを確認できる。`<meta name="text-scale">` 自体の OS 連動は VM では再現できないので、この rem 連動で代理確認する。

- **`content-visibility: auto` のスキップ判定は要素自身ではなく子で見る**: `el.checkVisibility({ contentVisibilityAuto: true })` は、`content-visibility: auto` を持つ要素自身に対しては（中身がスキップ中でも）`true` を返す。スキップされるのは中身なので、子要素（`.comment-body`）に対して呼ぶ。
- **スキップ中の中身は CDP の AX ツリーに出ない / Playwright の `ariaSnapshot` は DOM ベース**: `Accessibility.getFullAXTree` ではスキップ中の要素は子なし、中身は `ignored`（`notRendered`）。一方 `locator.ariaSnapshot()` は DOM から組み立てるのでスキップ中でも全文が出て、ブラウザの AX ツリーの確認にはならない。`Accessibility.getPartialAXTree` は `fetchRelatives: false` だと子を返さないので、子の有無を見るなら `true` にする。
- **`content-visibility` の効果測定は CDP `Performance.getMetrics` の `LayoutDuration` / `RecalcStyleDuration`**: `Emulation.setCPUThrottlingRate` で 4x にし、`page.route` で `app.css` のルールを外した版と比べる。件数による損益分岐はスレッドの HTML を `page.route` で切り詰めると DB を作り直さずに測れる。
- **inline の `<script type="speculationrules">` は `script-src` の対象**: 「実行されない JSON だから CSP の外」という予想に反し、Chromium 156 は inline speculation rules を `script-src 'none'` でブロックする（"Applying inline speculation rules violates ... 'script-src 'none''"）。`Speculation-Rules: "<url>"` レスポンスヘッダー + 外部 JSON ruleset にすると `<script>` 要素自体が要らず共存できる。ヘッダー値は引用符付き sf-string が必須（無引用だと "Cannot parse" 警告）、外部 ruleset は `Content-Type: application/speculationrules+json` が必須（`application/json` では無視される）。
- **Chrome は CSP `prefetch-src` を未実装**: 指定しても "Unrecognized Content-Security-Policy directive" と警告されるだけ。投機 fetch を CSP で絞る術は現状無いので、speculation rules の `where.selector_matches` で対象リンクを絞るのが実質の防御線になる。
- **投機的読み込みは Playwright の `requests` / Network ドメインに出ない**: ブラウザプロセス発のフェッチなのでページ側からは観測不能。サーバー側で `Sec-Purpose: prefetch` / `Sec-Speculation-Tags` ヘッダーを見るのが確実（このアプリはリクエストログが無いので標準ライブラリのロギングプロキシを `:8081` に立てて観測した）。hover による `moderate` eagerness の発火は Playwright の `hover`（CDP 入力）で起きる。

- **`Document.parseHTML` は既定 Sanitizer を通す**: `Document.parseHTML(html)` で作った DOM は `class`/`id`（と `data-*` 系）が削られる（Chromium 156 実測 — `<li class="card comment" id="x">` が `<li>` になる）。同一オリジンのサーバー fragment なら `<template>` innerHTML でパースするのが正解（属性を保持し `<script>` も不活性のまま）。「safe parser だから使おう」とすると静かに属性が消えるので注意。
- **fetch の body に `FormData` をそのまま渡すと multipart になる**: 通常フォーム送信は `application/x-www-form-urlencoded` なので、JS 側だけ multipart だとサーバー側が「もう1つのパーサ経路」を持つことになる。`new URLSearchParams(new FormData(form))` で urlencoded に揃える。
- **「multipart の `ParseMultipartForm` が空を返す」は minigo のバグではなく標準 net/http 挙動だった**: `parseForm` が `r.ParseForm()` を無条件に呼ぶと `r.Form` が非 nil になり、`PostFormValue` が `ParseMultipartForm` を起動しないため multipart のフィールドが全て `""` になる — **コンパイル済みバイナリでも同じ**。対策は `parseForm` で Content-Type を見て multipart なら `r.ParseMultipartForm` を呼ぶこと（bugs.md #7、minigo#1084 の調査で判明）。
- **SQLite で FK CASCADE 付きの親テーブルを `DROP TABLE` すると子が全滅する**: `DROP TABLE` は暗黙 `DELETE` を発行し、子テーブルの `REFERENCES ... ON DELETE CASCADE` が発火する（migration 内でも同じ）。テーブル再構築（`_new` → `DROP` → `RENAME`）で親を作り直すときは `PRAGMA foreign_keys=OFF` を効かせる必要があるが、この PRAGMA はトランザクション内では no-op。接続専有 (`db.Conn`) → conn 上で OFF → `conn.BeginTx` → `pragma_foreign_key_check` で検証 → ON が正攻法（`internal/store/migrateWithFKOff` 参照、version 単位で `rebuildNeedsFKOff` に登録）。
- **context キーに `contextKey int` + iota を使ってはいけない**: iota はファイルではなく const ブロック単位で 0 始まりなので、別ファイルに `const x contextKey = iota` を足すと既存キーと同値に衝突し、片方の Set がもう片方の Get を上書きする。context のキーは (type, value) で比較されるため、**キーごとに `type fooContextKey struct{}` と専用型を切って `fooContextKey{}` で参照**すれば衝突が構造的に起きない。数値や文字列を共有型で回す方式（iota 連番、`contextKey("foo")` 等）はすべてこの罠を抱える（i18n プロトタイプで `userContextKey` と `localeContextKey` が衝突して発覚、2026-11-20）。
- **テンプレートの関数値は引数位置では呼ばれない**: `{{if eq lang "en"}}` は func 値と文字列の比較になり常に不等。`{{if eq (lang) "en"}}` と括弧で 1 度評価する（同上）。
- **playwright-cli の出力解釈は verify-ui skill を正にする**: `run-code` が browser を自動起動しない点、strict mode violation、beforeunload modal、意図した validation 422、console の遷移ごとのクリア、`requests --static`、transient UI evidence の採り方は、実アプリ検証で毎回必要な運用知識なので `.agents/skills/verify-ui/SKILL.md` に集約する。ここへ同じ内容を複写しない。
- **storybook 長時間稼働後の renderer crash は先に空きメモリを疑う**: `cmd/storybook` は visual-diff を繰り返すと RSS の high-water が大きくなり、32GB VM で available memory がほぼ無くなって Playwright 側 page crash に見えることがある。browser 自体を疑う前に storybook を再起動してメモリを戻す。
- **POSIX sh の function 内変数は既定で global**: 呼び出し側と同じ `fail` のような名前を使うと、function が呼び出し側の集計値を上書きする。`local` は POSIX ではないので、集計用と function 内用で名前を分ける。
- **ファイル削除を含む未 commit 変更では `git ls-files` が削除済み path も返す**: このリポジトリの gofmt 確認コマンド `git ls-files '*.go' | xargs gofmt -l` は、削除した Go file を stage する前だと `lstat ... no such file or directory` で失敗する。削除を含む cleanup では先に stage するか、存在する file だけへ絞ってから結果を判断する。
- **`||` や `if` 経由で呼んだ function 内では `set -e` が効かない**: 失敗集計のために `compare_mode || failed=1` とすると、その内部の `false` 相当のコマンドでも shell が止まらず後続へ進む。expected failure は戻り値ではなく変数へ記録し、function は通常コマンドとして呼ぶ。

- **Laravel Go の production mode は `APP_URL` host pinning をする**: そのまま `config.Production` にすると、self-hosted server の実 bind address や `httptest` の random port を untrusted host として 400 にする。legacy app と同じく operator 指定 address を受ける構成では、host pinning を無効化する local/testing mode を選び、debug error page だけは無効にする。
- **Laravel fallback へそのまま web middleware group を通すと legacy と cookie/session/CSRF が二重化する**: `route.Handle("/{fallback...}", legacy).Without(middleware.EncryptCookies{}, middleware.StartSession{}, middleware.ValidateCSRFToken{})` のように legacy wildcard route だけ外さないと、静的ファイルにも Laravel session cookie が付き、legacy POST が framework の CSRF 前提に巻き込まれる。
- **Laravel web group の stateless GET redirect でも session/XSRF cookie が出る**: handler が session を読み書きしなくても `StartSession` 経由で `zatudan_laravel_session` と `XSRF-TOKEN` が Set-Cookie されうる。home/locale のような stateless endpoint は route ごとに `Without(middleware.StartSession{}, middleware.ValidateCSRFToken{})` を付けないと legacy parity を崩す。
- **Laravel Go の zero-value `HandleCORS` は `/api/*` を全 origin に開く**: global middleware は fallback route の `.Without` では外せない。既存 API が CORS を持たないアプリへ front controller を被せるときは `m.Global.Remove(middleware.HandleCORS{})` しないと、preflight と `Access-Control-Allow-Origin` の semantics が変わる。`SpoofMethods` も `_method` という入力名を持つ legacy POST の意味を変える。
- **`route.Fallback(web.WrapHandler(legacy))` は standard handler として扱われない**: Laravel routing は route handler実行前に `ParseInput()` するため、legacy API への malformed JSON が legacy の JSON error ではなく Laravel HTML 400 になる。standard `http.Handler` を残すには `route.Handle("/{fallback...}", legacy)` を使う。さらに kernel は trailing slashを削るので、legacy mux の trailing-slash 404 semantics が必要なら outer wrapper で分岐する。
- **Laravel `Options.ViewFuncs` は startup 時に空 context で呼ばれる**: request dependent な値を map 構築時に capture すると常に startup の値になる。返した function の中で `ctx.Value` を読む dynamic function にする。
- **Laravel `EncryptCookies` は app が付けた custom cookie も暗号化する**: legacy と共有する `session` / `lang` のような plaintext contract を持つ cookie は `middleware.EncryptCookies{Except: ...}` へ置き換えて除外しないと、もう片方の renderer が読めない cookie になる。
- **Laravel response cookie writer は値を URL encode する**: plaintext が必要な cookie に `url.QueryEscape` 済みの値を入れると二重 encode になる。legacy 互換 cookie を移すときは raw value を入れ、browser/JS 側が最後に decode する contract を確認する。
- **Laravel `session.CreateTable` は app-scoped contextの `cfg.Session.Table` を読む**: plain `context.Background` で呼ぶと default `sessions` を作る。zatudanのように legacy `sessions` tableと共存するアプリでは、migration実行ctxを `app.Context` 由来にしないと table名を間違える。
- **Laravel migrationは server startupで自動実行されない**: `store.Open` の自動migrationを operational contractにしているアプリでは、bootstrap構築後に明示的に `db.Migrator` を走らせるか、initコマンドとserver startupの両方で同じ migration pathを通す必要がある。
- **Laravel `StartSession` v0.2.0/v0.3.0 は SSE GET も previous URL へ記録する**: EventSource は `X-Requested-With` を付けないため detail `/events` が「最後に開いたページ」になる。Referer を欠いた form POST が framework の redirect-back fallback を使うと SSE stream へ戻りうるので、detail 内 form の validation は explicit な detail URL + `WithErrors(...).WithInput()` へ寄せる。
（随時追記）

## Laravel storybook / SSE

- `go.laravel.com` を minigo source interpretation に任せると、起動時の terminal detection 経由で `x/sys` の `syscall.Signal` 初期化に到達して story render が落ちる。framework 境界は compiled host として bind し、story 側は薄い print/replay だけにする。
- Laravel `web.Event` v0.2.0/v0.3.0 には `retry:` field がない。legacy SSE の先頭 `retry: 3000` は写経できないので、browser default（3秒）に依存する差分として明示する。
- このリポジトリには root `go.mod` のほかに `cmd/storybook/go.mod` がある。root 側で `go.laravel.com` を upgrade しても nested module の indirect version は自動で追随せず、`cd cmd/storybook && go test` が `go mod tidy` を要求する。framework upgrade 時は nested module でも `go mod tidy` / `make test-storybook` を確認する。
- concrete pointer を interface 引数へ直接渡すと nil pointer でも non-nil interface になる。repo optional な dependency を interface injection へ変えるときは、production 側で `if repo != nil` のときだけ interface 変数へ代入しないと「repo なし」判定が静かに反転する。
- Laravel view の `{{define}}` block は別 view へ漏れない。`issues.show` 内の `comment_actions` を `pulls.show` から `{{template "comment_actions"}}` で呼んでも compile closure に入らず実行時に missing template になる。共有したい block は `resources/views/shared/comment_actions.html` のような独立 view file に置き、`{{template "shared.comment_actions" ...}}` と file/view 名で参照する。
- Laravel Go v0.3.0 の custom `Errors.Render` は validation `InputError` の redirect-back handling より先に呼ばれる。何でも styled error view にすると必須フォームまで 422 page になるため、`InputError` は必ず nil を返して framework default へ戻す。
- Laravel Go v0.3.0 で custom `Errors.Render` が response を返すと、default rendererが行う `web.Error.Header` の copy を通らない。CSRF mismatch の `X-CSRF-Error` などを落とさないよう、custom render response へ明示的に引き継ぐ。
- Laravel Go model の `time.Time` column は SQLite では text datetime を期待し、Unix seconds INTEGER は scan error になる。SQLite の型宣言が INTEGER でも `model.Create` は text datetime を書き込むため、未変換 DB に一部だけ model create すると integer/text mixed data になる。
- modernc.org/sqlite は列宣言が `DATETIME` だと stored text を `time.Time` として返す。`sql.NullString` に scan すると `2006-01-02T15:04:05Z` 風の文字列化になり、Laravel/SQLite へ書く `2006-01-02 15:04:05` 形式との文字列比較を壊す。datetime column を読む側は `time.Time`/string/[]byte を受ける専用 scannerで `time.Time` へ正規化する。
- Laravel view の `selected` / `checked` は flashed old input を現在値より優先する。select の初期値 fallback を「model input が空なら selected」で併用すると、redirect-back 後は old input の option と fallback option の両方に `selected` が付き、document order によって別値が送られる。fallback は old input が無い初期表示だけに限定する。
- Laravel Go の `TrimStrings` は query/body input の文字列を一律 trim する。git path のような byte-exact な machine value を hidden field で受ける場合は `TrimStrings{Except: []string{"path"}}` のように field 単位で除外しないと、前後空白を含む正当なファイル名が別物へ変わる。
- HTML id 用に path の記号を全部 `-` へ潰す sanitize は injective ではない。`docs-api.md` と `docs/api.md` が同じ id になるので、escape 自体も encoded byte へ逃がす可逆な encoding（非英数字を `-xx` hex）か十分な collision resistance を持つ表現にする。

## Laravel Options/config

- **prebuilt `laravel.Options.Config`を渡すと `laraveltest.Env` のoverrideが効かない**: upstream test harnessはConfig nilのときだけ自分でenvを読み `Configure` hookへ渡す。zatudan固有のsession/app設定は `config.Default()` を先にmutateせず `Configure func(cfg, env)` 側へ寄せる。`APP_ENV` を固定値で上書きするとtesting overrideも消えるため、未指定時だけdefaultを変える（2026-12-09）。

## Laravel auth/password

- **bcryptの72バイト制限は文字数ではない**: Laravel validationの `rule.Max(72)` は Unicode character数を数えるため、multi-byte passwordは72文字未満でも72バイトを超えて `hash.Make` が失敗する。password fieldには `hash.Password` 相当の byte-length ruleを使う。既存の長い Argon2id passwordはbcryptへ移せないので、login-time migrationでは変換をskipしてlegacy hashを残す必要がある。

- **`auth.Session` は `StartSession` なし routeで使えない**: web groupへappendすると、stateless redirect/preview/compatibility/fallbackのように `StartSession` を外したrouteでも middleware type一致で個別に `Without` しない限り errorになる。bridge middlewareも auth guard前提なので、両方をexcludeする。generic typeは `auth.Session[models.User]{}` の concrete typeで一致する。

- **`auth.Login` へ渡す model は password column込みで読む**: Laravel sessionは password hashのfingerprintを持つ。store.Userなどから `Password` を持たない modelを手組みしてloginすると、次requestでDBから読んだ hashとfingerprintが一致せずsessionがinvalidateされる。custom verification後でも `model.Find` で実体を読み直す。
- **CSRF exemption routeでは state-changing bridge middlewareを外す**: middleware group内の bridge は route固有の cross-origin checkより先に走る。tokenless logoutのような CSRF exemption routeで legacy session migrationを許すと、check前に session write/deleteが起きる。logoutでは bridgeを `Without` し、handler側で legacy token cleanupする。

- **framework `auth.User` は guard未設定で panic する**: error rendererやstateless routeなど、auth middlewareが必ず走ったとは限らない場所では直接呼ばない。zatudanでは `models.CurrentUser` が先に `auth.ID`（guardなしなら空文字）を見てnilを返すapplication helperにしている。

- **同じSQLite fileへ別poolを開くとtransactionを共有できない**: Laravel modelとlegacy storeを同じdatabase fileに向けるだけでは不十分で、`db.Transaction` に joinさせるには同じ `*sql.DB` poolが必要。zatudanでは `bootstrap.OpenDatabase` がLaravel driverのpoolを作り、legacy storeへ `store.FromDB` で共有する。
- **Laravel `Options.DB` を渡すと `App.Close` がそのDBも閉じる**: initのように close後も raw store operation (`ANALYZE` など) が必要なら、`App.Close` より先に済ませる。database/sqlのCloseはidempotentだが、close後のquery自体は失敗する。

- **推論されるcolumn名と既存schemaが違うときは `db` tagを付ける**: Laravel modelは field名をsnake_caseへ推論するため、`LegacyPassword` は `legacy_password` になる。既存 `password_hash` を読むには `db:"password_hash"` が必要。tagなしだと存在しないcolumnをselectして query errorになる。
- **`model.Update` に nil を渡すと NULLを書けるがdirty判定はmodel field次第**: legacy hashのNULL化は `db.Values{"password_hash": nil}` で書ける。action側は返却modelを `auth.Login` へ使うため、update後のfield refreshを持つ `model.Update` を使い、raw queryでmodelだけ古いままにしない。

- **Laravel transactionにraw writeを載せるにはcallback ctxの `db.Exec` を使う**: `db.Transaction` はcontextにconnection/transactionを載せる。同じpoolを使っていても `sql.DB` 側で別途 `BeginTx` するとjoinしない。mutationと `changes` hintのようにatomicにしたいwriteは、model操作もraw SQLもcallback ctx経由に統一する。
- **SQLite write transactionは `TransactionWithAttempts` を検討する**: SQLiteにはrow-level `LockForUpdate` がなく、contentionでは `LockTimeout`/busyになりうる。短いwrite transactionは `db.TransactionWithAttempts(ctx, 3, ...)` でretryできるが、外部副作用はcallback内に置かず `AfterCommit` などへ分ける。

- **relationship count用fieldはdb columnではなく `model` tagで除外される**: `WithCount` を使うには `Issues []Issue 'model:"has_many"'` のようなrelation fieldと `IssuesCount int 'model:"count"'` を両方定義する。`model` tag付きfieldはdb column扱いされないので、既存tableに count columnは不要。relation fieldを省略するとcountの入れ先やrelation metadataを作れない。

- **optimistic concurrencyのversion条件は `model.Update` だけでは書けない**: `model.Update` はmodel自身の変更列をUPDATEするAPIで、`WHERE version = expected` を保持しない。zatudanのlabelでは Laravel query builderで `Where("version", "=", expected)` 付きUPDATEを実行し、`version` incrementには `db.Raw("version + 1")` を使う。0件時はmissingとconflictを読み直して分ける。

- Laravel `model.Create` は zero value も明示的に INSERT する。DB schema側の `DEFAULT 1` を効かせたい version のような列は `db:",default"` を付けないと `0` で作成される。SQLite `RETURNING` で実際のdefault値がmodelへ返るので、作成直後の楽観lock/version表示をテストで確認する。（2026-12-09）

- Laravel model readへ移したrouteは `bootstrap.New` のdatabase未接続appでは `the application has no database` になる。test専用にlegacy storeだけを差す構築はもう browser route では成立しないので、`bootstrap.OpenDatabase` + `bootstrap.NewWithDatabase` で同じpoolを渡す。（2026-12-09）
- `belongs_to_many` はjoin table名がLaravel慣例と違う場合 `model:"belongs_to_many,table=issue_labels"` のように明示する。zatudanの複数形join tableは慣例外。（2026-12-09）

- Laravel model の自動snake-caseは連続したinitialismを語境界として保持しない。例えば `PRID` は `prid` になるため、DB列が `pr_id` のときは `db:"pr_id"` を明示する。`UserID` → `user_id` の例だけから判断しない。

- request cancellationと切り離したcleanupでLaravel DBを使うとき、`context.Background()` だけではapplication/connection bindingが消える。`db.From(ctx).Context(context.Background())` のようにconnectionを明示的に引き継ぐ。tx内なら `db.Outside` も検討するが、単にbackgroundへ変えるだけでは `db.From` がpanicする。

- `route.Handle` のstandard handlerでも kernelがapplicationをrequest contextへ載せ、`web.WrapHandler` は同じ underlying requestを渡す。body未parseのcompatibility redirectのようなstandard handlerでも `r.Context()` をLaravel model queryへ渡せる。ただしfront controllerの外側にあるlegacy muxやCLIではそのcontextは来ない。

- front controllerの外側でlegacy handlerへ直接回すwrapper（例: trailing slash保全）や、test/storybookのdirect mountではkernel contextを前提にできない。legacy package内部でmodel queryを使うなら `*db.DB` を依存として渡し、`database.Context(r.Context())` へ明示bindする。Laravel kernel経由とdirect mountの両方で同じpoolを使える。

- Laravel templateで単一checkboxのunchecked状態をredirect-back後も保つには、同じnameのhidden `value="0"` inputをcheckboxの前に置く。unchecked browserはcheckbox自体をsubmitしないため、hiddenなしだとold inputが存在せずdefault/checked側へ戻ることがある。old input優先の `checked` helperと組み合わせる。（2026-12-09）

- browser/API/CLIで共有するLaravel model read helperは `*web.Request` ではなく `context.Context` を受け取る設計にする。Laravelの `*web.Request` はcontext interfaceを満たすためbrowser側はそのまま渡せ、kernel外のAPI/CLIでは `database.Context(ctx)` を渡せる。helperがconcrete request型を要求するとkernel外へreuseできない。（2026-12-09）

- structへnarrow interfaceを埋め込むと、そのinterfaceに宣言されていないmethodはunderlying concrete typeに存在してもpromoteされない。移行用wrapperで `Backend` interfaceを埋め込みつつ、merge reservationのような拡張methodをtype assertionで探す設計は静かに失敗する。拡張methodもwrapperの明示methodとして実装するか、埋め込むinterface自体へ含める。（2026-12-09）

- **Laravel migration の `Run` context依存DDLをapp construction前に実行してはいけない**: `session.CreateTable` はcontext内のapplication configからtable名を読む。`laravel.New` 前のbootstrapで全migrationを流すとconfig未反映のdefault `sessions` tableを作り、zatudanのlegacy `sessions` tableと衝突する。domain schema baselineだけを `OpenDatabase` で先に実行し、framework/config依存migrationは `laravel.New` 後に回す。

- **Laravel factoryの `For` はchild model側の `belongs_to` relationship fieldを要求する**: FK columnだけでは足りず、`Issue.Workspace` のようなrelation fieldがないとfactory generation時にpanicする。factory化するmodel graphではFKとrelationship fieldをセットで見る。また `laraveltest` を通さず `factory.Create(ctx)` を直接呼ぶとcontextにshared fakerがなく、`fake.Password()` のbcrypt hashが呼び出しごとに再計算されてtestが遅くなる。zatudanのdirect database testでは `factory.WithFaker` で `hash.MinRounds` のfakerを共有する。
- **Laravel standard handler fallbackをstateless routeにするとauth contextも失われる**: `route.Handle(..., httpHandler)` はbodyをparseしない点では便利だが、`Without(StartSession, auth.Session...)` まで付けるとlegacy fallback側で `models.CurrentUser` を読めない。`web.WrapHandler` 経由でもmiddleware後のrequest contextとresponse cookieは伝播するので、styled error pageがlogin stateを必要とするならCSRFだけを外し、session/auth middlewareは残す。
- **Laravel Goのnot foundは `sql.ErrNoRows` で束ねられる**: `db.NotFoundError.Is` は `sql.ErrNoRows` にmatchし、`db.IsNotFound` も `errors.Is(err, sql.ErrNoRows)` を見る。legacy store独自の `ErrNotFound` をproduction model/action層へ持ち込むとframeworkのnot foundと2系統になるので、production側では `sql.ErrNoRows` をcanonicalにする。

## templateの promoted Moderation と Laravel model nullable column（2026-12-09）

legacy templateは `.Hidden` / `.Edited` / `.HiddenReason` をembedded `store.Moderation` のpromoted fieldとして読んでいた。Laravel modelではDB columnが `hidden_at` / `edited_at` / `hidden_reason` のnullable pointerなので、そのまま `.Hidden` は存在せず、`.HiddenReason` もstringではない。production model直利用ではmodel側に `Hidden()`/`Edited()` methodを足し、template helper側で `*string`/`string` の両方を受ける。field名とmethod名は衝突するため `HiddenReason()` methodは生やせず、衝突しない `HiddenReasonValue()` のようなaccessorかhelperで吸収するほうが安全である。

同じ罠はpull commentの `DiffSnippet` / `Path` / `Line` にもある。Go templateで `*string` はnilでなければempty stringでもtruthyなので、`{{if .DiffSnippet}}` は空snippetでもtrueになる。nullable DB columnをtemplate conditionや `printf` へ直接渡さず、`DiffSnippetValue()` / `PathValue()` / `LineValue()` のようなprimitive accessor経由で読む。

## WithExistsの*boolはtemplateでは真偽値に見えない（2026-12-09）

Laravel Goの `exists=...` aggregateは `*bool` もboolも受けられる。`*bool` はload済みならfalseでもnon-nilなので、Go templateの `{{if .Answered}}` では常にtruthyになる。SSR templateへ直接渡すmodelではplain boolを使い、「aggregateをloadしたか」を区別する必要があるmachine boundaryだけpointerを検討する。

## Go template functionの引数型は Go compile では検出されない（2026-12-09）

`issueStatusURL` のようなtemplate functionは、登録時のGo関数シグネチャとtemplate内の呼び出しが実行時まで結合されない。filter/inputをlegacy DTOからproduction typeへ替えたとき `go test ./...` のcompileは通っても、fixtureが旧typeのままだとrender時にだけ失敗しうる。view modelの型を替えるsliceでは `make test-storybook` も回し、template helperを通る代表pageを確認する。

## classic web helperの移動ではstory build tag pairも一緒に動かす（2026-12-09）

`internal/web` のmarkdown実装は通常buildのgoldmark AST linkifierと `//go:build story` のno-op stubがpairになっている。support側へ移すとき通常fileだけ動かすと、非story buildでは私有symbol参照が残り、storybook/minigo側だけ別挙動にもなりうる。build tag付きhelperを移動するときはreal/story両方とcache/internal testの置き場を同じsliceで確認し、`make test-storybook` まで回す。

## Laravel standard handler fallbackでは web.View のrequest-bound helperを前提にできない（2026-12-09）

`routing.Handle` / `web.WrapHandler` へ渡すstandard handlerが受け取るのは `*http.Request` で、Laravel handlerの `*web.Request` ではない。`csrfField` / `currentPath` / `old` のようなrequest-bound view helperが必要なpageをstandard fallback内で `web.View` 相当に描こうすると、request contextの扱いで詰まる。zatudanのstyled 404のようにstandard contract（body未parse、trailing slash保存）が必要なものは、必要なhelperだけを束ねた窄いrendererか、通常のLaravel handlerへ移せるかを先に判断する。

## production model fixtureではnilとzero valueをlegacy DTOへ寄せない（2026-12-09）

legacy store DTOはworkspace共有labelを `WorkspaceID=0`、review anchorを空string/0、moderationをbool+stringで持つが、production modelはnilable fieldを使う。fixtureをmodel ownershipへ移すとき、見た目をlegacyに合わせてzero valueへ潰すとshared labelやconversation commentの意味が変わる。SQL投入直前までproduction shapeを保ち、nullable columnだけを明示的にnil/zeroへ写像する。

## Laravel routes/api.goでstdlib handlerをsubtree mountするときはexact prefixとtrailing slashを分ける（2026-12-09）

`route.Handle("/", handler)` はAPI prefixそのものへだけmatchし、subtreeには `/{path...}` が必要である。逆にwildcardだけではprefix exactを外しうる。またLaravel kernelはrouting前にtrailing slashを落とすので、Go `http.ServeMux` のtrailing slash semanticsがfrozen contractになっているAPIは、canonical route化してもouter wrapper側にstdlib pathを残さないと `/api/v1/x/` が404ではなくcanonical routeへ届いてしまう。


## minigo storybookとtype alias

- **minigoはcross-package type aliasのidentityをGo compilerどおりには解けないことがある**: `type Label = legacycontract.Label` でも、minigo interpret中のcomposite literal assignmentでは `[]store.Label` と `[]legacycontract.Label` が別型扱いされ、package initialization全体がtrapすることがある。classic fixtureのnested field literalはcanonical owner (`legacycontract`) の型で書き、interface method signature側のaliasとは混ぜない。`make test-storybook` でしか再現しないため、owner抽出後はstorybook testを早めに回す。

## Laravel test harness

- **`webtest` のform POSTはbrowser-likeに `Sec-Fetch-Site: same-origin` を送るため `_token` scrapingが要らない**: migration中にgeneric `http.Client` の手順を持ち込むとsession token前提のboilerplateが残る。redirect-back validationは `client.From(form).Post(...)`、success redirectのLocationだけを見たい場合は `WithoutRedirects()` を使う。cross-site negativeは `WithHeader("Sec-Fetch-Site", "cross-site")` で明示する。
- **logout testでは `ActingAs` を使わない**: `laraveltest.ActingAs` はpassword/sessionをbypassしてrequest contextへuserを置く。同じclientで後続GETするとlogout後もuserが見えるため、session invalidationを検証したことにならない。実login formかsessionを作る経路を使い、`WithoutRedirects()`でもshared jarへresponse cookieが入ることを利用する。
- **validation redirect-back testの `From` はquery付きform URLにする**: Laravel Go `web.Back()` はsession PreviousURLよりRefererを優先する。`From("/register")` のようなbare pathにすると、browserが送るquery付きRefererと違い、hidden nextやform actionの元queryを失ったredirect-backを検証してしまう。
- **`webtest` clientはconstruction時の `testing.TB` にfailureを報告する**: parent testで作ったclientを `t.Run` 内へ使い回すと、subtest assertion failureがparentへ付いて原因caseを追いにくい。table-driven feature testではsubtest内で `tests.New(t)` を作る。
- **redirect response自体のcookieを見るときは `WithoutRedirects` にし、error bagは同じjarの次GETで確認できる**: validation redirect-backでdraft cleanup cookie absenceのような最初の303/302 contractを見る場合、redirect追跡後responseではなく `WithoutRedirects()` のresponseで `AssertCookieMissing` する。session error bagは同じclientの `Get(formURL)` で再render確認へ回せる。
- **`webtest.Response.Cookie` / `AssertCookie` はcookie valueをunescape済みで返す**: Laravel cookie writerはURL encodeするが、wire上のescaped valueではなくbrowserが見るplaintext contractをassertしたい場合は raw draft key を期待値にする。legacy `httptest` の `res.Cookies()` と同じ期待値を持ち込まない。
- **fragment付きredirect-backは `AssertRedirectBack*` ではなくexact `AssertRedirect` にする**: comment create validationのように `#comments` を付けるredirectは、`AssertRedirectBack` がReferer bare pathとのexact一致へ落ちてfailする。fragment込みのcontractが重要なら `AssertRedirect(path+"#comments").AssertInvalid(...)` で明示する。

## resources/views/layout.html にtemplate funcを足すときはfallback error rendererにもstubが要る

production fallbackはLaravelのview rendererではなく `support/fallback` が `layout.html` + `errors/error.html` を直接parseする。layoutへ新しいfunctionを足すとproduction pageは通ってもstyled 404だけ `function ... not defined` で500になる。fallback専用の値がないfunctionは空値stubを登録し、layout側でも空値ならattributeを出力しない形にするとwire差分を避けられる。

## global input transformはroute Withoutでは外せない

Laravel Go v0.3.0の `TrimStrings` / `ConvertEmptyStrings` はglobal middlewareとしてrouting前に構成される。routeやgroupの `Without` はweb/route middlewareには効くが、global transformをroute単位で除去できない。whitespace sensitiveなendpointだけ例外にしたいとき、安易にframework bindingへ寄せると入力がtrimされてcontractが変わる。

## QueryIntoのpre-populated defaultもvalidationされる（2026-12-10）

`QueryInto` はmissing/invalid optional fieldをstarting valueへ戻すが、そのstarting value自体もvalidation対象である。例えばcanonical defaultが `newest` でaccepted explicit valueが `oldest` だけのsortでは、`Sort:"newest"` を初期値にすると `rule.In("oldest")` がdefaultへ失敗して400になる。zero defaultでbindingし、canonical defaultへの正規化はvalidation後に行う。

## TrimStringsはbodyだけでなくquery inputにも効く（2026-12-10）

Laravel Goの `queryData()` もrequest input transformsを通す。したがって `QueryInto` で受け取るlist search文字列はglobal `TrimStrings` 済みで、handler側の `strings.TrimSpace` は二重実装である。例外指定したfieldだけ手動境界を残し、通常のquery文字列はmiddlewareへ任せる。

## optional enumのinvalidとmissingを区別する必要があるquery

`QueryInto` はinvalid optional valueをzero/defaultへ戻す。missing時にcanonical defaultへ正規化するqueryでは、invalid valueがdefaultと区別できなくなる。wire上invalidを拒否/非表示する必要がある場合は、raw queryのpresenceをpostprocessで確認し、default化はその後に行う（pull filesのopen-line `side`）。

## forgiving form scalarのUnmarshalTextはerrorを返さない（2026-12-10）

crafted inputを静かに落とすlegacy formでは、custom scalarの `UnmarshalText` からparse errorを返すとframework binderがそのfieldのtype errorとして422/redirect-back validationへ進め、quiet filtering semanticsが変わる。`label_id[]` のような forgiving inputではinvalidをzero/sentinelへ正規化してnilを返し、落とすかapplication errorにするかを所有権のある層で判断する。逆にstrict inputまでこのパターンを使うとvalidation failureを隠すので、通常のinteger binding + declarative rulesを使う。

## database-backed validation ruleはwriteの正しさの境界ではない（2026-12-10）

`model.Unique` / `model.Exists` はform preflightであり、validation後からwriteまでのraceは防げない。unique constraintや存在確認をaction側から削ると、CLI/APIやconcurrent requestでwire errorがconstraint violationへ漏れる。declarative ruleを足してもsentinel error翻訳は残す。逆にquiet filtering semanticsを持つlistへ `rule.Each(model.Exists)` を足すと、従来静かに落ちたcrafted inputがvalidation failureに変わる。

## scoped uniquenessではimmutableなscopeをhidden inputから取らない（2026-12-10）

edit formにhiddenで残るkind/scopeはwire compatibilityかもしれないが、write invariantの基準ではない。`model.Unique` のscope条件をsubmitted inputから組み立てるとcrafted requestが自分の衝突相手を見えなくし、false negative/positiveが生じる。updateではroute modelのimmutableなkind/scopeを使い、createのように「archived同名はrestoreする」例外がある場合だけarchivedを条件から外すなど、preflightとDB invariantの差を明示する。

## Builder Increment/Decrementはautomatic touchを伴う（2026-12-10）

`model.Builder.Increment` / `Decrement` は1カラムのatomic counter updateに見えるが、実装は `Update` wrapperなのでmodelに `UpdatedAt` fieldがあれば `updated_at` も自動で触る。merge leaseのように `updated_at` を明示的に触らないwriteや、close/mergeのように他列と同じatomic UPDATEへconditional timestampを載せるwriteへは使えない。zatudanの `version + 1` は多くがoptimistic-concurrency条件付きの複数列updateなので、単純counter化できない箇所では `db.Raw` が残る。

## Builder.ScopeはOR条件を自動でgroupingする（2026-12-10）

`model.Builder.Scope` はscopeが追加したWHEREを外側queryから括弧で隔離する。`q.WhereNull(...).OrWhere...` を返すscope本体へさらに `WhereGroup` を重ねると括弧が二重になり、grouping ownershipがscopeとcall siteのどちらにあるか分かりにくい。scopeを `.Scope` 経由で使う限り本体はpredicateだけを返し、手動groupingはbuilderへ直接ORを書く特殊caseだけに残す。

## relationship aggregateのscope=Nameはplain functionだけでは解決しない（2026-12-10）

`model:"has_many,scope=Answered"` のようなrelationship tagは関連modelのmethodをreflectiveに探す。再利用したい制約をplain package-level scopeだけへ移し、methodを消すとmodel metadata初期化でpanicする。canonical implementationはplain scopeへ置いても、tagが要求する薄いmethodは残し、その中からplain scopeを呼ぶ。

## WhereLikeはliteral substring searchの代替ではない（2026-12-10）

`WhereLike(column, pattern, false)` はcase-insensitive comparisonを提供するが、pattern中の `%` と `_` はSQL wildcardである。既存UIの検索語をそのまま `%term%` へ埋めると、ユーザーが `%` や `_` を入力しただけで意図しない行へmatchする。literal substring contractがあるところは `instr(lower(column), lower(?)) > 0` のraw expressionをscopeへ閉じ込めて残し、見た目が近い `WhereLike` へ機械的に置き換えない。

## nullable equalityへ渡すnil pointerはframeworkがIS NULLへ写すがsentinel設計は残る（2026-12-10）

`WhereEq(column, ptr)` にnil pointerを渡すとframeworkは `IS NULL` を生成する。これで `if id == 0 { WhereNull } else { WhereEq }` を消せるが、Go側の `0` がSQL NULL sentinelになるのはアプリ側の入力境界設計である。DB上0が有効なidになりうるcolumnや、explicit null-only queryへまでこの書き方を広げると意味を隠す。

## Builder.Findはwrite/existence predicateの省略形ではない（2026-12-10）

`Builder.Find` はprimary key readの語彙であり、行を実際に読む。optimistic-concurrency failure後のmissing判定に `Exists` を使っている箇所を `Find` へ変えると、必要ないrow scanやeager loadingを足し、not-found以外のerror handlingも変えやすい。update/deleteではrows affectedがcontractなので、Findで先読みして楽観的に成功扱いせず、primary key条件を持つwrite queryとaffected countを残す。

## dynamic column lookup helperはprimary key readを隠す（2026-12-10）

`find(ctx, column, value)` のような薄い汎用helperはslug/idの重複を減らせるように見えるが、primary key equalityまで文字列column経由にすると `Builder.Find` の対象だと静的に見えなくなる。id、route key、外部入力のlookupは意味が違うので、少し重複してもidentity別のframework vocabularyを優先する。共有してよいのはeager loadingやcount projectionのようなread model側の組立てまでである。

## FirstOrCreateはlookup attributesを覆うunique indexが前提（2026-12-10）

`FirstOrCreate` はinsert競合をunique violationから既存rowへ読み替えることでrace-safeにする。したがってlookup attributesとDB unique indexがずれると、競合時にduplicate errorへ落ちたり別rowを読んだりする。labelはnullable `workspace_id` をshared sentinelへ写す `COALESCE(workspace_id, 0)` 付きunique indexがkind/name/workspace identityを覆っているから使える。lookup-or-create後のrestore/updateまで `FirstOrCreate` に押し込まず、domain state transitionはexplicit writeへ残す。

## generic query scopeはschema適合を型で証明しない（2026-12-10）

`func scope[T any](...) func(*model.Builder[T]) ...` の形は複数modelで重複を消せるが、`T` に `created_at` や `id` があることまでは型検査できない。exported generic scopeのままだと、存在しないcolumnを持つmodelへ適用しても実行時SQLまで気付けない。共有実装はunexported generic helperへ閉じ、exported APIはmodel別scopeにして適用先を明示する。

## framework所有のcredential lookupへapp scopeは差し込めない（2026-12-10）

`laravelauth.Validate` はcredential lookup queryをframework内部に持つため、app側の `UserNamed` scopeを渡せない。auth周辺でscope化できるのは、legacy password migration fallbackやtoken administrationのようにappがbuilderを所有するlookupだけである。framework内部と同じcolumn equalityが残っても、それは重複実装ではなくownership境界なので無理に共通化しない。

## route key scopeはFromRouteの代わりではない（2026-12-10）

workspace slugのようなroute keyをmodel scopeへ集めても、route parameter readをそのscopeへ置き換えてはいけない。`FromRoute` はroute key解釈とmissing route modelのerror semanticsを持ち、`RouteKeyName` に従う。scopeはrouteを持たないexplicit identity readのcolumn複写を消すだけで、id readの `Find` やroute bindingの `FromRoute` と役割が違う。

## model.Updateはdirty valueをSQLへ送らない（2026-12-10）

`model.Update` はmodelの現在値と同じvalueだけならquery自体をskipする。timestampを同じ値へ更新しても外部から見える値が変わらないactivity bumpでは問題ないが、「writeを発生させる」こと自体やrows affected、conditional predicate、hook/eventの発火がcontractになるwriteには使えない。そういったwriteはbuilder `Update` かexplicit transaction queryへ残す。

## CreateMany/CreateManyRelatedへpackage-level fixture sliceをそのまま渡さない（2026-12-10）

`model.CreateMany` / `model.CreateManyRelated` は成功時に各elementへ採番idやtimestampを書き戻す。`masterCategories` のようなpackage-level fixture sliceをそのまま渡すとglobal definitionがcreated row stateで汚染され、別DBや別testでpre-keyed modelを使い回す原因になる。rollback時に元sliceが保護される挙動と混同せず、insertだけの用途でも入力sliceをcopyして渡す。nested fixtureで採番idが必要な場合も、copybackされたlocal sliceをその場で使い回すだけに留める。

## CreateRelatedはparentの永続化を証明しない（2026-12-10）

`model.CreateRelated` はparent modelのkeyを読んでchild foreign keyへ書くだけで、parent rowがDBへ存在することを確認するAPIではない。fixtureやactionではparentを先にcreate/loadしてから呼び、id未設定のparent literalへ使わない。categoryやauthorのようなindependent belongs_to参照はhas_many createのownershipではないので、このAPIへは混ぜない。

## Associateは保存もexistence validationもしない（2026-12-10）

`model.Associate` はbelongs_toのforeign keyとin-memory relationを設定するだけで、queryを発行せず、parent rowの存在を保証せず、childを保存もしない。createではvalidation/load済みmodelへだけ使い、後続の `Create` / `CreateRelated` / `Save` で永続化する。conditional updateやquery predicateはbuilder valueとして `category_id` を明示し、in-memory associationでSQL writeを表したつもりにならない。
