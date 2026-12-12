# Inertia prototype notes

`docs/sketch/ja/inertia-rewrite.md` が設計検討と段階計画を持つのに対し、この文書はCSR-only prototypeを実際に触る人向けの運用メモである。実装中に踏んだ罠、npm/frontendのケア、検証コマンド、未検証領域をここへ追記する。

## 起動とfrontendのケア

prototypeは `ZATUDAN_FRONTEND=inertia` 付きで起動した時だけ有効である。

```sh
npm install
npm run build
ZATUDAN_FRONTEND=inertia go run ./cmd/zatudan -seed -db /tmp/inertia-test.db
```

frontend関連ファイル:

- `package.json` / `package-lock.json`
- `vite.config.ts`
- `tsconfig.json`
- `resources/js/`
- `resources/views/app.html`

守ること:

- `node_modules/`、`public/build/`、`public/hot` はcommitしない。すべてignore済み。
- `public/build` は生成物。実サーバ検証前に `npm run build` を実行する。
- `package-lock.json` が変わった後は `npm install` を実行する。
- Vite dev server/HMR経路は検証済み。詳細は下の「Vite dev server / HMR」を参照。
- Devinのrepo blueprintには条件付き `npm install` を入れる提案済み。反映されていないsessionでは手動で `npm install` する。

## 検証コマンド

Goとfrontendの両方を確認する。

```sh
go test ./...
go vet ./...
out="$(git ls-files '*.go' | xargs gofmt -l)" && test -z "$out"
npm run types:check
npm run check
npm run test:components
npm run build
```

UI変更時は実ブラウザでも確認する。代表経路はissue一覧、詳細、作成、編集、status toggle、comment投稿、validation error、SSE更新。

## 実装上の注意

### `/build` assetは自動配信されない

zatudanではclassic fallbackが未知pathを握るため、`public/build` はframework skeletonの期待どおり自動では配信されない。`ZATUDAN_FRONTEND=inertia` の時だけ `GET /build/{path...}` を明示routeとして登録している。assetが404になる時は、起動flag忘れかbuild未実行を疑う。

### asset version mismatchの409は異常ではない

buildだけ更新した後など、Inertia asset versionが古いbrowser pageと合わない時は `409` + `X-Inertia-Location` になり、clientはfull reloadへ戻る。これはInertia protocolどおりである。deploy手順ではbuildとserver restartのずれとして現れることがある。

2026-12-11の実ブラウザ検証では、ignoredな `public/build/manifest.json` にnewline 1つだけを足してraw manifest hashを変え、同じportでserver restartすることでdeployずれを再現した。version `306f003608c1395c` の開きっぱなしissue listからissue detail linkをclickすると、server log上は `GET 409 /w/default/issues/1` の直後に `GET 200 /w/default/issues/1` が続き、browserではfull reload後のdetailが正常描画された。DOM上のversionは `0dd6b1d0e0546d22` へ変わり、build assetsも再取得され、console error/CSP violationはなかった。manifestをbyte復元して再起動するとversionも元へ戻った。したがってnetwork logの409自体はユーザー向けfailureではなく、old browser pageを新しいdeployへ引き戻すprotocol上の自己修復である。

この検証で固定port restartは2回とも最初port使用中になり、約60〜65秒待って成功した。curlでSSE `/events` を開いたままstopする再現では、server側endpointが `TIME-WAIT` に残り、`tools/dev-server.sh` のPython port precheckだけが `SO_REUSEADDR` なしでbind probeしていたためfalse positiveになった。同じ `TIME-WAIT` 状態でもGo server本体はlistenできた。現在はprecheckへ `SO_REUSEADDR` を付けてGo listener semanticsへ寄せてあり、active SSE後のfixed port restartは約2秒で成功し、既存listenerがあるduplicate startは従来どおり拒否されることを確認した。古いrevisionでは60秒待つか別portを使う必要がある。

### validation errorのReact表示

classic templateにはbrowser validation前のpending error placeholderがあるが、Reactへそのまま持ち込まない。Reactではserverから来た `errors` がある時だけerror textを表示する。placeholderを写すと、comment成功後にresetされた空formまでserver errorのように見える。

完全に空のrequired inputはbrowser-native validationがnetwork前に止める。server-side validationを確認したい時は、空白だけのtitleなどbrowser validationは通るがserverでは弾かれる入力を使う。

### shared propsのnil user

匿名userをtyped nil mapに入れると `{}` としてserializeされ、React側でtruthyに見えることがあった。`auth.user` はnil interfaceとして返し、clientでは `null` として扱う。

### shared propsとpage propsのkey衝突

Inertiaではpage自身のpropが同じ名前のshared propを置き換える。初版はshared layout URLを `urls`、page resource URLも `urls` としていたため、issue pageでは `shared.urls.login` が失われ、navigationが `undefined?next=...` になった。layout共通URLは `appUrls`、page resource URLは `urls` へ分ける。新しいshared propを足す時は、各page propsとのkey衝突を確認する。

### root routeのbrowser-relative path

frameworkの `urls.Route` はhome routeをtrailing slashなしのabsolute rootとして生成する。`net/url` でpathだけを取り出すと `/` ではなく空文字になるため、そのまま `appUrls.home` へ入れるとReactのplain `<a href="">` はcurrent documentを指す。`routepath.Path` は空pathを `/` へ正規化する。feature testは `appUrls.home` をassertし、実ブラウザではworkspace propを持たない `/login` でbrand linkの `href="/"` とroot redirectによるissue list landingを確認した。`/workspaces` にはworkspace propがあるためlayoutは `workspace.urls.issues` を使い、home fallbackの検証面にはならない。

### message catalog coverage

pageごとの `pageMessages` はGo側で手動列挙するため、Reactだけが使うkeyを落としやすい。実際に `Issues/Index.tsx` の `IssuesFilterAria` だけ漏れており、search formのaria-labelがraw keyへfallbackしていた。修正後はfeature testで `pageMessages.IssuesFilterAria` をassertし、実ブラウザでは英語 `Filter issues` / 日本語 `イシューを絞り込み` のaria-labelを確認した。

2026-12-11には、このad hoc auditを `TestInertiaMessageCatalogCoversReactReferences` へ移した。testはpage TSXの `text(messages, ...)` からliteral/ternary keyをregex抽出し、既知の `Tab${status...}` だけ明示展開して、representative page responseの `messages` / `pageMessages` にkeyがあることを確認する。shared layoutと `MarkdownEditor` のkeyは `/login` responseのshared `messages` に対して確認する。2026-12-12には静的なlocal import/exportを辿る小さいdependency graph extractionを足し、pageがimportする子componentやshared componentのtransitive dependencyにある `text(messages, ...)` も同じrepresentative responseへ対して確認するようにした。import解決はextensionlessな `.tsx` / `.ts` / `index.tsx` / `index.ts` だけを追うregex近似であり、dynamic import、TS path alias、実行時 conditional import、任意のdynamic template keyまでは追わない。またruntimeの `mergedMessages` と同じくshared/page側のunionへ対して確認するため、keyの所有者がshared catalogとpage catalogのどちらであるべきかまでは検査しない。新しいdynamic keyを足す時はtest側の展開も更新する必要がある。

### issue listのfilter/pagination URL

issue listのGET filter、status tab、label link、pagerはserver-generated URLとInertia `<Form method="get">` / `<Link>` の組合せで足りた。2026-12-11の実ブラウザmatrixでは、22件のopen issueで `page=2` への遷移がfull reloadなしのInertia XHRとなり、Back/Forward、direct reload、`q=urlprobe`、`sort=oldest`、`status=all`、Feature label絞り込み、label付きpaginationのいずれでもURL・結果・form controlが保持された。label絞り込み時のpager href自体も `label=<id>&page=2&status=all` を保持していた。HTML form由来の `label=&sort=newest` のような空/default query parameterはclassicと同じく出るが、動作上の問題ではない。Go側では `TestInertiaIssueListURLsPreserveFilters` がpager URL内のq/label/sort/status/pageをquery parameter単位でassertする。browser history上のuncontrolled input復元はInertia/Reactのstate remount semanticsに依存するため、server propsだけのGo testではなくこの実ブラウザmatrixで確認する。

### formごとのerror bag

同じpageに複数formがある時は、POST bodyのhidden `_form` とReact `<Form errorBag>` を同じ名前に揃える。例: comment createは `comment-create`、inline editは `comment-edit-{id}`。serverは `_form` からbagを選び、Reactは `errors[errorBag]` を読む。揃えないと、あるformのvalidation errorが別formへ見える。

### middleware scope

`inertia.Middleware` はReactが使うGET pageとPOST mutationへ限定する。issue/workspaceのfragment GET、SSE `/events`、raw markdown endpoint、React UIから外れたclassic confirmation GET（comment edit/delete、issue delete）はmiddlewareなしのclassic route groupへ残す。middlewareを広くかけるとshared props解決のcostだけでなく、`ErrorPage` 変換がInertia visit以外の4xx/5xxにも効き、X-Inertia付きGETにはasset version checkも効く。fragment/SSEはどちらのsemanticsも不要なので分離した。feature testではX-Inertia header付きでfragment/markdownへアクセスし、asset-version 409ではなく通常200が返ることをassertする。scope変更後の実ブラウザsmokeでも、issue詳細のSSE resync、comment投稿mutation、workspace index描画が変わらず動いた。

### fragment付きredirectの409

comment投稿後の `#comment-N` 付きredirectは、Inertia visit中に `409` + `X-Inertia-Redirect` へ変換される。network logで409が見えても、最終的に正しいfragmentへ着地していればprotocolどおりである。`X-Inertia-Location` はasset version mismatchやexplicit external locationのfull reload用で、fragment redirectとはheaderが違う。

一方、validation errorやversion conflictをinline edit formへ返したい時はfragmentなしredirectを選ぶ。fragment付きredirectはfull reload相当になり、React local state上のopen formやerror bag表示を失いやすい。comment editのversion conflictはissue detailへfragmentなしでredirectし、flashed errorを `comment-edit-{id}` bagへ入れている。issue本体のeditも同じ理由で、Inertia visitではbare 409ではなくedit pageへのfragmentなしredirect-back + `errors.version` + old inputへ変換する。non-Inertia callerは従来どおり409である。

issue editではold inputにstale `version` も残るため、conflict後のhidden versionは新しいversionへ自己修復しない。これは不便に見えるが意図したfrictionで、利用者はreloadまたはcancel/reopenで最新本文と新versionを確認してから編集し直す。実ブラウザではtyped title/bodyが保持され、alert表示後のhidden versionはstale、reload後は外部更新内容と新versionへ回復することを確認した。

### optimistic concurrencyのversion pin

SSE partial reloadは `preserveState` でtextarea draftを残すが、server props自体は更新される。hidden `<input name="version" value={comment.version}>` をlive propsへ直接結ぶと、他人の編集を検知したreload後にversionだけ新しくなり、未reviewのdraftがlatest versionを素通し上書きする。inline editではEditを開いた時点の `comment.version` をReact local stateへpinし、cancel/reopenで最新baselineへ戻す。これは2タブ実ブラウザで確認済みの重要な差分である。

### destructive confirm dialog

issue/comment deleteでは `ConfirmDialog` componentを共有する。native `<dialog>` を `showModal()` で開き、safe actionのCancelへ `autofocus` を置き、`closedby="any"` でlight dismissを有効にする。`role="dialog"`、`aria-modal`、手動focus trap、Esc handlerは追加しない。`closedby` 非対応browser向けには、press/release両方がdialog外だった時だけcloseするpointer fallbackをcomponent内に持つ。現行Chromeではnative `closedby` が効くためfallback経路は未実測である。

dialog titleはmodal内の先頭headingとして `h1` を使う。既存classic markupは `h2` なので、CSSは `:is(h1, h2)` で両方を同じ見た目にしている。

### markdown renderer/editor

`MarkdownEditor` はissue create/edit、comment create、inline comment editで共有する。Write/Preview tabはlocal stateだけを切り替え、previewはserver `/preview` を叩かず表示本体と同じ `IssueMarkdown` componentでrenderする。Ctrl+Enter/Cmd+Enterはmodifier付きなのでIME compositionと衝突せず、textareaから `form.requestSubmit()` する。

draftは `draft:{user-id|anonymous}:{form action path}:{field id}[:version=N]` をkeyにlocalStorageへ書く。formには同じ文字列をhidden `draft_key` として出し、既存server側のcleanup cookie contractを再利用する。React側は `AppLayout` render後に `zatudan_draft_posted` cookieを読んでlocalStorage keyを消し、comment createのようなreset-on-success formではreset listenerでも消す。version付きedit keyはsnapshotをまたぐdraft復元を防ぐため、version conflict後のcancel/reopenでは古いdraftが新しいbaselineへ出ない。

Inertiaの `resetOnSuccess` はDOM fieldを個別に戻すため、成功後のrequired textareaが空でも `:user-invalid` の赤い見た目だけ残ることがあった。`MarkdownEditor` はreset listener内でnative `form.reset()` も呼び、browserのinteraction stateを消す。実ブラウザでは成功後の白い空form、draftクリア、whitespace-only submit時の実validation表示を確認済み。native reset呼び出しはreentrancy guard付きで、reset loopやconsole errorは出なかった。

corpus比較は代表的なcaseをgoldmark出力とReact `renderToStaticMarkup`出力で比較した。semantic parityが取れているもの: hard wrap（issue ref直後の改行を含む）、`#N` linkification（code span/blockと既存link内はlink化しない）、`https://`/`ftp://` autolink、`www.`/email autolink、table/task list/strikethrough、fenced code escaping、raw HTML omission、alert SVG icon/body structure、dangerous schemeのneutralize。残る差分:

- dangerous linkはlinkについてgoldmarkと同じ空`href`へ揃えた。`@tanstack/markdown`はsanitize後の空URLを持つlink nodeをdropするため、安全なfragment sentinelでnodeを残し、custom component側で空`href`へ戻す。imageも2026-12-12にgoldmarkと同じ空`src`へ揃えた。Reactは空`src` propを意図的に落とすため、VDOMへは空値を渡さずCSR-only rendererのref callbackでattributeだけ戻す。いずれもunsafe schemeは出ない。
- 段落直下に空行なしで書かれたtype-6 HTML block tag（`<div>`/`table`など）は、custom transformでgoldmarkと同じく段落を中断し、空行までの内容ごとomitする。`<script>`/`pre`/`style`/`textarea`、comment、processing instruction、declaration、CDATAも、終端行までをomitし、終端後の本文を別paragraphとして残す。unterminated script系blockはgoldmarkどおり後続documentごとomitする。`<span>` のようなinline tagは従来どおりtagだけ除去して本文textを残す。空行区切りのHTML blockは両者とも内容ごとomitされる。
- autolinkはgoldmark linkify testdata 24件をinventoryし、2026-12-12に1文字TLD email、scheme中の`>`、escaped punctuation前のbackslash cutoffを揃えた。同じ日の後半にはnumeric character referenceとnamed entityのinline parserを足し、case 21のvisible text差と本文中のfull HTML5 named entity coverageを埋めた。underscore emphasis内emailのparser-order差が残る。詳細は後段のinventory記録を参照。full GFM conformance全体までは保証しない。

paragraph-interrupting HTML blockはAST transformで判定する。type-6 tagは`inlineHtml` nodeが段落先頭またはhard break直後にある時、そのnode以降を同じparagraphの終わりまで落とす。script/pre/style/textareaは終端tag、comment/processing instruction/declaration/CDATAは対応する終端文字列を持つため、document transformでparagraphを分割し、終端のある行の残りを落として次行本文を別paragraphへ逃がす。終端が無いscript系blockは後続blockごと落とす。実装上の罠として、inline transformはdocument transformより先に走り、`hardwraps`が改行textを`break` nodeへ変換済みなので、document transform側はraw newlineだけでなくbreak nodeもline boundaryとして扱う必要がある。2026-12-11の実ブラウザ検証では、closed script/comment/preではbefore/after/postが別paragraphとして残り、script内textや終端行tailは出ず、unterminated scriptではbeforeだけが残った。processing instruction/declaration/CDATAでも終端後のafter textが別paragraphとして残り、内部textは出なかった。consoleの404はfaviconだけだった。`@tanstack/markdown` 1.2.1がparagraph lineを`trim`するため、4 spaces indent付きHTMLとblock開始を厳密には区別できない。2026-12-12のprobeでは、`before\n    <div>\nhidden` / `before\n   <div>\nhidden` / `before\n<div>\nhidden` がすべて同じ`inlineHtml` node列へ落ち、ASTにはindentもsource positionも残らなかった。goldmark v2.1.16では4 spaces continuationではraw inline HTMLだけ落ちて`hidden`がparagraphへ残り、0-3 spacesではtype-6 HTML blockへ中断されて`hidden`ごと落ちる。block先頭の`    <div>`はgoldmarkではindented code blockだが、TanStack parserはindented code block自体をnode化せず同じparagraphへ落とす。source前処理やnode順からindentを推測すると、paragraph/list/blockquote/fenced code/html blockのblock境界をapp側で再実装することになり、upstream parser拡張なしの局所修正としてはcostが高い。必要なupstream境界は、paragraph lineのleading indent/source positionをASTへ残すか、CommonMarkのHTML block interruptionとindented code blockをparser本体へ実装することである。unterminated constructは2026-12-12に再評価した。goldmarkでは段落中断位置のline-start `<!--` / `<?` / `<!DOCTYPE` / `<![CDATA[` / `<script` は終端がなくても後続documentをHTML blockとして消費する。TanStack parserでは、block開始位置のunterminated commentや`<script`は`html` nodeになるため既存stripで隠せるが、段落中断位置ではunterminated comment/processing instruction/declaration/CDATAが`inlineHtml` nodeにならず、raw textとしてvisibleに残る。`<script>`のようにclose angleまであれば`inlineHtml` nodeになるため既存special block処理で後続を消費できるが、`<script`だけの行はtextへ落ちる。closed processing instruction/CDATAは`inlineHtml` nodeになるため既存処理で扱える。ここでも0/3/4 spacesが同一ASTへtrimされ、emphasis/code spanがblock境界をまたぐとinline wrapperが先に構築されるため、text nodeを後からscanすると4 spaces indentやinline構造を誤判定する。したがってapp側実装はせず、upstream parserがblock-level HTML semanticsを持つか、少なくともunterminated constructとsource position/leading indentをASTへ出す必要がある。終端行をまたぐemphasis等のinline構造も同じ境界の残差分である。

dangerous schemeについて、parserはsanitize後に空URLになった非空linkをnodeごと落とす。そのため `urlTransform` では安全なfragment sentinelを返してlink nodeを残し、custom `a`/`img` componentでsentinelだけ空URLへ戻す。画像もgoldmarkの`src=""`へ揃えるが、Reactは空`src` prop自体を警告付きで落とすため、VDOMへは`undefined`を渡し、CSR-only rendererのref callbackでattributeだけ戻す。以前は「空`src`がcurrent page再fetchを起こしうる」として真似しない判断だったが、2026-12-12のChromium probeではdocument再fetchは起きず、production issue detailでもResource Timingにimg-initiated entryがなく、server logでもempty srcによる追加document fetchは観察されなかった。この挙動差はbrowser依存の可能性は残るものの、現在の検証対象では安全性よりもDOM parity側へ寄せてよいと判断した。SSRを将来導入する場合はinitial HTMLには空`src`が出ないため、CSR専用prototypeの意図差として再評価が必要である。

`www.`/email autolinkは2026-12-12にcustom `looseAutolinks` extensionのtransformInlineからinline parserへ移し、goldmarkのdomain/email scan、trigger boundary、backslash cutoff、trailing punctuation/unmatched `)`/entity-like suffixのtrim順へ寄せた。HTTP(S)/FTP autolinkも同じscannerを使う。upstreamの `autolinksExtension()` にはtrailing punctuationやprotocolを細かく制御するhookがないためapp側へ置き、将来upstreamが拡張pointを出したら差し替えたい。2026-12-11の実ブラウザ検証では、`(www.example.com/x.)`の句読点外し、`&hl;`のentity-like suffix外し、strong内のtrailing `~`外し、`ftp://` link化、apostrophe込みURLがproduction bundleのissue detailで確認できた。consoleの404はfaviconだけだった。raw HTMLは `allowHtml` をparserにHTML nodeを認識させる目的だけで有効化し、`omitRawHtml` transformがrender前に `html`/`inlineHtml` nodeを再帰的に除去する。このtransformを外すと `dangerouslySetInnerHTML` 経路が開くので、両者は分けて考えない。alert iconはalert outer `div`/`details` をcustom component化し、最初のtitle elementへgoldmark-alert相当のinline SVG pathを挿入する。`@tanstack/markdown` が内部で足す `markdown-alert-content` divはCSS/semantic役割がなくgoldmark-alertには無いので、custom `div` componentではfragmentへ潰す。これでalert bodyはgoldmarkと同じく `.markdown-alert` 直下へ出る。wrapper除去でmargin collapseが変わりreference screenshotの高さは251pxから239pxへ変わったが、これはextra wrapper由来の差だったためreferenceを更新した。editor/preview自体は表示本体と同一rendererなので、これらの差はpreview専用の差ではなくInertia表示全体の差である。

2026-12-12のautolink inventoryはgoldmark v2.1.16 `extension/testdata/linkify.txt` の24件をReact outputと見比べた。修正前の差は1文字TLD email（case 10）、scheme中の`>`（case 13）、escaped punctuation前のbackslash cutoff（case 24）で、scanner化で埋めた。case 19の`<br>`差はzatudan側のintentional hardwrapで、autolink自体は一致する。case 13はDOM serialization上`>`がgoldmarkの`%3E`とは違うが、解釈されるURLは同じ。同じ日の後半にはcase 21の`&amp;` subcaseを小さい`entityReferences` inline parserで埋め、さらにnamed referenceをbrowser HTML5 tableへ広げた。`\&amp;`を再decodeしないよう、escaped openerを失う`transformInline`ではなくraw sourceを見る`inlineParser`へ置いた。これでlink境界外へ出た`&amp;`はgoldmarkどおりvisible textでは`&`になり、`\&amp;`はliteral `&amp;`のまま、`\\&amp;`はbackslash付きで後続entityだけdecodeされることをcomponent testで固定した。本文textのfull HTML5 named entity table（例: `&copy;` / `&nbsp;`）はbrowser decoderで対象に入ったが、link destination、image alt text内のentityは対象外である。image altはTanStack parserがextensionなしのoptionsでlabelをparseするため、probeでもattribute valueにraw spelling `a &amp; b`が残った。

2026-12-12にlink destination / image alt / title側を再評価した。goldmarkはattribute内entityをbackslash escapeと区別しながらdecodeし、URLをserialize/sanitizeする。例えば `[x](https://example.com/?a=1&amp;b=2)` はbrowser DOM上 `?a=1&b=2` だが、`[x](https://example.com/\&amp;)` はliteral `&amp;` としてHTML attribute上`&amp;amp;`になる。`https&#58;//example.com/`は`https://example.com/`へdecodeされ、`javascript&#58;alert(1)`はdecode後のdangerous schemeとして空`href`へ落ちる。`&copy;`のようなfull HTML5 entityもURLではUTF-8 percent-encodingされる。一方 `@tanstack/markdown` 1.2.1のASTはhref/src/title/altにraw spellingを残し、ReactのDOM property経由では`&amp;`が文字列として残る。`parseDestination`はhrefだけbackslash escapeを先に剥がすため、post-processで`&amp;`をdecodeするとescaped `\&amp;`まで誤ってdecodeしてしまう。image altもlabel parseでextension optionsが落ち、core parserがescapeを潰したplain textだけが残る。titleは逆にbackslash unescape自体が残る差もある。したがってAST後のapp側decodeはescaped entityを壊すので実装しない。必要なupstream境界は、destination/alt/titleのentity decodeをescape解決前のraw source semanticsでparser本体へ入れ、URL decode後にsanitizeまで実行すること、およびimage label parseへ通常のinline options/extensionsを通すことである。

full HTML5 tableは2026-12-12に再評価した。goldmark側のtableは2124 entriesでgenerated Go source約68KB、npmの`entities` packageはunpacked約328KB、`he`でも約142KBある。`entities`を入れた試行では`MarkdownEditor` chunkがminified +32.00kB / gzip +20.64kB増えたため不採用とした。代わりに本文textのnamed referenceだけ、遅延生成した単一`textarea`へ厳密なcandidateだけを入れてbrowser HTML5 tableへ委譲する。candidate regexpはsemicolon終端のalphanumeric referenceだけを通すので、decoderへ`<`/`>`やmarkup文字列は入らない。ただしbrowser parserはlegacy semicolonless entityをprefix matchingするため、`&notit;`はそのままでは`¬it;`へ部分decodeされる。prototypeではdecoded textにsemicolonが残った場合をprefix消费による失敗とみなしてliteralへ戻し、唯一strict entityとして`;`へdecodeされる`&semi;`だけ例外にする。この判定はHTML5 tableで`;`を値に持つstrict entityが`semi;`だけという現行仕様依存である。追加dependencyなしで`&copy;` / `&nbsp;` / `&NotEqualTilde;` / `&CounterClockwiseContourIntegral;` / `&semi;`をgoldmarkへ揃え、`&notit;` / `&copyx;` / semicolonless `&copy`はliteralのままにできた。bundle差はproduction buildのapp entryでminified +0.17kB / gzip +0.02kB程度、`MarkdownEditor` chunk自体はminified差なし/gzip差0.01kB程度だった。CSR-only/browser parser依存であり、Trusted Typesを`require-trusted-types-for 'script'`で強制する環境やSSR/nonbrowser rendererではこの方法は使えない。その場合はgenerated tableをapp側へ入れるより、upstream parserへstrict entity hookを持たせる境界を再評価する。production実ブラウザでは`&nbsp;`がU+00A0、`&NotEqualTilde;`がU+2242+U+0338、numeric `&#x80;`がU+0080のままeuro remapされないこと、escaped `\&copy;`がliteral `&copy;`になることをconsole/CSP errorなしで確認した。link destination、image alt text/title内entityは依然として対象外である。

linkify inventory自体の残差はunderscore emphasisだけである。`_a@b.c_`はgoldmarkではlink化しないのにReactではemphasis内linkになる。inline parserがemphasis inner sourceを再帰的に見るため、閉じunderscoreによるemail invalidation contextを失うparser-order差である。ASTにはdelimiter種別やsource位置が残らず、outer emphasis parserにはextension hookがないため、local extensionでは修復できない。upstreamがemphasis recursionへdelimiter contextを渡すか、linkifyをemphasisより前へ置く拡張pointを持たない限り、forkやinline parser複製なしには埋められない。追加probeの`*a@b.c*`、`~a@b.c~`、`+a@b.c`、`!a@b.c`はgoldmarkと一致した。

### SSE invalidation

SSE eventは内容ではなくhintとして扱い、Inertia partial reloadでpropsを取り直す。初版は常時接続だったが、現在はhidden tabでcloseし、visible復帰時とreconnect時にinvalidateする。実際のhidden tabを使うE2Eでは、issue詳細でhidden化中に別tabで投稿したcommentが復帰時に手動reloadなしで出現し、issue listでもhidden化中に作られたissueが復帰時に出現した。server logではhidden化時の `/events` 切断（499）と復帰後の再接続が確認でき、invalidation loopや重複commentはなかった。

このpartial reloadをまたいで、開いていた `<details>`（comment hide menu）と未送信comment draftは保持された。`<details>` はReact propsで `open` を制御していないためreconciliationでDOM stateが残る。draftはlocalStorage復元だけでなく、開いているeditor componentのin-memory stateも残る。ただしlocalStorage draft keyはbrowser内で共有されるため、別tabで同じformを開くとdraftがprefillされ、片方のtabで投稿成功するとlocalStorage上のdraftは消える。開いている他tabのin-memory textは残るので実害は限定的だが、multi-tab editingの意味論としては覚えておく。

live regionはReact rootの外にsingletonの `aria-live="polite"` / `aria-atomic="true"` nodeを作り、100ms遅延で最新messageだけを書く。issue detailのSSE decisionはevent kindごとに分け、edit/statusではreload成功後に `JSEntityUpdated`、現在のcommentsに無いtargetを持つcomment eventでは `JSNewComment` をannounceする。comment edit/hideは同じ `comment` event kindなので、targetが既存commentならannounceしない。removeはsilentである。resync eventはkindを持たないため、issue detailでは `{issue, comments}` snapshotが変わった時だけfallbackをannounceする。2026-12-12にはraw before/after snapshotを渡す `messageForChange` comparatorを足し、afterにだけ存在するcomment IDがあれば `JSNewComment` へ復元し、それ以外は従来どおり `JSEntityUpdated` へ落とすようにした。new comment IDの比較は安全に推定できるが、comment edit/hide/removeやstatus/editとの混在変更まではkindへ分解しない。mixed changesは1回のannouncementへ潰れる。他人がissue自体を削除した時はpartial reloadせずSSEをcloseし、classicに近いinline `role="alert"` card（`JSNounDeleted` + issue list link）を出す。これをreloadすると削除済みissueの404 HTMLがInertia error modalへ入るため、delete eventだけはreloadしないことが重要である。

issue listとworkspace indexでもclassic fragment clientの `Updated.` に揃えた。SSE eventだけではvisibleな結果が変わるか分からないため、reload開始直前に該当props（issue listは `issues`/`pagination`/`filter`/`labels`、workspace indexは `workspaces`、issue detailは `issue`/`comments`）をsnapshotし、reload成功後のpropsとstable serializationで比較する。変わった時だけsingleton polite live regionへ `JSUpdated` / `JSEntityUpdated` をannounceする。event kindから決めたannouncementがあるreloadではsnapshot fallbackを出さず、同じ `Issue updated.` のtrailing-space付き重複announcementを避ける。これによりbody-only editやfilter外issue editではannounceせず、reconnect resyncで実際に変化があればannounceできる。2026-12-11の実ブラウザ検証では、可視issue title editとworkspace issue count更新では日本語 `更新しました。` が1回だけ出て、body-only editとfilter外title editでは出なかった。2026-12-12のhidden tab検証では、mutationなしのhide/showでissue detail live regionは空のまま、hidden中の外部close後のforeground resyncではexact 1回だけ `Issue updated.` が出た。comparator追加後のproduction検証では、hidden中の外部comment追加でcommentが描画されexact 1回だけ `New comment.` が出て、外部closeでは `Issue updated.` が1回・`New comment.` が0回だった。console/CSP errorはなかった。

自分のcomment投稿はSSE側のannounceに任せず、Inertia visitのcreate redirectだけ session flash `notice` を乗せる。shared propsの `notice` を `AppLayout` が一度だけannounceし、visualには出さない。これによりfragment redirect後も `Comment posted.` / `コメントを投稿しました。` が読み上げられ、reload後は繰り返さない。`status` はerror用の赤いinline alertなので成功noticeへ流用しない。

### clipboard copy feedback

issue detailの `Copy as markdown` は、classicの `.copy-tip` / `role="status"` feedbackをReact componentで再実装した。`.copy-tip` はopacityで消すだけなのでaccessibility treeに残り、visible feedbackとlive regionを1要素で兼ねられる。feedback中はbuttonをdisableせず、2秒後にstate属性とtextを清める。繰り返し同じmessageを出す時はVoiceOverが読み飛ばさないようno-break spaceを足す。

fetchしたmarkdownのwriteでは、単に `await fetch` 後に `writeText` するとSafari系ではuser activationが切れやすい。そのためClipboard APIが `ClipboardItem` を持つ環境では、click handler内でpromiseを受け取る `ClipboardItem` へfetch promiseを渡す。失敗時だけ通常の `writeText` 経路へ落とし、さらに拒否された場合はdeprecatedな `execCommand("copy")` を最後のfallbackにする。fallbackではtemporary textarea選択でfocusが動くため、失敗しても元のfocusを戻す。

実ブラウザでは英語 `Copied`、日本語 `コピーしました` がvisible tipへ出て約2秒で消え、buttonはenabledのままだった。clipboard read permissionを許可した上で実際のclipboard contentが `# <title>` 始まりのmarkdown exportになったことを確認した。copyはasyncなのでclick直後の同期DOMにはtipが出ず、write解決後にfeedbackが出る。

comment permalink copyも同じ `CopyButton` で復元した。copy対象はcurrent locationではなくserver生成のcanonical issue detail URLへ `#comment-N` を付けたもので、validation失敗後のPOST-only URLをcopyしないclassic semanticsを保つ。classicは `aria-label` で個別名を付けるが、React側はvisible textと矛盾するaria-labelを避け、`PermalinkPost` のvisually-hidden suffixで `copy link (comment N)` のaccessible nameにする。実ブラウザではhover reveal、英語 `Copied`、日本語 `リンクをコピー` / `コピーしました`、clipboardのcanonical URL、重複buttonのdistinct nameを確認した。

### visual toast

session flash `notice` はvisual toastとしても出す。React側もclassicと同じく `popover="manual"`、named `role="region"`、Close button、`--toast-lift` stacking、8秒のtimed dismissal、focus中はdismiss延期、Close後は次toastまたは元focusへ戻す。発表は `document.ariaNotify` があればそちら、なければsingleton polite live regionへfallbackし、toast自体をlive regionにはしない。

Inertiaではredirect後のpage propsが同じcomponentへ留まるため、`notice` 文字列だけをReact effect依存にすると連続投稿で `"Comment posted."` → `"Comment posted."` のままeffectが再発火しない。そのためmutation側ではflash `notice_id` も一意に発行し、Reactは最後に表示したIDだけをrefで追う。`noticeId` が変われば同じ文言でもtoastを出し、同一propsの再renderでは重複表示しない。

実ブラウザでは英語 `Comment posted.` / Close、日本語 `コメントを投稿しました。` / `閉じる`、focusしていない時の自動消滅、focus中は消えないこと、keyboardでCloseすると直前のcomment textareaへfocusが戻ることを確認した。同一SPA session内の連続投稿でも1投稿につき1件のtoastが出る。

issue close/reopenとcomment hide/unhideもclassic partial-submitの文言でflash noticeを出す。statusのようにfragmentを持たないredirectは303 `Location` のままInertia clientが処理し、comment hide/unhideのようなfragment付きredirectは409 `X-Inertia-Redirect` になる。実ブラウザでは英語 `Issue closed.` / `Issue reopened.` / `Comment hidden.` / `Comment restored.`、日本語 `イシューをクローズしました。` / `コメントを非表示にしました。` を確認し、連続mutationでも1回につき1件だけ出た。status mutationのSSE dedupは2026-12-12に2秒window heuristicからcausation tokenへ置き換えた。issue detailのstatus `<Form>` はissue id/statusごとのrandom tokenをhidden `cause`として送り、serverはnullable `changes.cause`へmutationと同じtransactionで保存し、SSE JSONへ返す。Reactは同じissue targetのSSE `status` eventの`cause`が自分のsubmit tokenとexact一致する時だけannouncementを抑制し、partial reload自体は止めない。tokenはactor identityやauthenticationではなく、同じbrowser tab内のecho correlation専用である。zatu CLIやclassic/internal store mutationは`cause`を付けないためexternalとしてannounceされる。production実ブラウザでは、自分のReopenでvisual toastとbadge/button更新がありpolite live regionへ `Issue updated.` が残らず、その約17ms後にexternal processの `zatu issue close` を入れたcritical raceではlive region mutationが `Issue updated.` を記録し、final stateもexternal closeへ収束した。changes tableでもown detail/list rowsへ同じUUID、zatu rowsへNULLが入った。このrace検証はfixed sleepではexternal commitが先へ逆転したため、read-only commit watcherで自分のmutation commitを検知してからexternal mutationを打つ必要がある。同じissueを2つの同時可視windowで開いた検証では、両windowのhidden `cause`が別tokenで、submit元Aだけlive regionがsilentになり、Bはvisual toastなしでbadge/buttonがreloadされ `Issue updated.` がannounceされた。ordinary background tabではEventSourceがhidden中に切れるため、 foreground復帰後は最新stateへreloadするが、元のstatus eventではなくreconnect invalidation/resyncとして扱われ、live regionはsilentだった。これはvisibility designと整合する。現状のmetadataはissue statusだけで、comment edit/hide/removeや他resourceには広げていない。


### auth pages

login/registerのGETだけ `inertia.Render` へ切り替え、POST action、session login/logout、validation、safe `next` redirectは既存handlerを再利用する。page propsは `next`、old inputの `input.name` / `input.remember`、action/switch URL、localized `pageMessages` で、passwordはserverから再投入しない。Inertia modeではauth GET/POST routeにも `inertiaexp.Middleware` を付け、validation redirect-backを `errors` shared propsとして返せるようにする。

実ブラウザでは、誤認証時のlocalized errorがname fieldへ出ること、passwordがserver再populateされないこと、demo/demo login後にsafe `next` へ着地してheaderが `@demo` になること、login⇄register switch linkで `next` が保たれること、重複name/短いpasswordが正しいfieldへ同時表示されること、一意user登録で即loginできること、auth page上のlocale切替、no console/CSP violationを確認した。feature testはpage propsに加え、register duplicate-nameとlogin failureがshared `errors.name` + old `input.name` を返すことをassertする。

auth page自身のheaderリンクでは `next` が `/login?next=...` を内包して再帰的に深くなる。これはclassic layoutも `currentPath` をそのまま使う既存挙動で、Inertia化による regressionではない。不要なネストを潰すならauth pageでは自分自身を `next` にしない方針を別途決める。


### workspace pages

workspaces index/new/deleteのGETだけ `inertia.Render` へ切り替え、作成・削除POSTは既存handlerを再利用する。indexは `/workspaces/events` をSSE hintとして使い、fragment fetchではなく `workspaces` / `workspace` propsのpartial reloadで一覧を更新する。delete confirmation pageではlocalizedな `DeleteWorkspaceDHTML` をserver側でargs escaping付きにformatし、Reactはそのtrusted HTMLを描画する。slugはworkspace slug制約があるとはいえ、user dataをHTMLへ入れる経路なので escapingを省略しない。

last workspace削除だけはclassicが422 confirmation pageを直接返すため、そのままではInertia visitのerror UXにならない。Inertia requestではdelete pageへredirect-backし、`errors.workspace` に `DeleteLastWorkspace` を入れる。classic/non-Inertia callerでは従来どおり422を返す。

old inputにはoptional fieldでもkeyだけ存在して値がnilになることがある。`fmt.Sprint(nil)` は `<nil>` なので、React propsへ渡す前にnilを空文字へ正規化する。これを直す前はvalidation後のname/descriptionに `<nil>` が表示され、browser検証でもレイアウトずれを誘発した。現在は重複slug、invalid slug format、empty optional fieldsでold input復元とlocalized inline errorを確認済み。invalid slug formatは `noValidate` を付けているためbrowser pattern validationではなくserver validationへ到達する。

実ブラウザでは、workspace indexの表示、create成功後のworkspace issues遷移、別tab indexのSSE resync、cancel、delete confirmのbold slug/counts、delete成功後のindex redirect、last workspace inline error、locale切替、no console/CSP violationを確認した。一時「error後のsubmit clickが無反応」に見えたが、修正後のDOM計測ではbutton/inert/validityに異常がなく2回ともclick成功した。旧観測は `<nil>` 表示を含む旧layout上のclick座標ずれだった可能性が高く、現在はproduct defectとして再現しない。




### CSRF mismatch / page expired

Inertia visitでの `middleware.ErrCSRFTokenMismatch` だけは、`apperror.Render` でbuilt-in 403 error pageへ進ませず、303 redirect-back + localized flash `status` + `WithInput` へ変換する。shared propsにはnullable `status` を載せ、`AppLayout` がmain先頭に `role="alert"` のinline noticeとして描画する。non-Inertia callerは従来どおり403のままである。

`WithInput` だけではissue formへ値は戻らない。Inertiaのissue create/edit GETは `title` / `body` / `label_id` / `version` のold inputを明示的にpropsへ写す。これでCSRF redirect-back後だけでなく、通常のvalidation redirect-backでも入力値が復元される。実ブラウザ検証ではredirect-back後の赤いinline alert、title/body復元、選択labelのchecked復元、built-in 403 modal非表示を確認した。feature testはEnglish/Japaneseのflash message、input/label復元、non-Inertia 403をassertする。

重要な到達性の注意として、現行Chromeのsame-origin POSTではcookie内の `XSRF-TOKEN` を破壊してもmismatchにならなかった。frameworkのCSRF middlewareは `Sec-Fetch-Site: same-origin` を見てtoken検証自体をskipするため、モダンブラウザの通常フォーム送信ではこの経路へほぼ到達しない。fetch-metadata非対応ブラウザ、非ブラウザclient、またはtestのように `Sec-Fetch-Site: cross-site` を明示したrequestに限られる。実ブラウザ検証もcurlでmismatchを起こしてflash/sessionを作り、そのsessionをheaded browserへ移植して描画を確認した。したがってこれは日常のbrowser recoveryというより、Inertia clientへ403 modalを見せないためのdefense-in-depth/protocol parityと位置づける。

### deployment / artifact bundle

現状のInertia production deploy unitはbinary単体ではなく、binary + `public/build`。最低限の流れは次。

```sh
npm install
npm run build
go build -o zatudan ./cmd/zatudan
# artifact bundle例:
#   zatudan
#   public/build/manifest.json
#   public/build/assets/...
```

binaryは起動directory（または `APP_BASE_PATH`）の `public/build` を見る。framework docsどおり、productionではmanifest cacheが効くため `npm run build` 後はserver restartが必要。rolling deployでは旧processが残る間は旧hashed assetも消さない。asset version mismatch時の409/full reloadはprotocolの自己修復であって、atomic deployの代替ではない。

2026-12-11の検証では、binaryだけを空directoryへ置くと `GET /w/default/issues` が200で返ってもheadに `<!-- Vite manifest not found -->` が入り、module scriptが出ず `/build/assets/...` は404だった。CSR-onlyなのでbrowser上はinert pageになる。deploy verificationではHTTP 200だけでなく、root HTMLに `/build/assets/*.js` のscript tagとmanifest versionがあること、実際のasset URLが200であることを見る。

`/build` handlerはdisk-backed assetを初回requestで読み込み、gzip bodyとidentity/gzip別ETagをcacheする。`/build/assets/` だけimmutable cacheを付け、manifestなどhashなしfileには付けない。gzipはcompressed bytesがidentityより小さい時だけ使い、1 byte級のassetでは余計に膨らむ `Content-Encoding: gzip` を避ける。`Accept-Encoding: gzip` にはprecompressed bytesと `Vary: Accept-Encoding` を返し、encoding別ETagのconditional GETは304になる。HEADとbyte rangeは `http.ServeContent` へ委譲し、identity representationで206/Content-Rangeを返す。file open/statはGo 1.24+の `os.Root` 経由なので、`..` segmentやsymlinkによるroot外escape、directory/device/FIFOなどのnon-regular fileは404へ落とす。root内relative symlinkは通る。`/build/assets/`配下はcontent-hash filenameのimmutable artifactとしてcacheし、manifestなどそれ以外のfileはrequestごとに読み直す。したがってsame-size replacementのcache invalidationはmodtime+sizeへ依存しない。immutable cacheはper-request statも省き、rolling deploy中に旧artifact fileが消えても既存processは配信を続けられる。release directoryごとのatomic symlink swapでは、`os.Root`が最初のopenで旧targetへpinされることをunit testで固定した。長寿命processはswap後も旧manifest/assetを読み、新processだけが新releaseを読む。これはmanifest cacheによりどのみちserver restartが必要な現行運用と矛盾しないが、 rolling deployでは旧process drain中に旧release directoryを消さないことが前提になる。2026-12-11の実サーバ測定ではentry JSはidentity 359,024 bytes、gzip 109,936 bytesで約69%減だった。cold-startかつ `public/hot` なしの実ブラウザでも `/build/assets` 経由でissue list/detailが描画され、console/CSP errorはなかった。encoding間でETagを共有しないため、gzip cacheのvalidatorをidentity requestへ送ってもfalse 304にはならない。reverse proxy圧縮がない単独運用での初回transfer差はほぼ解消した。embed化はasset bytesだけでなくmanifest/tag/version resolutionも必要なので、prototypeでは実装しない。単一binaryが必須ならframework upstreamのFS-backed Vite buildとして扱う。

2026-12-12のupstream評価では、repoが使うgo.laravel.com v0.3.0と `laravel/go-framework` 0.x HEAD `2fa02c2` の `vite/vite.go` は同一だった。`vite.Vite` は `PublicDir string` / `HotFile` pathを持ち、`Tags` / `Asset` / `ManifestHash` が `os.Stat` / `os.ReadFile` でmanifestを読む。Inertia middlewareのdefault asset versionも `vite.From(r).ManifestHash()` なので、manifest/tag/version resolutionだけをzatudan側でembedへ差し替える拡張点はない。`Router.Static(dir string)` もdisk pathで、`web.File` が `os.Open` し、kernelのdirectory trailing slash判定も `os.Stat` である。一方、`Router.Assets(namespace, fs.FS)` はembed済みpackage assetsを `/vendor/<namespace>/` でserveする先例があるが、URLが `/vendor` 固定でcache bustingは `?id=`、Vite manifestの `/build/<hashed-file>` modelとは別物なので、そのまま流用する対象ではない。2026-12-12時点でopenな [upstream PR #486](https://github.com/laravel/go-framework/pull/486) は `(*Vite).Build(dir)` で同じ `PublicDir` 配下の複数buildを読む提案であり、FS-backed designへ進むならchild buildへFSをどう伝えるかも一緒に決める必要がある。

upstreamへ返す最小設計はresolutionとservingを分けることである。resolution側は `vite.NewFS` または `Vite.Files fs.FS` のようなadditive APIで、manifest existence/read/statを `fs.Stat` / `fs.ReadFile` へ寄せ、disk modeは `os.DirFS(PublicDir)` 相当へ落とす。fs.FS pathはslashなので `filepath.Join` ではなく `path.Join` が必要である。embed FSはimmutableなのでproductionの `Cache=true` と相性がよい一方、modtime-based reloadは意味を持たない。dev `hot` fileはwritable disk前提なので、FS modeでは無効化するか明示的にdisk-onlyへ分離すべきである。特に `public` 全体を雑にembedすると `public/hot` がbinaryへ焼き込まれ、productionが古いdev server URLを指す危険がある。embed対象はbuild outputだけへ限定するか、release packagingでhotを確実に排除する必要がある。

serving側は `Router.StaticFS` のようなpublic全体の一般化ではなく、まず `/build` 専用のFS-backed handlerで足りる。zatudanではclassic `/static` がembed済みで、外部publicには `public/build` しかないため、このnarrow APIでsingle binary条件を満たせる。`Router.Assets`風に全bytesを読んで `bytes.Reader` でserveすればembed FSでもrange/HEAD/ETagを扱えるが、巨大assetではmemory/copy costがある。streamするなら、embed.FSのfileは `io.Seeker` を実装する一方でgenericな `fs.File` は保証しないため、seekable interfaceへ限定するか非seekable FSをbufferingへ落とすかを決める必要がある。gzip/encoding別ETag/`Vary`/immutable cache、non-regular file排除、symlink escapeの扱いはzatudanのdisk handlerがupstream quality barになる。ただしfs.FS経路でlexical traversalを防いでも、`os.DirFS` backed FSのsymlink escapeまではgenericには防げないため、disk modeの `os.Root` security semanticsとimmutable embed modeを混ぜないAPI説明が必要である。

repo-local adapterを今回も作らない判断は変わらない。upstream `vite` はmanifest schema、entry CSS/modulepreload順、SRI、dev hot、CSP nonce、`Asset`/`ManifestHash`を一体で所有しているので、zatudanがmanifest parserだけ写すとupstream改善から外れる。必要なのはserve用bytes hookだけではなく、frameworkが同じresolution結果をFSから計算できることである。`//go:embed` はcompile時にgenerated filesが必要で、package外のparent directoryを参照できないため、将来zatudan側で採用する時はembed可能なpackage内へbuild outputを出力するか、release時に `public/build` をembed用directoryへcopyする必要がある。これはupstream APIとは別のapplication packaging問題である。


### Vite dev server / HMR

production buildとは別に、Vite dev server経路も使える。最小の起動は次。

```sh
npm run dev:vite
ZATUDAN_FRONTEND=inertia APP_DEBUG=true tools/dev-server.sh start verify-vite
```

`npm run dev:vite` は `public/hot` を作り、frameworkの `vite` helperはそこへentry/module URLを向ける。`APP_DEBUG=true` ではhot fileをrequestごとに読むため、dev server停止後の次回app再起動はproduction buildへ戻りやすい。debug offではhot/manifestのcacheが効くので、Vite dev serverをappより先に起動し、停止・再開時はappも再起動する。production build/asset配信を検証したい時は、Vite dev serverを止めて `public/hot` が消えたことを確認してからappを起動する。`public/hot` がある状態でdebug offのappを起動すると、後からhot fileを消してもHTMLはVite dev serverを指し続け、`/build/assets` の検証にならない（2026-12-11再現）。`public/hot` は生成物なのでgitへ入れない。Vite dev serverの正常終了時には削除される。

dev server利用時だけCSPを緩める。`viteReactRefresh` とdebug modeの `/_laravel/reload` listenerはinline module scriptなのでrequestごとのnonceをcontextへ入れ、framework生成tagへ付ける。Viteのmodule graphとHMR websocketは別origin/別schemeなので、`http://localhost:5173` をscript/style/connect sourceへ、`ws://localhost:5173` をconnect sourceへ加える。`public/hot` がないresponseではproduction CSPを変えない。custom hostやhttps dev serverを使う場合はhot fileのURLがそのままCSP sourceになる。

2026-12-11の実ブラウザ検証では、issue一覧がdev server上のmoduleで完全描画され、14件のresourceが `localhost:5173` から読まれた。CSP violationとwebsocket failureはなく、`Issues/Index.tsx` の見出しへのprobe追加・復元の両方で手動reloadなしのFast Refreshを確認した。失敗は従来どおりbenignなfavicon 404だけだった。


### React component browser tests

go-spa版と同じvitest browser-mode patternを最小構成で入れた。`npm run test:components` はsystem Chromeを使うためPlaywright browser downloadは不要で、初回の2 test files / 2 testsは約2.1秒だった。visual reference追加後の3 test files / 8 testsでも約2.4秒だった。`vite-plus@1.8.0` がvitestとbrowser runner依存の多くを既に持っているため、direct追加は `vitest`、`@vitest/browser-playwright`、`vitest-browser-react`、`playwright` の4件で収まった。app build/checkの `vite.config.ts` とは分けて `vitest.config.ts` を使う。

初回実行で `@tanstack/markdown` 系のdependency optimizationがtest中reloadを起こした。安定させるため `vitest.config.ts` の `optimizeDeps.include` に `@tanstack/markdown/extensions/autolinks`、`@tanstack/markdown/extensions/callouts`、`@tanstack/markdown/react` を列挙する。新しい重い依存をcomponent testへ追加した時も同じ警告を見る。

`ConfirmDialog` はInertia `<Form>` を含むが、non-submitのrender/cancelだけならrouter mockなしで動いた。submitやInertia navigationまで検証する場合はrouter harnessかmodule mockが必要。`MarkdownEditor` は `useSharedProps()` がInertia page contextを要求するため、testでは `../../lib/page` だけmodule mockしてmessage fixtureを返す。previewはmock server endpointではなく、本物の `IssueMarkdown` rendererを通して確認できる。

locatorのaccessible nameはvisible textではなくaria-label優先。例えばPreview tabはvisible textが `Preview` でも `aria-label="Preview Body"` なので、`getByRole('tab', { name: 'Preview Body' })` を使う。

visual regressionも同じlaneへ最小導入した。`ConfirmDialog` とrepresentative markdown fixtureで `expect.element(...).toMatchScreenshot()` を使い、reference PNGをtest file横の `__screenshots__/` へcommitする。baseline更新は `npm run test:components:update`、mismatch時のactual/diffは `.vitest/attachments` へ出るので `.vitest/` はignoreする。CSSを見るtestは `resources/static/app.css` をimportしないとunstyledなDOMを撮る。fixture幅はtest iframe内に収める。Vitest browser UIの右側panelまで要素が伸びると、element screenshotにrunner UIが写り込む。今回はmarkdown fixtureを320px幅へ固定し、`allowedMismatchedPixelRatio: 0.001` で連続実行が安定した。

このvisual referenceはfixed fixtureのCSS regressionを小さく検出できるが、interactive gallery、propsを触るUI、app page単位のfixture indexを持たない。またpixel tolerance未満の小さな文字差はbehavior assertion側で担保する必要がある。したがってhomemade storybookの完全代替ではないが、「component behavior + minimal visual fixture」のfast loopとしては成立した。

### dev-only interactive fixture gallery

manualな反復確認用に、Vite dev server専用の `fixtures.html` を追加した。`npm run dev:vite` だけを起動し、`http://localhost:5173/fixtures.html` を開く。Go app server、DB、seed dataは不要で、hash navigationでMarkdown editor / Markdown renderer / Confirm dialogを切り替える。fixture内のvariantも `#markdown-editor/validation-error` のようなhashでdeep linkできる。production `npm run build` にはfixture entryもassetも含まれないことをmanifestと `public/build/assets` で確認した。hashなしまたは `#index` では全component fixture/variantへのdeep linkを並べるindexが開き、未知のfixture hashもindexへfall backする。

fixture entryはsyntheticなInertia `initialPage` を `<InertiaApp>` へ渡し、`messages` や `errors` のshared propsだけを最低限入れる。これにより `MarkdownEditor` のようなInertia page context依存componentをmodule mockなしでmanual確認できる。app全体のURLやauth stateを必要とするcomponentは、まだfixture propsへ明示的に写す必要がある。

HMRには2つ罠がある。entry moduleがexportを持たないとViteはself-accept境界を作れずfull reloadへ落ちる。またentryをそのまま再実行すると `createRoot()` を同じcontainerへ二重呼び出しする。`FixtureGallery` をexportし、React rootを `import.meta.hot.data` へcacheしてself-acceptすると、この両方を避けられる。export追加直後だけはmodule shape変更で一度reloadされるが、その後は `window` 上のmarkerが残ることを確認できる真のin-place HMRになった。

variant切替は小さなhash routerだけで足りた。editorのvalidation error、empty preview、rendererのalert matrix/hard wrap、Confirm dialogのwarning有無をmanual確認できる。variant切替時はcontrolled componentのstateが残らないよう、stageへ `key={fixture.id:variant.id}` を付けてremountする。draft keyはvariantごとに分けるか、state確認用variantでは省略する。同じkeyを使うとlocalStorage restoreがvariantの初期stateを覆して見える。

`pending-static` は `disabled` end stateの視覚確認だけだったが、動的なprocessingも小さく再現できた。`vite.config.ts` の `apply: 'serve'` pluginがdev-only `POST /fixtures-inertia?outcome=success|error` を約900ms遅延させる。当初はPOSTへ直接 `X-Inertia` JSON pageを返していたが、現在はone-timeなin-memory result tokenへfixed error bagを保持し、`303 Location: /fixtures.html?fixture-result=<id>` を返す。redirected GETは `x-inertia: true` を要求し、tokenをconsumeしてから最小限の `X-Inertia` JSON pageを返す。fixture側は実際の `<Form>` + `MarkdownEditor` を使うため、submit中のdisabled/label変化、`resetOnSuccess`、localStorage draft cleanup、`recentlySuccessful`、validation error時の入力保持と `aria-invalid` まで実HTTP越しに確認できる。production bundleやGo serverには影響しない。

303 redirect化は2026-12-12に実ブラウザとCDP network recordingで確認した。success/errorともPOSTがdirect 200ではなく303を返し、同じrequest chainがGET `fixture-result=<id>`の200 Inertia JSONへ進む。successでは `RESET-PROBE` がresetされ `Saved.` とevent相関が残り、validation errorでは `ERROR-PROBE` と `Body is required.` が残った。overlapping asyncでも独立したtokenが逆順にconsumeされ、interrupted syncではfirst slow POSTだけredirect GETへ進まずinterrupted outcomeが記録された。これはreal session/cookieの再現ではなく、Vite dev server process内Mapのone-time tokenである。server側validation logic自体もなく、error bagは `outcome=error` で固定、old inputはserver flashではなくInertia `<Form>` のclient state保持に依存する。実data mutationもない。abort/interruptionでredirect GETへ進まなかったtokenは残りうるが、dev-onlyなので32件capで捨てる。ConfirmDialogの `/fixtures.html?fixture-delete=1` endpointはfragment保持を優先するdirect synthetic responseのままであり、この303 harnessとは別の境界である。

このharnessでは `<Form options={{ preserveUrl: true }}>` が必要だった。fixture/variant位置は `#...` のclient-only stateで、server responseの `url` には乗らない。`preserveUrl` がないとsubmit後にInertiaがresponse URLへreplaceし、hashを落としてcopy-link/refresh時のvariant復元を壊す。fixture用のsynthetic page URLは実際のentry path `/fixtures.html` へ揃える。

protocol側の複製は遅延middlewareと最小page objectだけで実用上は小さい。ただしserver側validation logic、redirect、session/flash、real app integrationは検証しない。message catalogをfixture responseへ重複して書く必要がある点も小さい摩擦である。production側が `disabled={processing}` の単純配線なら見た目だけならstatic fixtureでも足りるが、reset/error/draft cleanupを含むライフサイクル確認にはlive harnessのほうが適している。

2026-12-12にはStorybook action loggingの最小代替として、stageのcapture phaseでDOM submit eventを記録するAction logを足した。entryにはmethod/action URL、submitter label、fixture/variant名を出し、最新8件だけを残す。実ブラウザではdelayed success formが `submit POST /fixtures-inertia?outcome=success by Save in Inertia processing / Delayed success`、confirm dialogがfragment付きfixture endpointへのsubmitとして記録され、Clearで空状態へ戻った。

その後processing fixtureへ明示的なcallback instrumentationを足し、DOM submit captureだけでは見えなかったInertia resultを同じlogへ記録するようにした。fixture render helper経由で `onSuccess` / `onError` を渡し、result entryはnewest-first log上で直前submit entryのIDを `for submit #N` として参照する。実ブラウザではsuccess 1回目が `#2 component success callback ... for submit #1`、success 2回目が `#4 ... for submit #3`、validation errorが `#6 component error callback (body) ... for submit #5`、ConfirmDialogがcallbackなしのsubmit entryだけになることを確認した。これはStorybook actionsのようなcomponent callback自動捕捉ではなく、fixtureごとにcallbackを明示配線する必要がある。相関もsingle active formのfixture harness内で直前submit IDを使う近似なので、複数formやoverlapping submissionのあるcomponentへは一般化しない。validation failureでnetworkへ行かなかったsubmit、非formのclick/callbackも追えない。なおConfirmDialog fixtureは当初 `/fixtures/delete` へPOSTしていたため、dev-only endpointを持たず実submitすると404 empty responseに対するblankな全画面Inertia error overlayが出た。その後、fixture側のactionを `/fixtures.html?fixture-delete=1#confirm-dialog/<variant>` へ変え、Vite middlewareが `url: /fixtures.html` と `preserveFragment: true` を返す小さいsynthetic endpointを足した。Inertia clientはrequest URLのfragmentをresponse URLへ戻すため、最終addressはsynthetic queryを残さず `#confirm-dialog/warning` / `#confirm-dialog/plain` に留まる。action logはfragment付きURLを記録し、falseなcallback resultは出ない。server側で実際にcomment/issueを消すわけではないため、response後もdialogとfixture dataは残る。これは実delete redirect後にcomponentがunmountされる実アプリとの意図的なfixture境界で、Cancelで正常に閉じることだけを確認する。

その後2026-12-12には、明示callback instrumentationをdocument-level Inertia eventによる自動相関へ置き換えた。stage captureで記録したsubmitを一旦pendingへ入れ、`inertia:before` の `detail.visit.id` へmapし、`inertia:success` / `inertia:error` の `detail.visitId` でexactに照合する。これによりfixture component側へ `onSuccess` / `onError` を配線しなくてもConfirmDialogのsynthetic deleteまでresultが記録できる。`overlapping-async` variantはslow success（`delay=1200`）とfast error（`delay=300`）を `async: true` で並べ、実ブラウザではsuccess submit `#3`・error submit `#4`の後にerror result `#5 ... for submit #4`、success result `#6 ... for submit #3`と到着逆転しても正しく相関した。罠として、submit cleanupを `queueMicrotask` にするとこのbrowser event経路ではcapture listenerとtarget/bubble listenerの間でmicrotaskが走り、`inertia:before` より先にpendingを消してしまった。`window.setTimeout(..., 0)` へ変えたところ通常submitとoverlapの相関が復帰した。この仕組みはdev-only fixtureには小さいが、`visit.id` のようなframework内部に近いevent detailへ依存する。programmatic Inertia visitはDOM submit captureを通らずinitiating componentは分からないが、before detailのmethod/urlからunattributed entryを補える。beforeが発火しなかったsubmitはtimeout cleanupで破棄する。non-async visitのinterruptionは `inertia:finish` の `detail.visit.id` と `interrupted` flagでexact相関できる。`interrupted-sync` variantはslow success（`delay=1200`）とfast error（`delay=300`）をasyncなしで並べ、実ブラウザでは `#3 inertia interrupted event ... for submit #1`、`#4 inertia error event (body) ... for submit #2` となり、interrupted first submitへsuccess resultが出ないことを確認した。`cancelled` flagも同じfinish経路で記録し、`onCancelToken`を使うprogrammatic cancelで検証した。一方、core implementation上 `inertia:networkError` のdetailは `{error}`、`inertia:httpException` のdetailは `{response}` だけでvisit idを持たない。XHR error/response objectにもvisit idがなく、event detailだけではoverlap時のexact相関はできない。ただしcurrent coreではfailure eventと対応finishが同じpromise chainで発火するため、event順序queueによるdev-only近似相関はできる。これはpublic contractではないframework internal ordering依存であり、将来的にawait/component loadやtransport実装がfinish前に別visit完了を挟むなら誤相関しうる。client-side validation failureでnetworkへ行かなかったsubmitと非form click/callbackも追えない。

programmatic visitについては同日に`programmatic-overlap` variantを追加して小さく埋めた。button click自体はDOM submit captureを通らないので、`inertia:before`にpending submitがない場合は`detail.visit.method`と`detail.visit.url`から`programmatic POST <url> in Programmatic visit / unattributed callback`というentryを作る。resultは通常formと同じvisit id mapでexactに照合できる。実ブラウザではslow successを`#1`、fast errorを`#2`として、完了逆転後も`#3 inertia error event (body) ... for submit #2`と`#4 inertia success event ... for submit #1`へ相関した。既存overlapping formのregressionでは`Programmatic visit`が0件で、実fixture/variant名のままだった。この方法はnetwork outcome相関には有効だが、click元button/component/callback名はevent detailに存在しないため追えない。またform submit handler内で手動`router.post`した場合はcapture済みformへ誤attributionしうる。非Inertia click/callbackやnetworkへ行かないclient-side validation failureも対象外である。

network/HTTP failureについても同日にdev-only endpointとevent順序queueを追加した。`outcome=network-error`は遅延後にrequest socketをdestroyし、`outcome=http-exception`はplain 500を返す。fixture listenerはcancelableな`inertia:networkError`/`inertia:httpException`を`preventDefault`してfull-screen error dialogやunhandled rejectionを抑え、failure kindだけをFIFO queueへ入れる。次の`inertia:finish`でqueue先頭をconsumeし、finish detailのvisit idでsubmitへ相関する。実ブラウザではslow success `#9`、fast validation error `#10`、network failure `#11`、HTTP 500 `#12`の4つをasync overlapさせ、完了逆転後も`#13 inertia error event (body) ... for submit #10`、`#14 inertia httpException event ... for submit #12`、`#15 inertia networkError event ... for submit #11`、`#16 inertia success event ... for submit #9`となった。blank error dialogやconsole error/unhandled rejectionも出なかった。これはevent detailへvisit idを足すupstream変更ではなく、current coreのevent→finish orderingへ依存するdev tooling heuristicである。特に`httpException`はresponse processing内のawaitやcomponent loadingが将来finish前に別visitの完了を挟めば誤相関しうるため、production一般解法にはしない。fixture内ではcancelable eventを抑止するため、実アプリのerror dialog/retry UX自体は別途検証が必要である。

cancelled outcomeも同日に`Cancellable slow visit`/`Cancel active visit`で検証した。programmatic visitの`onCancelToken`をrefへ保持し、1500ms success endpointへ進む最中にexplicit cancelしたところ、`#1 programmatic POST ...`に対してexactly 1件の`#2 inertia cancelled event ... for submit #1`だけが記録された。XHR abort由来の`networkError` duplicateやsuccess entryは出ず、その後のnetwork failureとHTTP 500もqueue混入なしで正しいsubmitへ相関した。一方、cancelと他のin-flight failureを同時に重ねた場合の順序は未検証で、failure-kind queueはあくまでcurrent-core ordering依存である。6 button化でfixture cardの外へはみ出したため、programmatic action rowだけdev fixture scopedに`flex-wrap: wrap`へ変えた。app共通`.form-actions`のright-aligned/cancel-first規約は変えていない。

form起因のcancelも同日に`cancel-form` variantで検証した。`<Form>`は`onCancelToken`をsubmit optionsへpass-throughするため、imperative ref経由の`cancel()`を使わなくてもform内のtype=button controlからactive visitをcancelできた。実ブラウザでは`CANCEL-PROBE`を入れてsubmitし、`#1 submit POST ... by Start slow save in Inertia processing / Cancelled form submit`に対してexactly 1件の`#2 inertia cancelled event in Inertia processing / Cancelled form submit for submit #1`だけが記録された。`success`/`networkError` duplicateはなく、cancel後にsubmit buttonはenabledな`Start slow save`へ戻り、successではないため本文はresetされず`CANCEL-PROBE`を保持した。これでcancelled outcomeはprogrammatic/formの両経路で再現できるが、cancelと他のin-flight failureを同時に重ねた順序は依然として未検証である。

同じく2026-12-12には、Storybook props controlsの最小代替としてvariantごとのtext control mechanismを足し、markdown rendererに `#markdown-renderer/free-form` を追加した。control値はgallery側でfixture/variant keyごとに保持し、variant renderへplain objectとして渡す。実ブラウザではinitial sourceがprefillされ、`CONTROL_PROBE **bold** www.control-example.com` 追記で描画結果へ即時反映され、alert matrixへ切り替えて戻っても編集値が残った。text controlはvisible labelを持つtextareaで、textarea resizingは残す。markdown sourceのような自由文字列には有効だが、これだけではStorybookのtyped controls全般を置き換えられない。

同日の後半には、boolean/select/numberのtyped controlを `#markdown-editor/typed-props` へ追加した。control metadataはtext/boolean/number/selectのdiscriminated unionとしてfixture側へ手動宣言し、galleryがtextarea、checkbox、spinbutton、selectを描画する。実ブラウザでは、validation error checkboxが `aria-invalid` とerror text、pending checkboxがdisabled Save、rows numberがeditor `rows=12`、target label selectがvisible labelとtablist aria-labelを `Comment` へ変えること、variantを往復してもcontrol値が残ることを確認した。number controlは空文字を一時的に許し、component側ではfallbackの7 rowsへ戻す。checkboxはinputの直後にlabelを置き、select/numberもvisible labelを持たせる。scalar propsのstate確認ではvariant複製を減らせるが、metadataとcomponent props型は結び付いておらず、render側で値を再narrowする必要がある。object/array/date/color control、component props型からの自動生成はないため、Storybook controlsの完全代替ではない。

その後2026-12-12には、typed/free-form controlにResetとshareable hash serializationを追加した。現在のvariantのnon-default control値だけが `#fixture/variant?rows=12&invalid=true` のようなhash内queryへ `URLSearchParams` encodingで載り、multiline textも `%0A` / `+` / percent-encodingを通してreload復元できる。booleanは `true|false`、numberはfinite numberと入力途中の空文字、selectは宣言済みoptionだけを復元し、不正値は捨てる。control編集は `history.replaceState` で現在entryへ canonical hashを書くため、1文字ごとのhash entryでbrowser historyを埋めない。gallery内のindex/sidebar/variant linkはtarget variantの保持値をhrefへ埋めるため、variantを往復しても値は残る。一方でhashchange時はURL queryをそのvariantのauthoritative stateとして扱うため、手動で `#markdown-editor/typed-props?invalid=true` へ行くと省略されたrows/selectはdefaultへ戻り、queryless hashは明示resetになる。Reset buttonはhelper buttonなので `type="button"` で、default値ではdisabledになる。実ブラウザではtyped propsのserialize/reload restore/reset/variant往復、partial shared URLで省略値がdefaultへ戻ること、free-form multiline sourceのrestoreを確認した。残る限界は、object/array/date/color controlがないこと、control外のcomponent state（dialog open、editor draft、action log）まではURLへ入らないこと、control編集自体はhistory entryを持たずback/forwardはfixture/variant移動単位になること、長いfree-form sourceはそのまま長いURLになることである。またrowsはhashとDOM attributeへ正しく出るが、現在のglobal `textarea { field-sizing: content; }` 下のChromeではtextarea高さの視覚差にはならない。これはserializationではなくfield-sizing採用済みの既存CSS挙動なので、rows controlはfallback/browser差のprops確認用と割り切る。

component props型からcontrolを自動生成する件も同日に評価した。TypeScriptの型はViteのtranspileで消え、runtimeのReact componentには残らない。`ts.transpileModule` probeでも `defaultValue: string` / `type FixtureControl` はemitted outputへ残らず、`invalid = false` のdestructuring defaultだけが残った。`react-docgen` / `react-docgen-typescript` も依存にないため、自動生成にはTypeScript compiler APIかdocgen系toolingによるbuild-time extraction、generated moduleかdev-only virtual module、生成結果とfixture metadataの一致確認が必要になる。今回のfixtureではinline object typeとdestructuring defaultから `invalid=false`、`pending=false`、`rows=7`、`targetLabel='Body'` 程度は機械的に読めるが、control化するpropの選択（`defaultValue`/`draftKey`/`outcome`はscenario inputでgallery controlではない）、表示title/order、min/max、textarea rows、select labels、`targetLabel` のようなopen-ended stringへどう選択肢を切るかは型に入っていない。free-form sourceの `rows=10` もUI metadataである。typed controlは現状4個だけなので、これらのmanual metadataを残したままcompiler plugin/generated artifactを追加するcostは、重複するscalar kind/defaultを減らすbenefitを上回る。key typoだけならnamed props typeとtype-level control machineryで一部防げるが、それでもUI metadataは生成されない。prototypeでは自動生成を実装せず、必要ならcustom extractorではなくreact-docgen/Storybook相当のtooling採用として再評価する。

さらに同日には、galleryのindex不足を小さく埋める `#index` を追加した。homemade storybookでpage fixture indexと呼んでいたものは、app page/render method単位のstoryとvariantを一覧し、deep link/gridから状態へ入る索引である。今回実装したのはその一部で、app page fixture自体は作らず、既存component fixture metadataから全variantのdeep link indexを生成する。hashなしでもindexが開き、未知hashもindexへfall backし、見出し構造はnav内のbrand textとmain内の単一h1へ揃えた。実ブラウザではindex初期表示、fixture/variant名付きのlink accessible name、`#markdown-editor/typed-props` のdirect deep link、未知hashのindex fallbackを確認した。app page fixture化はworkspace/auth/messages/URL/SSE propsをserver shapeへ合わせて複製する必要があり、Go feature testや実サーバ検証と重複する割に brittle なfixtureデータを増やすだけなので現時点では実装しない。component variant indexはあってもapp page fixture index、width切替、component props型連携はなく、variants grid/arrow key navigationも後述の評価では実装しない判断なので、homemade storybook indexの完全代替ではない。

同じindexへはその後、client-side filterを追加した。`<search>` landmark内にvisible labelを持つ `type="search"` inputを置き、fixture/variant titleとdescriptionをcase-insensitiveにtrimして照合する。fixture metadata自身がmatchした場合はそのfixtureの全variantを残し、variantだけがmatchした場合はmatchしたvariantだけへ絞る。count textはinputから `aria-describedby` で参照し、0件なら空状態メッセージを出す。実ブラウザでは初期4 groups/15 variants、`markdown`で2 groups/9 variants、mixed-case `TyPeD`で `Typed props controls` 1件、不可能な文字列でのempty message、clear後の全件復帰、filter後のfixture/variant deep link、Tab focusとvisible focus ringを確認した。

filter状態は続けて `#index?q=...` へ載せた。control serializationと同じく `URLSearchParams` encodingと `history.replaceState` を使い、1文字ごとのhash entryでbrowser historyを埋めない。hashchange時はURL queryをauthoritative stateとして扱うため、手動でqueryless `#index` へ戻すとfilterもresetされる。実ブラウザでは `markdown` typing後に `#index?q=markdown` になりhistory lengthが増えないこと、direct reload復元、mixed-case/space/multibyte `TyPeD テスト` の `#index?q=TyPeD+%E3%83%86%E3%82%B9%E3%83%88` encode/reload復元、clear時の `?q` 除去、filtered variant click後のback/forward、manual hash編集、direct `#markdown-editor/typed-props?rows=12` とのstate分離を確認した。filter入力自体はshare/back可能になったが、filter条件のkeystroke履歴は持たず、width切替は残る。variants gridとroving tabindex/arrow key navigationは後述のとおり実装しない判断にした。

variants gridとkeyboard navigationは2026-12-12に評価し、どちらも現時点では実装しない判断にした。現行indexはfixtureごとのheading、説明文、`<ul>`/`<li>`内のnative anchorで構成され、filter後もDOM順どおりにtop-to-bottomでTab移動できる。実ブラウザでもTab focusとvisible focus ringを確認済みで、native anchor自体にEnter activationがあるため追加のkeydown/keyup handlerは不要である。roving tabindexやarrow key navigationはtree/grid/tablistのようなcomposite widgetでは意味がある一方、ここではlink navigationを無理にcomposite widget roleへ変えるだけで、list/link semanticsと既存のfocus orderを複雑にするcostのほうが大きい。variants gridもbehaviorではなくvisual densityだけの差で、長いdescriptionを持つ15 variantsをmulti-columnへ並べると行間・読み順・filter後の空きをかえって追いにくくする。fixture galleryの評価目的はInertia protocolとcomponent state確認なので、density改善よりdeep link/filter/action logのほうが重要と判断した。今後app page fixture indexが増えて数十〜数百stateを scanningする必要が出たら、tree/gridとしてrole/keyboard interaction/focus managementを一体設計したうえで再評価する。

このpageはdirect Vite originで見るため、Go app経由のnonce CSPを検証する場ではない。CSP/SSE/Inertia navigationは従来どおり実サーバ検証が必要。fixture確認の直後にproduction buildを検証する時は、`npm run dev:vite` が残した `public/hot` を消してappを再起動し、loaded script URLが `/build/assets/...` であることを確認する。詳細は「Vite dev server / HMR」を参照。fixture galleryはURL persistence付きfilterを持つcomponent variant indexを持つがapp page fixture indexはなく、props controlもreset/hash serialization付きのscalarな手動宣言だけで、action loggingもdocument-level Inertia eventによるsuccess/error/interrupted相関、programmatic visitのunattributed outcome相関、current-core event ordering依存のnetwork/HTTP failure相関付きの最小代替なのでStorybook/homemade storybookの完全代替ではない。それでもalert matrixやerror/empty state、processing lifecycle、scalar propsの代表stateはvariant列挙とdev endpointで小さくcoverできた。役割分担としては、fixed visual referenceがCIでCSS regressionを止め、fixture galleryがmanualなHMR反復とrenderer/dialog/editor/form lifecycleの代表state確認を受け持つ。

### Go feature tests

`webtest` の `ReloadOnly` を使うと、browserなしでpartial reload protocolをassertできる。issue indexで `issues` だけ、issue detailで `comments` だけを要求し、他のpage propsが落ちることを確認した。shared `errors` は `Always` propなのでpartial reloadにも残る。validation/error bagはcomment version conflict、auth login/register、workspace create/last-deleteのtestでcoverしている。まだbrowserのstate保持そのものはGo testでは分からないため、draft/`<details>`/focusのようなDOM stateは実ブラウザ検証へ残す。

## 未検証・残件

最終比較は `inertia-rewrite.md` / `docs/ja/decisions.md` へ記録済み。評価を完遂する上での必須条件ではないが、次は残る小さいprotocol/開発経路の確認対象である。markdownの主要残差分は縮小済みで、現時点で未検証の必須項目はない。


## PR運用メモ

prototypeはPR #171へ継続的にcommitを積む。実装範囲が広がったらpush前にPR descriptionを更新し、descriptionが現在の差分と残件を説明しているか確認する。TODO.mdは1項目ずつに限定せず、依存の少ない残件は複数まとめて進めてよい。ただしcommitは意味単位で細かく分ける。
