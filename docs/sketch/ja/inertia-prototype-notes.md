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

- `node_modules/` と `public/build/` はcommitしない。両方ともignore済み。
- `public/build` は生成物。実サーバ検証前に `npm run build` を実行する。
- `package-lock.json` が変わった後は `npm install` を実行する。
- Vite dev server/HMR経路はまだ検証していない。まずproduction buildで確認する。
- Devinのrepo blueprintには条件付き `npm install` を入れる提案済み。反映されていないsessionでは手動で `npm install` する。

## 検証コマンド

Goとfrontendの両方を確認する。

```sh
go test ./...
go vet ./...
out="$(git ls-files '*.go' | xargs gofmt -l)" && test -z "$out"
npm run types:check
npm run check
npm run build
```

UI変更時は実ブラウザでも確認する。代表経路はissue一覧、詳細、作成、編集、status toggle、comment投稿、validation error、SSE更新。

## 実装上の注意

### `/build` assetは自動配信されない

zatudanではclassic fallbackが未知pathを握るため、`public/build` はframework skeletonの期待どおり自動では配信されない。`ZATUDAN_FRONTEND=inertia` の時だけ `GET /build/{path...}` を明示routeとして登録している。assetが404になる時は、起動flag忘れかbuild未実行を疑う。

### asset version mismatchの409は異常ではない

buildだけ更新した後など、Inertia asset versionが古いbrowser pageと合わない時は `409` + `X-Inertia-Location` になり、clientはfull reloadへ戻る。これはInertia protocolどおりである。deploy手順ではbuildとserver restartのずれとして現れることがある。

### validation errorのReact表示

classic templateにはbrowser validation前のpending error placeholderがあるが、Reactへそのまま持ち込まない。Reactではserverから来た `errors` がある時だけerror textを表示する。placeholderを写すと、comment成功後にresetされた空formまでserver errorのように見える。

完全に空のrequired inputはbrowser-native validationがnetwork前に止める。server-side validationを確認したい時は、空白だけのtitleなどbrowser validationは通るがserverでは弾かれる入力を使う。

### shared propsのnil user

匿名userをtyped nil mapに入れると `{}` としてserializeされ、React側でtruthyに見えることがあった。`auth.user` はnil interfaceとして返し、clientでは `null` として扱う。

### middleware scope

現状のprototypeでは `inertia.Middleware` をissue routes全体にかけている。GET pageだけでなくmutation、fragment、SSE endpointも含む。mutationのvalidation/errorにもmiddlewareが必要だが、fragment/SSEまで同じerror semanticsにするべきかは未整理である。error handlingを本格化する時は、GET page/mutationとfragment/SSEのscopeを分けるかを再検討する。

### fragment付きredirectの409

comment投稿後の `#comment-N` 付きredirectは、Inertia visit中に `409` + `X-Inertia-Location` へ変換される。network logで409が見えても、最終的に正しいfragmentへ着地していればprotocolどおりである。

### markdown renderer

`@tanstack/markdown` + custom extensionで、hard wrap、`#N` linkification、URL autolink、calloutは確認済み。raw HTML、`www.`/email autolink、alert icon、既存goldmark rendererとの細かい差はcorpus test未実施である。preview/editorを作る時は表示本体と同じclient rendererを使う。

### SSE invalidation

SSE eventは内容ではなくhintとして扱い、Inertia partial reloadでpropsを取り直す。初版は常時接続だったが、現在はhidden tabでcloseし、visible復帰時とreconnect時にinvalidateする。実際のhidden tabを使ったE2Eはまだ未確認。partial reload中のtextarea draftや `<details>` open stateの保持も未検証で、React reconciliationへの暗黙依存を前提にしない。

## 未検証・残件

- comment edit/hide/delete
- issue deleteの本格的なconfirm UI
- version conflictのReact表示
- Markdown editor/previewとdraft restore
- markdown corpus parity
- hidden tabそのもののE2E
- auth/workspace pagesのInertia化
- validation/partial reloadを含むGo feature testの厚み
- `public/build` を必要とするdeployment、embed化、単一binary復帰の是非

## PR運用メモ

prototypeはPR #171へ継続的にcommitを積む。実装範囲が広がったらpush前にPR descriptionを更新し、descriptionが現在の差分と残件を説明しているか確認する。TODO.mdは1項目ずつに限定せず、依存の少ない残件は複数まとめて進めてよい。ただしcommitは意味単位で細かく分ける。
