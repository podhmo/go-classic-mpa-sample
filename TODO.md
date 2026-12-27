# TODO — Go classic MPA Issue Tracker

> **Note on updating this file:** upkeep rules live in
> [`.agents/skills/todo-md/SKILL.md`](.agents/skills/todo-md/SKILL.md) —
> follow them whenever you add or complete a task. Short version: this file
> lists actionable work only (`[ ]` / `[-]`); mark finished work `[x]` — a
> periodic GC sweep (`make todo-gc`) appends such entries to `TODO-archive.md`.

Source spec: `docs/ja/prompts.md` (Go 1.27+, `net/http`, `html/template`, `database/sql`, SQLite via `modernc.org/sqlite`, no JavaScript, no web frameworks, no ORM).

Module path: `github.com/podhmo/go-classic-mpa-sample`

## To Be Implemented

- [x] **go.laravel.com v0.7.0 upgrade**: PR #158 の Laravel browser slice を current main へ再適用したうえで、`go.laravel.com` を v0.3.0 から最新 v0.7.0 へ上げ、version-matched upgrade guide の必須変更を適用する。nested module `cmd/storybook` の依存整理と実サーバー確認も含める。
- [ ] **Laravel app package の declscope 境界整理**: `internal/laravelapp` は strangler 用の flat package のままで、route composition・resource handler・test helper が production/test boundary を跨いでいる。PR #166 の構成再編に合わせて legacy web/api/cli と同じ route registration / shared seam の形へ整理し、`make check-declscope` を通す。
- [x] **discussion スレッド TOC**: discussion 詳細の本文前に server-rendered なスレッド索引を置き、既存の `#thread-N` アンカーへの導線を作る。partial/live update でも件数・返信数が追従するようにする。対象は [issue #216](https://github.com/podhmo/go-classic-mpa-sample/issues/216)。
- [x] **投稿者の動物アイコン**: ユーザー作成時に動物の絵文字を衝突少なめで割り当てて永続化し、HTML/Markdown/CLI で同じ識別子を表示する。対象は [issue #210](https://github.com/podhmo/go-classic-mpa-sample/issues/210)。
- [x] **ローカルモードの author 表示名指定**: `zatu` local mode に `--as` / `ZATUDAN_AS` を追加し、共有 DB への issue/discussion/comment/PR 書き込みを anonymous ではなく表示名つきで記録する。作成経路は `users.created_via` に記録する。対象は [issue #208](https://github.com/podhmo/go-classic-mpa-sample/issues/208)。
- [x] **declscope による Go 構造整理**: `docs/sketch/ja/declscope-rearchitecture.md` に沿って flat package の所有権境界を整理する。対象は [issue #183](https://github.com/podhmo/go-classic-mpa-sample/issues/183)。全件 `-fix` や機械的な prefix rename はせず、小さな package から file 位置・symbol 名・shared 注釈を調整する。
  - [x] **declscope 第一回: export/store/gitrepo/client**: markdown format helper、SQL/transaction 基盤、git 実行/validation/cache、DTO 変換 helper の所有権を整理し、対象 package の production boundary を 0 にする。
  - [x] **declscope 第二回: api/web/cli**: route/command registration を feature file 側へ寄せ、transport/render/output の共有基盤と feature handler の境界を整理する。実施コストではなく所有権の正しさで scope を決め、対象 package の production boundary を 0 にする。
    - [x] **api の route registration を feature file へ移す**: `api.go` が全 handler method を直接参照する構成をやめ、各 resource file が自分の route registration entrypoint を持つようにする。
    - [x] **api の共通 transport/DTO helper を整理する**: pagination、actor、error/write helper、共有 DTO 変換の所有者を `api.go` または専用 file に固定し、feature helper の混在を解消する。
    - [x] **cli の command entrypoint と output 基盤を整理する**: root command から使う feature command entrypoint は明示的に shared にし、issue/discussion/auth/pulls 間で使う output/input helper の所有者を整理する。
    - [x] **web の route registration を feature file へ移す**: `web.go` が全 handler method を直接参照する構成をやめ、workspace/auth/issues/discussions/pulls などの feature file が route registration entrypoint を持つようにする。
    - [x] **web の render/template/fragment 基盤を整理する**: `render.go`・template func・partial/form/error helper の所有者を固定し、page model と renderer method の namespace 違反を解消する。
    - [x] **api/web/cli の test fixture と残件を整理する**: production 0 の後に test 込み declscope も確認し、fixture 集約または明示的な test seam として整理する。baseline は残件の意味を説明できない場合だけに留める。
  - [x] **declscope 第三回: lint 導入と exportedness 整理**: boundary cleanup 完了後の regression 防止、`declscope shrink` の triage、story tag file の扱いを整理する。boundary そのものの残件ではなく issue #183 の lint 化として扱う。
    - [x] **boundary regression の検証導入**: v0.26.0 を pin した declscope 実行を Makefile/検証手順に入れ、新規 crossing を早期に見る。baseline は残件ゼロなので導入しない。
    - [x] **shrink / overexported を triage する**: 本当に unexport できるもの、encoding/json/template/storybook interpreter が必要とするもの、nested module uncertainty を分類し、安全な exportedness 整理だけ実施する。
    - [x] **story tag file の扱いを決める**: `//go:build story` file を declscope の ownership 検証に含める意味と方法を決め、採用しない場合は理由を記録する。
- [x] **zatu agent coordination guide**: `zatudan-agent-guide` skill、階層化された CLI help、共有 DB opt-in 手順、2 cwd での issue/discussion 往復確認を行う。対象は [issue #168](https://github.com/podhmo/go-classic-mpa-sample/issues/168)。CLI/server の既定 DB は cwd の `zatudan.db` のまま維持する。
- [x] **minigo storybook 更新追従**: 最新の `x/storybook`（fixture generation 等）で全 story / app mount / export が動くことを確認し、古い制限由来の迂回実装や手順を素直な使い方へ整理する。見つかった upstream 側の不足は minigo issue へ返す。
- [-] **CSS 構造改善ロードマップ**: `docs/sketch/ja/css-improvement.md` に沿って `internal/web/static/app.css` を段階的に整理する。各段階は `tools/visual-diff.sh update` で baseline を作り、変更後に `check` する小さな PR へ分ける。
  - [x] **CSS audit の fixture gap を埋める**: storybook に workspace/auth、pagination 端ページ、markdown editor runtime state などの観測面を足し、coverage が DOM state を見られるようにする。まず coverage matrix のどこを storybook・visual-diff・実ブラウザに分担するかを `css-improvement.md` に沿って固定する。
  - [x] **CSS dead code audit の第一回を実行する**: repo には audit tooling を常設せず、監査時の一時 script/`npx` で rendered HTML inventory、dynamic class family safelist、CDP rule usage、visual-diff を組み合わせる。確実な custom property/selector だけを小さく消し、fixture gap と fallback は削除しない。
  - [x] **`@layer` を導入する**: 全 rule を `reset` / `base` / `layout` / `components` / `utilities` / `overrides` に分ける。selector/declaration 変更は避け、unlayered 残留と layer 順を確認する。
  - [x] **状態/fallback を native nesting へ寄せる**: `.label-badge` `.toast` `.copy-btn` `.nav-menu` などで hover/focus/reduced-motion/`@supports` を component 近くに集約する。1〜2 段までに止め、見た目を変えない。
  - [x] **残りの状態 rule を native nesting へ寄せる**: 今回の限定対象外に `.site-title` `.site-nav` `.issue-row` `.issue-title` `.comment-action` `.comment-hidden-body` `.reply-details` `.diff .line-no` の hover/focus rule が残っている。`.btn` 全般、`.comment-permalink`、form error、`.markdown-tabs` は別途 scope を決めてから扱う。
  - [x] **logical properties と design token を整理する**: stylelint `property-layout-mappings` を参考に component 単位で inline/block direction へ直し、shadow/scrim/badge pill の重複を semantic token または共通部へ寄せる。viewport 固定配置と 1px clip は例外判断し、`prefers-color-scheme` fallback の削除可否もここで評価する。
  - [x] **visual-diff の長文 story raster noise を減らす**: `StoryDiscussionDetailLong` では同一 CSS の self-check でも timestamp 付近の text raster が 208px 差になることがある。anti-alias tolerance、story 分割、capture 方法のどれで安定化するかを検討し、CSS 差分と noise を機械的に区別できるようにする（落とし穴: `docs/ja/pitfalls.md`）。
  - [x] **CSS invariant test を拡充する**: `TestStaticCSS` に custom property 未定義参照や dynamic class family safelist、layer order などの低コスト invariant を追加する。dead code 検出ではなく regression を防ぐ範囲に留める。
  - [x] **`@scope` の採用可否を再調査する**: 他の CSS 構造改善がすべて完了した後に着手する。Baseline status と browser support policy を確認し、policy を満たす場合だけ spike の要否を判断する。現時点では実装しない。
- [x] **interface 境界の再設計**: `docs/sketch/ja/interface-consumer-review.md` に沿って、consumer package に置かれた巨大 interface を実際の利用単位へ直す。`owner-improvements.md` §3.3 の interface 分割と ScopedStore 再利用もここに統合する。
  - [x] **API handler の生成を composition root へ移す**: `web.New` の内部で `api.New` を組み立てるのをやめ、`cmd/zatudan` で API handler を作るか完成済み handler を注入する。これにより `web.Store` が `api.Store` の上位セットになる必然性を外す。
  - [x] **API/web の workspace scoped backend 化**: `/w/{slug}` 配下の handler が unscoped store と手書き `requireScope` に依存する構造をやめ、workspace に束縛された backend/factory を受け取る形へ寄せる。`store.ScopedStore` の再利用を優先しつつ、consumer interface factory が必要かは実装時に判断する。
  - [x] **api/web/cli の巨大 interface を resource/role 単位へ分割する**: `api.Store` / `web.Store` / `cli.backend` を provider メソッドの union ではなく、利用文脈ごとの小さな contract に分ける。consumer が呼ばない `MarkMerged` や不要な non-versioned update を外し、fake/storybook の全件実装負担を減らす。

Guides referenced below are in the `modern-web-guidance` catalog (`.agents/skills/modern-web-guidance/`): run `npx -y modern-web-guidance@latest retrieve "<id>"` before implementing. Prefer declarative HTML/CSS; JavaScript is allowed only when its behavior can be verified via the storybook (`docs/ja/decisions.md` "JavaScript 方針") — entries marked **JS** need a `/static/` external file (CSP `script-src 'self'`; inline `<script>` stays blocked). When the first JS file lands, update the "No JavaScript." claim in `layout.html`'s footer.
