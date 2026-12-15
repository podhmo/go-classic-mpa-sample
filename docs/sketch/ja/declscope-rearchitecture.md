# declscope を使った Go リアーキテクチャ計画

調査日: 2026-12-13。対象は main `5b754c4` 相当、ツールは [mpyw/declscope](https://github.com/mpyw/declscope) v0.26.0。元の論点は [issue #183](https://github.com/podhmo/go-classic-mpa-sample/issues/183) の「goの掃除と整理」。先行調査として、minigo 側の実験記録 `podhmo/minigo` `docs/sketch/ja/experiment-declscope.md` も参照した。

## 結論を先に

1. declscope の `boundary` は「バグ件数」ではなく、**ファイル名と宣言の所有権が合っているか**の catalog として使う。このリポジトリでは production code で 385 件、test 込みで 438 件だった。件数そのものより、どの宣言がどの namespace から必要とされているかを見る。
2. 全面導入の第一歩として package を分割しない。declscope の前提どおり flat package を保ち、**共有基盤は shared と明示し、置き場所の悪い helper は正しい file/namespace へ移す**。大きな package split は import cycle と exported API の増加を招くので採らない。
3. `-fix` を全件適用しない。`-fix` は boundary を shared に広げる操作なので、所有権違いを直さず現状維持を宣言してしまう。今回はツールの報告を信じて、まずファイル位置とシンボル名を人間が調整し、本当に共有なものだけ `//declscope:shared` とする。
4. naming rule (`qualify`) は全体有効化しない。`Store` や HTTP handler の method が feature file に分かれる現行構造に機械的な prefix を付けると、`IssuesGetIssue` のような逆に読みにくい名前になる。ただし `body` / `author` / `parseTime` のように汎用すぎる局所名は、所有権を表す名前へ個別に直す。
5. 第一回の実施対象は `internal/export`・`internal/store`・`internal/gitrepo`・`internal/client`。小さく、かつ「feature 間をまたぐ helper」「実行基盤」「DTO 変換」という典型パターンを含む。`internal/api`・`internal/web`・`internal/cli` は第二回以降に route registration の所有権を含めて扱う。

## 調査結果

production code (`-test=false`) の boundary 件数:

| package | reported | 主な構造 |
|---|---:|---|
| `internal/web` | 195 | `web.go` / `render.go` の共有基盤と feature handler が相互参照 |
| `internal/api` | 84 | `api.go` の handler/DTO/write helper と各 resource handler が相互参照 |
| `internal/cli` | 56 | command registry / output helper / feature command が相互参照 |
| `internal/gitrepo` | 18 | git 実行基盤・validation・merge-tree parser・cache の所有権が混在 |
| `internal/client` | 16 | HTTP 基盤は shared でよいが、DTO 変換 helper が issue/label file に寄っている |
| `internal/store` | 11 | `Store.db` / SQL helper は共有基盤。一方 `commitTx` や `isUniqueViolation` の置き場所は所有者とずれている |
| `internal/export` | 5 | PR export が issue/discussion export の markdown helper を直接利用 |

test 込みでは 438 件。test 側の多くは `newTestStore` や fixture helper の共有なので、production の所有権を決めた後に fixture file へ寄せるか `shared` と明示する。第一回では production code を優先する。

## 採用する境界の考え方

declscope は exported/unexported の下に、package 内の file/namespace scope を追加する。ここでは次のように読む。

- **private**: その file/namespace だけが触る実装詳細。既定値なので注釈は不要
- **shared**: 同じ package の他 feature から使う内部基盤。`//declscope:shared` で意図を明示する
- **core**: package の中心になる型や public contract を持つ file。core に置くだけでは shared にはならない
- **explicit namespace**: 1 つの抽象が複数 file に分かれるときだけ `//declscope:namespace` で束ねる

重要なのは、shared を増やすこと自体は目的ではないこと。shared にするのは「この宣言は package 内の共通基盤である」と言えるものだけにし、feature 固有の helper が偶然他 feature から使われている場合は移動または命名で所有権を直す。

## 第一回の実施計画

### `internal/export`: markdown 表現 helper の所有権を分ける

現状は `pulls.go` が `markdown.go` の `body`・`oneLine`・`author`・`rfc3339`・`moderationSuffix` を使っている。これは PR export が issue/discussion export の private implementation に依存しているように見えるが、実体は markdown export 共通の表現 helper である。

- 共有 helper を `format.go` へ移す
- 汎用すぎる名前を markdown 出力の文脈が分かる名前へ変える
  - `body` → `writeMarkdownBody`
  - `oneLine` → `markdownOneLine`
  - `author` → `markdownAuthor`
  - `rfc3339` → `markdownRFC3339`
  - `moderationSuffix` → `markdownModerationSuffix`
- `labelNames` / `yesNo` は issue/discussion export だけが使うので `markdown.go` に残し、private のままにする

### `internal/store`: SQL 基盤と transaction 基盤を feature file から出す

現状の主要 crossing は次の2系統。

- `Store.db`、`scanner`、`checkAffected`、`checkVersionedAffected`、`nullID` などの SQL 基盤を各 feature file が使う
- `commitTx` が `changes.go` にありながら全 mutator から使われ、`isUniqueViolation` が `labels.go` にありながら `pulls.go` からも使われる

実施内容:

- SQL 共通 helper を `sql.go` に集める。`scanner` は `rowScanner`、`nullID` は `nullZeroID` に改名し、意味を所有者から読めるようにする。zero ID は `author_id` だけでなく `workspace_id` にも使うので、実装では author 名に寄せない
- nullable author columns の変換は `scanUser` ではなく `scanAuthor` とし、anonymous post に対応する意味を名前に出す
- `commitTx` を change notification の watcher から切り離し、transaction 基盤として `tx.go` へ移す
- `isUniqueViolation` を label 固有 helper から SQL 基盤へ移す
- `Store.db` は単一 `Store` 型に対する feature method 群の共通基盤なので、package 内 shared と明示する
- `scanModeration` / `setHidden` / `normalizePage` は file 名と意味が合っているため移動せず、cross-feature で使う意図だけ shared と明示する
- `newTestStore` や fixture 投入 helper は `fixture_test.go` に集め、test 専用の共有基盤として明示する

### `internal/gitrepo`: 実行・validation・merge-tree parsing・cache を分ける

現状は `gitrepo.go` が public contract、git 実行、env 整形、version parser を持ち、`ops.go` が validation helper、`merge.go` が merge-tree parserを持っている。実際の利用方向はそれぞれ複数 file にまたがる。

実施内容:

- git 実行基盤 (`gitResult`、`runGit`、`Repo.run`、`identityEnv` など) を `run.go` へ分け、shared な内部基盤として明示する
- ref/path/SHA validation を `validate.go` へ集め、`checkRevArg` は `validateRevArg`、`isHex` は `isHexObjectID` に改名する
- `parseVersion` は repository resolution だけが使うので `resolve.go` へ移し、`parseGitVersion` に改名する。対応する test も `resolve_test.go` 側へ寄せる
- `parseMergeTreeNames` は merge-tree output の parser として独立させ、merge / merge check の双方から使う shared helper にする
- pull pair cache は `cache.go` に閉じた implementation とし、key constructor と cache access method だけを shared にする。`Repo` が cache 型を保持する部分は shared、cache の mutex/list fields は private と明示する。当初は cache file と ops file を `//declscope:namespace` で束ねる案もあったが、実装時には cache の内部表現を隠す方を選んだ

### `internal/client`: wire DTO 変換を feature file から出す

現状は `discussions.go` や `pulls.go` が `issues.go` の `userFromDTO` / `moderationFromDTO` / `parseTime`、`labels.go` の `labelFromDTO` を使っている。これらは issue/label 固有ではなく API wire format の共通変換である。

実施内容:

- DTO 変換 helper を `dto.go` に集める
- `parseTime` は `parseAPITime` に改名し、wire format の時刻であることを名前に出す
- `Client` の HTTP 基盤 (`do`、`wsPath`、versioned request helper など) は feature method 群の共通基盤なので、package 内 shared と明示する
- plain text endpoint helper (`getText` / `getTextWithHeaders`) は pull 固有ではない transport なので `pulls.go` から `client.go` へ移す
- `requestOptions` は feature file から直接組み立てず、`doVersionedUnscopedEndpoint` など意味のある transport helper 越しに使う。option 型自体は `client.go` private に保つ

## 第一回の実施記録

実施後の production boundary は、対象4 package で 0 件になった。test 込みでも同じ4 packageでは 0 件である。一方 `internal/...` 全体では 335 件残り、内訳は `internal/api` 84・`internal/web` 195・`internal/cli` 56 で、当初の予定どおり第二回対象に集中している。調査時の 385 件から減った 50 件は、export 5・store 11・gitrepo 18・client 16 と一致する。

実装で計画から調整した点:

- `nullAuthorID` はやめ、`nullZeroID` にした。helper が author ID 以外の zero-as-NULL にも使われるため
- pull pair cache は cache/ops を同じ namespace に束ねる代わりに、cache の内部表現を `cache.go` へ閉じ込めた。shared は constructor/accessor と `Repo` の cache field に限定する
- `requestOptions` は shared にせず、unscoped/versioned endpoint helper を増やして feature file からの直接利用をなくした
- test 側は fixture helper を `fixture_test.go` へ集めた。`gitrepo` では version parser test を `resolve_test.go` へ移し、test helper は private `open` ではなく public `Resolve` 経由にした
- 例外的な `//declscope:ignore boundary` は `createPinThenCAS` 1か所だけ。これは concurrent pin update の race seam を white-box test から直接呼ぶためで、production 側の共有化ではなく test seam であることをコメントに残した

確認したコマンドは `go test ./...`、`go vet ./...`、`go vet -tags story ./...`、gofmt 差分なし、および次の production/test 込み declscope である。

```sh
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 -test=false \
  ./internal/export ./internal/store ./internal/gitrepo ./internal/client
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 \
  ./internal/export ./internal/store ./internal/gitrepo ./internal/client
```

## 第二回の実施記録

`internal/api`・`internal/cli`・`internal/web` の production boundary は 0 件になり、test 込みでも 0 件になった。第二回でも baseline は導入していない。残件を説明不能な例外として封印するのではなく、production 側の所有権と test fixture の置き場所を整理できたためである。

実施の中心は route/command registration の移動だった。composition root が個々の handler method を列挙する限り、feature file の private implementation が composition root から見える構造になり、所有権を個別注釈で誤魔化すことになる。そこで各 feature file が `registerXxxRoutes` または command entrypoint を持ち、`New` / `Run` はその入口だけを組み立てる形に変えた。

### `internal/api`

- `api.go` は `Store` contract と `New` の composition root に絞った
- `transport.go` に bearer auth、actor、method dispatch、JSON/error response、form/path/query helper を集め、file-level shared の transport 基盤とした
- `dto.go` に cross-resource の wire DTO 変換、`moderation.go` に moderation の wire shape と hide input を集めた
- issue/comment/discussion/pull/workspace/label の各 file が `routeTable` を返し、`api.go` は table を assemble するだけにした
- `resolveLabelIDs` は issue/discussion 双方から使う label 解決なので `labels.go` 側の shared seam とした
- `findDiscussionThread` / `findDiscussionComment` は comment moderation が必要とする discussion lookup なので、discussion 側の shared seam とした
- test の server/client helper は `fixture_test.go` に集めた

### `internal/cli`

- `cli.go` は `Backend` contract、process options、`Run` の dispatch/error mapping に絞った
- `runtime.go` に backend flags、local/remote backend selection、leaf parsing、positional ID/body input、label resolution、browser-open helper を集めた。ここは invocation runtime の共有基盤なので file-level shared とし、内部だけの `backendFlags.ws` は private で明示した
- leaf help の prose catalogと usage rendering を `help.go` に揃え、`parseLeaf` から使う2関数だけを shared にした
- `output.go` は JSON field selection、template rendering、wire view conversion、terminal color、browser openerを集める output 基盤として file-level shared にし、wrapper の内部実装だけ private override にした
- `issueCmd` / `discussionCmd` / `prCmd` などの command entrypoint だけを feature file の shared surface とした
- test の `run` / `localOptions` / `itoa` は `fixture_test.go` に集めた

### `internal/web`

- `web.go` は `Store` contract、server options、API/static/catch-all を含む composition root に絞った
- feature ごとの `registerXxxRoutes` を auth/preview/workspace/issue/comment/label/discussion/events/pulls の各 file に移した。root `/` と legacy redirect は workspace ownership なので `registerWorkspaceRoutes` に入れた
- `transport.go` に request path propagation、security headers、form parsing、error page、PRG redirect、markdown response、ID parsing を集めた
- `render.go` に embedded templates、template func map、typed renderer methods、fragment renderer、view formatting helper を集めた
- workspace scoping middleware を `scope.go` に分け、`scoped` / `scopedWithCounts` / `requireScope` / `workspaceError` を shared seam とした
- pagination modelと `parsePageQuery` を `pager.go` に集めた
- `parseSubID` は generic path input なので transport、`excerpt` / `isChecked` は view helper なので render、`navWorkspace` は workspace lookup なので workspaces へ移した
- page model は feature file に残し、renderer が受け取る型として shared を明示した。全 model を central file に寄せると feature の画面構造とデータ生成が離れすぎるため、この形を選んだ
- locale/message/markdown/pager はすでに shared infrastructure file だったため、cross-feature で使うものだけ shared を明示した
- `fakeStore` と HTTP test helpers を `fixture_test.go` に集めた。fakeStore は大きいが、test 全般が共有する in-memory `Store` implementation なので個々の feature test に置かない

確認したコマンドは第一回と同じ `go test ./...`、`go vet ./...`、`go vet -tags story ./...`、gofmt 差分なしに加えて、UI 構造を移したため `make test-storybook` も通した。declscope は production/test 込みの両方で 0 件だった。

```sh
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 -test=false \
  ./internal/api ./internal/cli ./internal/web
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 \
  ./internal/api ./internal/cli ./internal/web
```

## 第三回の実施記録: lint 導入と exportedness 整理

第二回終了時点で boundary は 0 件だったが、issue #183 の「lint として使う」観点では regression 防止と `shrink` の triage が残っていた。第三回ではその2つと、story tag 付き file の扱いを実施した。boundary そのものの残件があったわけではない。

### `shrink` / overexported の triage

`declscope shrink ./...` の結果を機械的には直さず、実際の利用形態で分けた。nested module (`example.com/test`) の build list が読めず automatic fix は最初から保留されたため、最終的な rename は手動で行った。

実際に unexport したもの:

- `internal/cli` の `Backend` / `TokenStore` を `backend` / `tokenStore` にした。`cmd/zatu` は `cli.Run` と `Options.Args` だけを使い、interface 自体を外から名指ししていなかった
- `Options` の stdout/stderr/stdin/env/browser/store factory seam と exit code を unexport した。外部から必要な起動入力は `Args` だけで、残りは package 内 test の injection seam だった
- `internal/web` の `Renderer` / `NewRenderer` / `NewRendererWithPulls` / `WithClock` を unexport した。利用側は同じ package の handler/test/story だけだった
- `internal/gitrepo` の `ErrBadPath` / `ErrNotMergeable` / `ErrUnsupported` / `ErrUnrelated` を unexport し、sentinel error を `errors.go` に集めた。`ErrBadRef` / `ErrConcurrentUpdate` は api/web が `errors.Is` で使うので exported のまま残った
- `internal/store` の body/label length limit を unexport した。外部は validation error の `Limit` を見ればよく、constant 自体を参照していなかった

残したもの:

- `prViewBundle` の exported field は `encoding/json` と `text/template` が reflection で読む。そのため unexport せず、type に理由つきの `//declscope:ignore overexported` を付けた
- `storetest.IssueFixture.FiltersIgnored` は story tag 付きの web contract test が宣言する fake capability なので、field に理由つきの ignore を付けた
- `Story*` 関数は `cmd/storybook` が minigo interpreter 経由で動的発掘する。`shrink` では static use が見えず story build では大量に報告されるため、`story_pages.go` だけ file-level の `//declscope:ignore overexported` にした

`shrink` は一回で終わらなかった。最初は `Options` の field や `Renderer` などが見え、それらを unexport すると次に `Backend` / `TokenStore` が報告された。exported surface を狭めると、その背後にいた exported type が初めて見える。このため shrink の triage は fix 済みかではなく、出力が 0 になるまで数回確認する必要がある。

### story tag file の扱い

v0.26.0 の `-tags` は deprecated で no effect だが、`GOFLAGS=-tags=story` を使えば story build configuration を解析できることが分かった。これを採用した。最初の story build では 15 件の boundary があり、通常 build で 0 件でも story tag 側の ownership は未検証だったことが確認できた。

主な対応は次のとおり。

- form error type と pull diff view の nested type を、page model の一部として shared にした
- `annotateDiffLines` は story が production と同じ presentation rule で fixture を作るため shared seam にした
- `markdown_linkify_story.go` の no-op implementation にも、通常 implementation と同じ shared を付けた
- `renderError` は story が直接 error page を render するため private override を外した
- `withClock` は storybook app mount から使う shared option にした
- `contract_story_test.go` を `story_pages_test.go` に rename した。`storyNow` / `newStoryStore` / `storyStore` field に shared を付けるのではなく、story fixture を test する file をその namespace へ置く方が正しかった

最後の rename は declscope らしい結果だった。test helper を shared に広げる前に、file 名と対象の関係を直すと注釈なしで境界が解消した。

### lint 実行の導入

`make check-declscope` を追加し、v0.26.0 pin のまま次の4本を実行するようにした。

```sh
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 shrink ./...
GOFLAGS=-tags=story go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 shrink ./...
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 ./...
GOFLAGS=-tags=story go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 ./...
```

これらは通常/story の両 configuration で shrink/boundary とも 0 件になった。`go test ./...`、`go vet ./...`、`go vet -tags story ./...`、gofmt、`make test-storybook` も通した。baseline は導入していない。

## 記事再読後の見直し（2026-12-15）

[declscope 記事](https://zenn.dev/yumemi_inc/articles/go-declscope-file-scoped-private)と v0.26.0 同梱 skill を読み直すと、当初の `qualify` 却下理由は作者の意図を一部取り違えていた。`qualify` は全メソッドに機械的な prefix を要求するルールではない。型と同じ namespace のメソッドは対象外で、型と別 namespace に置かれた外部メソッドだけを見る。また診断は「リネームしろ」ではなく「宣言名・ファイル名・namespace が同じ関心範囲を指しているか」を問うもので、答えは rename だけでなく file move、file rename、`//declscope:namespace`、`//declscope:core`、vocabulary のどれでもよい。

この観点で見ると、従来の配置には 2 つの不整合があった。

1. **複数形ファイル名と単数形ドメイン語のずれ**: `issues.go` / `pulls.go` / `discussions.go` などの既定 namespace は `issues` / `pulls` / `discussions` だが、識別子は `Issue` / `PullRequest` / `Discussion` のように単数形を使う。ファイルを大量 rename するより、production file と対応する `*_test.go` の両方に `//declscope:namespace issue` / `pull` / `discussion` のような論理名を書くほうがこのリポジトリには合う。`events.go` は `event`、`changes.go` は `change` として同じ方針にした。
2. **中心 contract と外部メソッドの関係が書かれていない**: `api.go` / `web.go` / `cli.go` / `client.go` / `store.go` は package の中心 contract なので `//declscope:core` にした。`internal/gitrepo` では `gitrepo.go` の `Repo`、その操作を持つ `ops.go`、sentinel error を持つ `errors.go` が 1 つの package 主題なので 3 ファイルとも core にした。

gitrepo の core 化は boundary 上も意味を持った。`Repo.pairCache` は cache file ではなく同じ core の `ops.go` から触るものなので `//declscope:shared` は不要になり、race seam の `//declscope:ignore boundary` も core test file からの直接到達として自然に解消した。一方 `errors.go` の file-level shared は広すぎ、`errUnrelated` だけには必要がなかった。実際に `validate` / `merge` から使われる `errBadPath` / `errNotMergeable` / `errUnsupported` だけを個別 shared に narrow した。

`export/format.go` は独立した `format` namespace ではなく、markdown export 表現を `markdown.go` と分けて持つだけなので `//declscope:namespace markdown` にした。これは「1 つの論理単位が複数ファイルにまたがるときだけ explicit namespace で束ねる」という当初の規則を、実際の file split へ適用したものである。

### `qualify` の再測定

throwaway config で `rules.naming.qualify: ondemand` / `rules.naming.exported: true` を測定すると、変更前は 998 件、上記の namespace/core 修正後は 539 件だった。config file はリポジトリオーナーの運用決定なので、この見直しでは `.declscope.yaml` を追加していない。残件は機械的な rename 対象ではなく、次のような設計論点を示している。

- `pull` namespace に対する `PR` 略称: `pull: [pr]` のような vocabulary が自然かどうか
- `moderation` namespace に対する `HideReason*`: `hide` を vocabulary にするか、file split するか
- `transport` / `output` / `runtime` のような大きな共有基盤 file: package 全体の utility として core にするほど中心なのか、もっと小さい概念 file に分けるべきか
- `account` に user/session/API token が混在している点、および `comment` に thread/reply が混在している点: 従来どおり親概念の一部と見なして vocabulary を使うか、file split するか

したがって現時点の結論は「boundary/shrink は引き続き全件有効、`qualify` は残件の意味を owner が選べる状態にして保留」である。仮に `qualify` を有効化する場合でも、998 件すべてを直すのではなく、まず上記の vocabulary/core/file split 判断を行い、その後に残った個別名だけを直す。

## 実施後に計画へフィードバックできたこと

### 計画どおりだったもの

- 全件 `-fix` を避けた判断は正しかった。最終的に必要だった shared は route/command entrypoint、transport/render/output runtime、cross-feature lookup、test fixture に限られ、handler 固有の実装は private のまま残せた
- package split を避けた判断も正しかった。`api`・`cli`・`web` でも import cycle や exported API の拡大なしに、file move と namespace 注釈だけで境界を作れた
- 最大の構造原因は helper の置き場所より先に registration の集中だった。API では route table 抽出だけで boundary が 84 → 31 まで減り、Web では route registration 抽出だけで 195 → 107 まで減った。残りを shared 注釈や file move で個別に見る前に、composition root が handler method を直接知る構造を外すのが先だった
- 第一回を小さい package から始めた順序は有効だった。`sql.go` / `run.go` / `dto.go` / `fixture_test.go` という「共有基盤 file を明示する」パターンを、第二回の大きい package へそのまま適用できた

### 推測で書いていたが実施後に明確化されたもの

- 「registration を feature file 側へ移す」は1つの形ではなかった。API は methodless path を `routeTable` として返す data-oriented な形が合ったが、Web は Go 1.22 の method-scoped pattern・conditional pull routes・legacy redirect があるため `registerXxxRoutes(mux)` の方が素直だった。CLI には route table がなく、command entrypoint 関数を shared surface にする形になった
- `api.go` / `web.go` / `cli.go` をまるごと共有基盤と考えるのは粗すぎた。実際には composition root (`New` / `Run` / contract) と shared infrastructure を分ける必要があり、`transport.go`・`runtime.go`・`output.go`・`render.go`・`scope.go`・`pager.go` という所有者単位に落ちた
- Web の page model は central file に集めない方がよかった。model は renderer が消費する型である一方、field 構造は画面を持つ feature の言葉なので、feature file に残して type だけ shared にした。`pullFilesPage` のような git diff view まで central file に寄せると、画面構造の変更点が feature から離れすぎる
- workspace scoping は workspace management feature ではなく独立した HTTP infrastructure だった。`scoped` / `requireScope` は issue/discussion/label/events/preview 全部が使うため `scope.go` に分かれた。一方 `navWorkspace` は workspace lookup の意味を持つので workspaces 側に残った
- file-level `//declscope:shared` は「file 全体が共有基盤」と言える場合だけ有効だった。`transport.go`・`output.go`・`render.go`・`pager.go` では意図が読みやすいが、feature file に付けると handler まで shared に広がるため使えない。shared infrastructure file の中でも、parser の内部状態や CSP 文字列のような implementation detail は `//declscope:private` で戻す必要があった
- type につけた `shared` は field と interface method name に届くが、method 本体には届かない。これは `fakeStore` を整理したときに重要で、field に重複注釈する必要はなかった一方、test から直接使う helper method は個別に shared にした
- test 込み解析では「production からは private でよいが、別 test file の white-box test が触るもの」も crossing になる。`maxFormBytes` と `renderCurrentPath` は最初 private override にしたが、test が別 namespace から触れていたため shared seam とした。同じ package の test であっても、declscope 上は無条件に内部実装扱いできるわけではない
- すべての registration が feature に移ったわけではない。API subtree mount、static asset serving、catch-all 404、security middleware は feature ではなく composition root の責務として `web.go` に残った。feature registration に移すのは resource の所有権がある route だけだった
- test fixture は「小さい helper を寄せる」だけではなかった。Web の `fakeStore` は Store contract の大きな in-memory implementation だったが、複数 feature test が直接状態を seed/inspect するため `fixture_test.go` へ移す方が所有者として正しかった。file size は fixture 集約を避ける理由にならなかった
- 実施コストで区切った第一回/第二回の境界は技術的な境界ではなかった。実際には同じ ownership rule の適用だったため、implementation PR を分けずに api/cli/web まで続けてもレビュー単位として破綻しなかった
- type に明示した `shared` は field に届くが、exported type というだけでは unexported field の跨 namespace use を shared 扱いしなかった。`Options` の injection field を unexport したとき、exported type のままでも boundary が出て、type に `//declscope:shared` を書いて初めて invocation environment 全体の shared 意図になった
- `shrink` は surface を一段狭めると次の exported type が見える iterative な lint だった。最初の出力だけ直して終わりにすると、`Backend` / `TokenStore` のような背後の contract を見落とす
- reflection と dynamic loading は exportedness の判断を静的外表だけでは決められない。`prViewBundle` は encoding/json と template、storybook の `Story*` は interpreter discovery が理由で exported を残し、理由つき ignore の方が unexport より正しかった
- file rename は test seam を増やす代替として強力だった。`contract_story_test.go` の helper access に shared を足すより、`story_pages_test.go` へ移す方が所有権を自然にした

### 第三回後も残る限定条件

- `declscope shrink` の automatic fix は nested module (`example.com/test`) の build list が読めないため最後まで使えなかった。report と 0 件確認はできたが、同様の環境では fix を当てにせず人手で rename し、test と boundary で収束を確認する必要がある
- reflection / interpreter / build tag の組み合わせでは、lint が「使われていない」と言うものが実際には実行経路を持つ。今回は理由を書いた `overexported` ignore で明示したが、これは lint が弱いのではなく動的経路を静的解析へ教える cost として残る
- story build は `-tags` flag ではなく `GOFLAGS=-tags=story` で解析できた。両 configuration を見ると診断が変わるため、build tag を増やしたときは target へ追加する必要がある

## 今後の方向

第一回から第三回までで、boundary cleanup、exportedness 整理、story tag configuration、lint 実行導入は完了した。TODO の parent は第三回を含めて完了である。今後は新規 crossing や不用意な export を `make check-declscope` で検出する運用になる。baseline は残件ゼロなので導入しない。

## 検証方法

実施後は次を確認する。`make check-declscope` は shrink/boundary を通常/story の両 configuration で実行する。

```sh
go test ./...
go vet ./...
go vet -tags story ./...
out="$(git ls-files '*.go' | xargs gofmt -l)" && test -z "$out"
```

declscope は v0.26.0 を pin し、第一回の対象 package では production code の boundary が 0 になることを確認する。

```sh
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 -test=false \
  ./internal/export ./internal/store ./internal/gitrepo ./internal/client
```

全体の survey も記録し、残件が `internal/api`・`internal/web`・`internal/cli` に集中していることを確認する。raw output はコミットせず、結果は PR とこの文書への追記、または `docs/ja/decisions.md` の判断記録に蒸留する。

## 却下する案

- **全件 `-fix`**: すべてを shared に広げるため、所有権違いを保存してしまう
- **機械的な prefix rename**: `qualify` の suggested fix は候補名であって best name ではない。特に `Store` / handler method 全体への適用は読みにくい
- **大きな package split**: feature 間共有型が多く、exported API を不必要に広げる。declscope を使う目的は flat package を保ちつつ内部境界を見える化することなので逆方向
- **baseline を最初に全件作る**: 現状を封印する前に、小さい package で ownership の正し方を確立する。baseline は残件の意味を説明できるようになってから検討する
