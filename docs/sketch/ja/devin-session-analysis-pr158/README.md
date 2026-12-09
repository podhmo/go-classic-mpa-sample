# PR #158 を作った Devin セッションの分析

対象: [podhmo/go-classic-mpa-sample#158](https://github.com/podhmo/go-classic-mpa-sample/pull/158) に push evidence のある 10 セッション。分析日: 2026-12-06。時刻は特記しない限り UTC。

この分析では、PR #158 を production への本格移行作業としてではなく、**laravel-go が既存 MPA contract にどれだけ適合するかを探る実験**、かつ **minigo/storybook に足りない検証機能を洗い出す評価**として扱う。同じ実験を再開するときの invariant は `docs/sketch/ja/laravel-go-evaluation.md` に分離した。

## 結論

- 10 セッションで **18,871 events**、pairing できた shell command は **1,798 件**、file operation は **1,213 件**、user/Devin message は **87 件**だった。
- wall clock 上の span は sleep / context limit / 次セッション待ちを含む。5分超の無イベント gap を除いた近似 active time は合計 **約12.9時間**。
- shell 実行時間だけを見ると server lifecycle が **18,289秒**あるが、これは検証用サーバーが動いていた時間であり「悩んだ時間」ではない。server/長寿命プロセスを除いた bounded shell 時間は合計 **約44分**にすぎない。
- 最も大きく識別できる検証コストは testing agent の実ブラウザ検証で、13 run 合計 **264.9分（約4.4時間）**。event-active 近似値の約34%に相当する。ただしこれも待ち時間ではなく、実際のブラウザ操作・証跡収集・問題発見の時間である。
- 時間を使った中心は、Laravel route を書くこと自体よりも、**legacy contract の oracle 化**（test/storybook/browser での固定）と、**strangler fig 境界の middleware/session/CSRF semantics**、そして **browser verification tooling の運用**だった。これは laravel-go の生産性評価であると同時に、minigo/storybook 側の verification gap を示す。
- literal な corpus は今回の対象になかった。`oracle` という語もイベント中にほぼ出ない。実質の oracle は `internal/web` の legacy handler、feature test、storybook、実ブラウザ挙動だった。
- 2026-12-06 時点でも `go.laravel.com` の latest は **v0.2.0**。セッション中に観測した framework friction のうち `_old_input` 相当の public API、raw input bypass、SSE retry directive は upstream では未解消である。

## 再集計方法

このディレクトリには、容量と秘匿性を考慮して raw event export や集計結果CSVはコミットせず、レポート・集計 query・再現用 script だけを保存している。

| 種別 | 場所 |
|---|---|
| 集計 SQL | `sql/queries.sql` |
| normalizer | `tools/normalize.py` |
| query runner | `tools/run_queries.py` |

再集計する場合は、対象セッションの event を `devin_session_events(action="details")` で export し、`raw-details.tar.gz` に batch output を保存した上で次を実行する。`data/*.csv.gz` と `results/*.csv` は git 管理しない分析用の中間/生成データである。

```sh
cd docs/sketch/ja/devin-session-analysis-pr158
python3 tools/normalize.py     # raw-details.tar.gz から data/*.csv.gz を生成
python3 tools/run_queries.py   # DuckDB で results/*.csv を再生成
```

分析時の `raw-details.tar.gz` は `devin_session_events(action="details")` の出力を batch ごとに保存したものだった。shell output はもともと event 側で `output_trunc` なので、端末の完全な scrollback ではない点に注意する。

今回の分析セッション自体は対象10セッションに含まれていない。また、対象セッションはすべて分析開始前に終了/suspendしていたため、分析作業が対象セッションへ event を追加したものはない。

## セッション別の概要

`active_event_hours` は event timestamp の span から 5分超の gap を除いた近似値であり、実作業時間の正確な計測ではない。`shell_failures` は長時間 server を kill した終了コードも含む生の失敗数なので、単独では解釈しない。

| # | events | active h | user msgs | shell cmds/fail | file writes | testing agent min |
|---:|---:|---:|---:|---:|---:|---:|
| 01 | 3,690 | 3.13 | 3 | 343 / 25 | 82 | 83.4 |
| 02 | 1,340 | 1.41 | 2 | 99 / 7 | 71 | 0 |
| 03 | 1,257 | 0.52 | 1 | 114 / 14 | 47 | 0 |
| 04 | 1,495 | 0.45 | 1 | 138 / 14 | 42 | 8.0 |
| 05 | 1,766 | 1.03 | 1 | 223 / 5 | 26 | 29.4 |
| 06 | 1,887 | 1.75 | 1 | 177 / 18 | 32 | 41.4 |
| 07 | 1,589 | 1.11 | 2 | 133 / 9 | 15 | 33.4 |
| 08 | 1,236 | 0.94 | 1 | 108 / 3 | 12 | 23.7 |
| 09 | 1,717 | 0.94 | 3 | 172 / 6 | 27 | 20.1 |
| 10 | 2,894 | 1.63 | 5 | 291 / 12 | 33 | 25.6 |

詳細は `session_overview` / `subagent_run_summary` query を実行すると得られる。

## shell command の分析

### 分類別

server lifecycle は別建てで見る。`go run ./cmd/zatudan` や storybook server は、起動している間そのまま時間が加算されるため、待ち時間や悩んだ時間と混同できない。

| command class | runs | meaningful failures | bounded sec | total sec | 読み方 |
|---|---:|---:|---:|---:|---|
| tests / storybook | 172 | 32 | 1,415 | 1,415 | 最大の bounded shell 時間。legacy contract 固定のコスト |
| browser automation | 332 | 15 | 595 | 595 | playwright-cli 中心。件数は多いが1件あたりは短い |
| browser CDP debug | 44 | 3 | 218 | 1,335 | custom CDP monitor や websocket handshake 問題。長命 monitor を含む |
| SSE probe | 8 | 1 | 92 | 92 | `timeout` による exit 124 は意図的probeを含む |
| upstream reference | 335 | 9 | 82 | 82 | ほぼ short read/grep。回数は多いが shell 時間は小さい |
| file inspection | 542 | 14 | 70 | 70 | sed/grep/rg/cat 等 |
| git / PR | 154 | 2 | 60 | 60 | ほぼ定型操作 |
| HTTP contract probe | 49 | 2 | 47 | 47 | curl / python requests |
| patch / script | 67 | 4 | 26 | 26 | python heredoc や cat による編集。実行時間は短く、思考時間はここに出ない |
| server / watch lifecycle | 36 | 0 meaningful | 0 | 18,289 | 検証用 server の生存時間。失敗扱いしない |

詳細は `command_class_summary` / `session_command_matrix` query を実行すると得られる。

### 繰り返し command

exact match で多かったのは次の定型系だった。

- repo初期化/checkout command: 7回
- `go test ./...`: 6回
- 検証 server 起動 command: 4回
- `go test ./... && go vet ./... && gofmt` 系: 4回
- `make test-storybook`: 複数回
- playwright-cli の close/open/eval/fill/click: 短い command が多数

これらは「同じところで迷った」というより、vertical slice ごとの regression loop だった。一方、同種の失敗としては次のパターンが見えた（output は truncated なので近似）。

| failure pattern | 件数 | 典型例 |
|---|---:|---|
| missing file / wrong cwd | 13 | repo root 以外から `sed`/`grep`/`playwright-cli` を実行 |
| compile / type integration error | 12 | Laravel handler closure と store interface の不一致、import/struct field ミス |
| legacy contract assertion failure | 12 | status code、redirect-back、session cookie、old input、SSE frame の期待不一致 |
| playwright-cli tooling | 6 | browser not open、beforeunload dialog、strict selector |
| python/JS runtime error | 5 | URL parse、PIL不足、JSON decode |
| server port/process | 1 | server ready にならない、port占有 |

詳細は `meaningful_failures` query を実行すると得られる。

### 代表的な時間消費

1. **S06の custom CDP monitor**: websocket origin 403 を回避した後も、network response/body/cookie 観測のために低レイヤCDPを組み、browser crash/restart まで含めて追った。browser automation だけでなく observability tooling の不足が時間を使った。
2. **S01の server lifecycle と obsolete testing**: 初回 testing agent run は47.1分。途中で lead 側が CORS/middleware 問題を確認し、tested revision が obsolete になった。新 revision を再検証する形になり、初期の boundary 問題が検証コストを倍増させた。
3. **S05の SSE write timeout**: discussions SSE が15秒で499になり console error になる問題を testing agent が発見。修正後の retest で解消したが、実ブラウザでしか見えにくい問題だった。
4. **S06/S07の partial form semantics**: beforeunload が successful partial redirect を阻害する問題、`FlashInput` が次の full-page GET に rejected input を残す問題。最終的に `Session.Now("_old_input", ...)` invariant として後続プロンプトに明記された。
5. **S10の検証環境 drift**: `:8080` が自分の scratch DB server とは限らない、playwright-cli browser session が cwd 依存、browser not open、strict selector。PR #159 で一部は skill 化済み。

## file read/edit hotspot

tool 経由の file operation では、implementation 本体より test/oracle が最も大きい。

| path | total ops | open | edit/create | lines added/removed |
|---|---:|---:|---:|---:|
| `internal/laravelapp/app_test.go` | 110 | 46 | 64 | 3,584 / 100 |
| `internal/laravelapp/app.go` | 61 | 26 | 35 | 226 / 36 |
| `docs/sketch/ja/laravel-go.md` | 46 | 21 | 25 | 375 / 17 |
| `docs/ja/decisions.md` | 38 | 17 | 21 | 115 / 7 |
| `internal/laravelapp/issues.go` | 37 | 21 | 16 | 950 / 15 |
| `TODO.md` | 36 | 18 | 18 | 41 / 14 |
| `internal/laravelstory/storyhost.go` | 33 | 14 | 19 | 360 / 17 |
| `internal/web/web.go` | 26 | 18 | 8 | 37 / 13 |
| `internal/web/locale.go` | 26 | 18 | 8 | 155 / 29 |
| `resources/views/layout.html` | 25 | 16 | 9 | 86 / 19 |
| `internal/web/static/partial-submit.js` | 23 | 20 | 3 | 31 / 1 |
| `internal/laravelapp/discussions.go` | 22 | 13 | 9 | 531 / 15 |

`lines_added` は最終行数ではなく、重複する edit も含む operation 上の加算値。それでも `app_test.go` が最大 hotspot なのは明確で、legacy contract を test に落とす作業が中心だったことを示す。`partial-submit.js` は open 20回に対し edit 3回で、読み比べ・既存 contract 確認に多く使われた。

詳細は `file_hotspots` / `file_hotspots_by_session` query を実行すると得られる。

## message timeline とユーザーの介入

user message はほぼ「続きを進めて」型で、詳細な手順は resume prompt と docs に引き継がれた。一方で、効いた介入は次の点だった。

- S01: 最初に `https://laravel.com/go` と `https://github.com/laravel/go` が明示され、一次情報の方向が早期に定まった。
- S07: 「laravel/go のソースコード及びここに含まれたskillsをドキュメントも参考にしてますか？cloneしてきて中を覗いてみたほうが早いこともある」という指摘の直後、02:51に `writing-laravel-go-apps` / `validation-and-input` / `testing-laravel-go-apps` が activate された。これは利用可能だった upstream skill を途中から明示利用し始めた明確な転換点である。
- S09: 「残りの作業ってそもそもTODO.mdに全部追記してますよね」で、resume prompt ではなく TODO.md を正本にする方向が強まった。
- S10: PR #158 に push した Devin session 一覧を PR comment へ残す作業と、DuckDB分析の必要性が生まれた。今回の分析の直接の起点である。

詳細は `message_timeline` query を実行すると得られる。

## 作業種類別の分析

### 1. structural modernization 系

対象: routing/handler/view/store interface の移行、resource 分割、layout/i18n、strangler fig fallback。

- S01は front controller、fallback、workspace slice、security header、CORS/method spoofing/cookie/session middleware の境界確立に使った。最初の1回だけ upstream reference command が111件あり、framework discovery の比重が大きい。
- S02/S03は views, partial, SSE, auth, issues/labels へ水平展開。S03は0.52hという短い active時間に compile/type error と contract failure が集中し、広い scope を詰め込んだ密度の高いセッションだった。
- S07以降は resume prompt に invariant が入り、issue edit/create/detail/write slice を小さく切る形に改善された。implementation patch の実行時間自体は短く、遅さの主因は実装ではなく verification と boundary semantics だった。

### 2. oracle / error recovery / corpus 系

literal な corpus はなかった。実質 oracle は legacy `internal/web`、store contract、storybook、feature test、実ブラウザである。

- `app_test.go` が最大 hotspot で、test を先に増やして status/fragment/CSRF/old input/draft cleanup/SSE を固定するやり方が取られた。
- testing agent の発見が重要だった: current nav regression、SSE write timeout、successful partial redirect の beforeunload、`FlashInput` の stale input、port/cwd 問題。
- storybook は compiled host boundary (`internal/laravelstory`) に寄せたため、minigo runtime 互換性の問題を前面に出さずに済んだ。`make test-storybook` は20回程度実行された。
- error recovery の多くは「テスト失敗→因果箇所を読む→小さく直す」ではなく、browser でしか見えない非同期/フォーム状態を伴うものだった。特に leave guard、autofocus info log、422 network log の区別が必要だった。

### 3. upstream sync / toolchain drift 系

- upstream reference command は335件あるが bounded shell time は82秒程度。コストは shell 時間ではなく「どの docs/source を正本にするか」の認知コストだった。
- S07の user 指摘以降、official skeleton clone と module cacheの version-matched docs/source を見る方針が明確になった。これは後続の prompt にも引き継がれた。
- toolchain drift は Laravel 自体より検証環境で多かった: playwright-cli cwd、browser not open、beforeunload dialog、strict selector、CDP websocket 403、port占有、long-lived server の kill。

## 当時利用可能だった tool/skill と実利用

| tool / skill | 当時利用可能だったか | 実利用 | 所感 |
|---|---|---|---|
| `writing-laravel-go-apps` | v0.2.0 skeleton に存在。初回セッション開始前に公開済み | S01, S07, S09 で activate | S01から使われていたが、S07の user 指摘で validation/testing と一緒に再強化された |
| `validation-and-input` | v0.2.0 skeleton に存在 | S07のみ | form validation が主題の割に利用は遅れた。S03-S06でも有用だった可能性 |
| `testing-laravel-go-apps` | v0.2.0 skeleton に存在 | S07のみ | framework test 方針を確認する用途。legacy contract test 中心の今回でも参考になったはず |
| `auth-and-authorization` | v0.2.0 skeleton に存在 | 0回 | login/logout/register 移行があったS03-S05では未使用。不足 knowledge の候補 |
| `database-and-models` | v0.2.0 skeleton に存在 | 0回 | ORM/model 層は未移行なので非使用は妥当 |
| `upgrading-laravel-go` | v0.2.0 skeleton に存在 | 0回 | 当時も latest v0.2.0 で upgrade 作業ではないため非使用は妥当 |
| repo `verify-ui` | 2026-11時点から repo に存在 | 8 activations | S01,S06-S10では使われたが、S02-S05では未使用または不十分。結果としてtesting agent/manual verificationに依存した |
| repo `iterate-ui` | repo に存在 | 5 activations | templates/static を触る割に sessions によってばらつき |
| `modern-web-guidance` | repo に存在 | 7 activations | 使われた session では早期に実行されているが、S04/S05/S08/S10では記録なし |
| `.claude/skills/playwright-cli` | repo に存在 | 4 activations | shell 上の playwright 利用はS04-S10で大量にあるのに、skill activationは少ない。使い方 knowledge が十分にloadされず trial-and-error が出た |
| testing agent | builtin | 8 sessions / 13 runs / 264.9min | 高コストだが最重要の oracle。S01の obsolete revision と S06以降の tooling drift が無駄を増やした |
| `zatu-cli` | repo に存在 | 有意な利用なし | 今回は tracker 操作ではなく laravel-go/minigo の評価作業だったため妥当 |

詳細は `skill_usage` / `tool_usage_by_session` / `browser_usage` query を実行すると得られる。

## upstream 修正で解消したか

2026-12-06時点の確認。`go.laravel.com` latest は **v0.2.0**（2026-12-04 00:09:48Z publish）のまま。`laravel/go` skeleton は v0.2.0 以降に `.gitattributes` / `.gitignore` / seeder / welcome frontend / middleware placement docs の更新があるが、今回観測した framework friction を解消するものではない。

| 観測 | upstream状態 | 解消度 |
|---|---|---|
| fragment 422 で old input を current-request-only に置く public API がなく、internal `_old_input` key に依存 | v0.2.0のまま。`Session.OldInput` はあるが current-only input flashing API はない | **未解消**。PR内 workaround が必要 |
| markdown preview で leading whitespace を保持するため、input transform を通さない typed/raw form API がない | v0.2.0のまま。`TrimStrings.Except` はあるが route/用途別 bypass ではない | **未解消**。raw form read workaround |
| SSE `retry:` directive を出す API が `web.EventStream` にない | v0.2.0のまま | **未解消**。browser default が3秒で実害小 |
| fallback に Laravel session/CSRF/cookie middleware が干渉、global CORS/method spoofing が legacy contract を変える | framework bugではなく strangler fig 境界の組み方問題 | **PR内で解消済み** |
| `route.Fallback(web.WrapHandler(...))` だと input parse が legacy API contract に干渉 | source/docsでも standard handler 扱いの違いは確認できる | **PR内で解消済み**（`route.Handle`） |
| minigo storybook の multi-book/single index 統合 | podhmo/minigo 側に該当修正は見つからず | **当時は未解消**（2026-12-08 追記参照）。分析時点は現状2 lane運用 |
| port占有/cwd依存の検証ミス | upstreamではなく local verification skill の問題 | **PR #159で文書化済みだが未merge** |
| CDP websocket origin / network body観測 | playwright/browser tooling の利用問題 | **未解消**。再利用可能な helper/skill がない |

## 2026-12-08 追記: storybook multi-book 判定の更新

分析時点では「minigo storybook の multi-book/single index 統合は未解消」だったが、podhmo/minigo#1499/#1500 で `x/storybook.Library` が入り、この判定は変わった。PR #158 側でも consumer integration を行い、`cmd/storybook` の repeated `-book name=dir` で classic (`internal/web`) と Laravel (`internal/laravelapp`) を1 server・1 index・1 live-reload stream に束ねた。利用コマンドは `make storybook-library` / `make storybook-library-watch`。

再検証した UI-only iteration の結果:

- classic の template 編集は restart なしで story へ反映された。
- Laravel の `resources/views` 編集も restart なしで story へ反映された。こちらは compiled host boundary 内で embedded view のままだと reload されないため、storybook 専用 `laravelapp.NewStorybook` が Laravel debug view loader を有効にし、`resources/views` を disk から読むようにした。production 側は従来どおり debug page off + embedded views である。
- unified index から classic/laravel の story と grid を開ける。`/static/` は shared origin の制約上 first-match で、この repo では classic を先に置く。
- application fallback は same-origin path を book ごとに分けられないため classic 側だけを mount する。Laravel lane は page/fragment render 比較に使い、classic app の live endpoint 検証は従来どおり可能である。
- minigo#1502 により、book lane の collapse/jump/filter/keyboard navigation と embedded grid の幅切替一本化も consumer 側で確認できた。
- multi-book static export は upstream 側で未実装のまま。browser-only semantics（partial DOM 差し替え、SSE、CSRF/cookie）が storybook だけで完結しないという分析時点の評価は変わらない。Laravel fixture page の live-update endpoint については、classic route と衝突しない list endpoint と fixture ID の detail endpoint だけを proxy して console 404 noise は解消した。non-default fixture は live endpoint URL の query で識別し、empty state が初回 refetch で失われないようにしたが、mutation を伴う semantic verification は実サーバが必要である。

したがって優先度順の高速化案 1 番は「upstream に返す」から「consumer integration を維持しつつ、必要なら multi-book export と browser-only semantics を別 upstream 課題として扱う」へ更新する。

## 評価としての読み方

### laravel-go への評価

今回の evidence が示すのは、CRUD route や template rendering 自体よりも、MPA/strangler fig に必要な境界 semantics での摩擦である。

| 観点 | 評価 |
|---|---|
| resource handler / view / validation の基本形 | version-matched docs と source を読めば実装可能。S07以降は prompt に invariant が引き継がれ、同じ前提の再説明を減らせた |
| strangler fig fallback | session/CSRF/cookie/CORS/method spoofing/input parse の影響範囲を意識する必要があり、単純な catch-all ではない |
| validation error recovery | fragment 422 で current-request-only の old input を置く API がなく、`Session.Now("_old_input", ...)` workaround になった |
| raw input | markdown preview のような field 単位/用途単位の input transform bypass が不足していた |
| SSE | 基本配信はできるが retry directive のような細かい制御は不足していた |

したがって、次回も同じ評価を続けるなら「Laravel の機能をもっと使う」より先に、既存 app contract を壊さずに boundary を構成できるかを小さく検証するのがよい。

### minigo/storybook への評価

storybook は Laravel template render を compiled host (`internal/laravelstory`) 経由で検証する形に寄せたため、minigo runtime 自体の互換性問題は前面に出なかった。一方で、不足として残ったのは次である。

| 不足 | 今回の影響 |
|---|---|
| multi-book / single index 統合 | classic app と Laravel slice を1つの index で比較できず、2 lane 運用になった |
| browser-only semantics の storybook 化 | partial DOM差し替え、leave guard、SSE、CSRF/cookie 周りは storybook だけでは完結せず、実 server + browser が必要だった |
| verification harness の再利用性 | port、server PID、scratch DB、cwd、browser lifecycle を揃える仕組みがなく、testing agent の trial-and-error が増えた |

このため高速化案も、laravel-go の永続利用を前提に environment へ固定する方向ではなく、評価実験の再現性と minigo/storybook の不足解消を優先する。

## 優先度順の高速化案

1. **minigo/storybook の multi-book / single index 統合を評価結果として upstream に返す**（当時の提案。2026-12-08 追記では解消済み）: classic app と experimental slice を1つの storybook index で比較できない点は、Laravel 採用判断とは独立した minigo/storybook の不足だった。
2. **verify-ui skill を完成させる**: PR #159の port/cwd note を merge し、さらに beforeunload dialog、browser not open、strict selector、server PID/log/db path確認、422/autofocus logの期待値を追加する。これは Laravel 利用の有無に関係なく browser verification を速くする。
3. **検証サーバー起動を使い捨て script 化する**: 永続 blueprint へ組み込むのではなく、評価時に必要なら生成する `tools/dev-server.sh` 的な helper に留める。空きport・scratch DB・PID・log path・起動完了待ち・確実なkillを一律化する。
4. **evaluation oracle matrix を先に書く**: resourceごとに route、GET/POST、CSRF、validation status、redirect/fragment、old input、draft cleanup、SSE topic、no-JS fallback、browser assertions を表にする。これは migration plan ではなく、laravel-go が既存 contract をどこまで保てるかの評価基準である。
5. **server-side contract test → storybook → browser delta の順を徹底する**: `app_test.go` が最大 hotspotなのは健全だが、browserで初めて気づく問題を減らす。browserは partial DOM差し替え・leave guard・console/CSP・SSEなど browser-only semantics に絞る。
6. **custom CDP を再利用可能な helper にする**: network body/header/cookie が必要な場合だけ使う `tools/cdp_observe.py` を用意し、origin問題・browser lifecycle・output fileを隠蔽する。S06/S08の ad-hoc script を繰り返さない。
7. **testing agent へ渡す revision を固定する**: 長時間 run の前に「この commit を対象。新 commit ができたら stop/report」を明記し、obsolete revision検証を避ける。S01の47分runのようなロスを減らす。
8. **upstream reference は一時 clone に留める**: laravel-go を永続利用する前提で blueprint/env へ固定するのではなく、評価対象 version を明示して shallow clone / `go mod download` する手順だけ残す。S07で有効だったのは source/docs を正本にする方法であり、environment への恒常組み込みではない。
9. **同じ実験を継続する場合だけ invariant を再利用する**: branch/head、発見済み workaround（例: `Session.Now("_old_input", ...)`）、version-matched source、現在の slice 境界、必須 test command を prompt に書く。ただしこれは採用決定ではなく、同じ評価条件を再現するためのメモとして扱う。
10. **event analytics を定型化する**: 今回の `normalize.py` + `queries.sql` の形をそのまま使い、session analysis のたびに手作りしない。raw export は分析用の一時データとし、容量の大きい中間データはコミットしない。

## 次回同様の分析をするときの再利用プロンプト

```text
@podhmo/<repo>

対象PR: <PR URL>
目的: そのPRを作成/更新したDevin sessionの履歴を分析し、どこで悩んだか、何に時間を使ったか、次回を速くする道具/skillを把握する。

やってほしいこと:
1. PR本文・comment・commit/push evidenceからDevin session URL/IDを抽出する。抽出根拠を残す。
2. devin_session_events(action="details") で各sessionのevent履歴をexportし、分析環境の一時データとして raw API outputをraw-details.tar.gz、normalized eventsをevents.jsonl.gzに保存する。raw exportとnormalized dataは容量が大きいためPRにはコミットしない。分析セッション自身や、分析によって対象sessionに追加されたeventは集計から除外する。
3. shell_process_started/completed(_background)をprocess_idでpairingし、重複completionをdedupeして、実行時間・exit code・失敗・繰り返しcommandをDuckDBで集計できる形式にする。server/watch等の長寿命processとbounded commandを分ける。shell時間を「悩んだ時間」と混同しない。
4. file read/edit hotspot、user/Devin message timeline、tool/skill/testing-agent利用状況、browser操作を集計する。
5. 単なる件数ではなく作業種類に分ける。このプロジェクトでは少なくとも:
   - structural modernization系
   - oracle/error recovery/corpus系
   - upstream sync/toolchain drift系
   literalなcorpusが無い場合は「無かった」と書き、実質oracleが何だったかを説明する。
6. 分析対象に関係する既存tool/skillが当時利用可能だったか、実際にactivate/useされたかを分ける。upstream skillは公開時期、repo skillはgit logで確認する。
7. セッション中に観測したupstream frictionが、最新upstreamで解消済みかを確認する。latest version、差分、未解消/PR内解消/local workaroundを表にする。
8. normalizer、DuckDB queryを保存し、再集計手順を書く。raw export、normalized data、結果csvは再現用scriptから生成できる中間/生成データとして扱い、PRには含めない。
9. 最後に優先度順の高速化案と、この分析を再利用するためのプロンプトを書く。
10. 結果は日本語で docs/sketch/ja/<analysis-name>/README.md に置き、PRにする。末尾に対象session一覧を付ける。

注意:
- イベント数や失敗数だけで悩み度を決めない。failure output、前後のmessage、testing agent summaryを読む。
- go run/server/watchの生存時間は実行コストではなく検証環境の生存時間として分離する。
- timeoutを使ったSSE probeのexit 124など、意図的失敗を意味ある失敗から除外する。
```

## セッション一覧

依頼時に提示された push evidence 順の表をそのまま転記する。`push events` はその表の値であり、raw event 上の `git_push` 件数とは、PR作成前の初回 branch push や session 10 の PR #159 向け push などで数え方がずれうる。

| push順 | session | 初回 push | push events |
|---:|---|---|---:|
| 1 | [go-classic-mpa-sampleをlaravel-go対応](https://app.devin.ai/sessions/f4cfafd4618c4c2bb80949a52757683e) | 2026-12-04 14:20 | 2 |
| 2 | [Implement Laravel Views Vertical Slice](https://app.devin.ai/sessions/cbe95f7428c4406a9dd321e973f03d4e) | 2026-12-04 18:10 | 2 |
| 3 | [go-classic-mpa-sample Laravel移行継続](https://app.devin.ai/sessions/c17a95bdfc3945ceb434ab07c18bbe4a) | 2026-12-04 22:27 | 1 |
| 4 | [Verify labels partial-submit flow](https://app.devin.ai/sessions/84ceb28763cb4b1a92f14b985b0ce033) | 2026-12-04 23:10 | 2 |
| 5 | [go-classic-mpa-sample PR #158 CI・レビュー対応](https://app.devin.ai/sessions/3a074a62fc6646d5aa55c073dbb9cfdf) | 2026-12-05 00:17 | 1 |
| 6 | [Continue PR #158 Discussion Migration](https://app.devin.ai/sessions/7b4afa465d194d0e9f89de85be7fa350) | 2026-12-05 01:03 | 2 |
| 7 | [Laravel次リソース移行](https://app.devin.ai/sessions/53c29d44c2df419fae255f688d0b520f) | 2026-12-05 03:00 | 2 |
| 8 | [go-classic-mpa Laravel Resource Migration](https://app.devin.ai/sessions/b7403b01e0764441a38f94b42cc52c7a) | 2026-12-05 05:57 | 1 |
| 9 | [Laravel write slice migration](https://app.devin.ai/sessions/c50d794e357545649e23929e7e322fc6) | 2026-12-05 07:21 | 2 |
| 10 | [Implement issue detail write slice](https://app.devin.ai/sessions/9738ea2161f24f90b63d9df35d5c2ded) | 2026-12-05 08:03 | 2 |
