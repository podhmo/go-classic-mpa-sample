# CSS の dead code 整理とスコープ設計リファクタリング調査

調査日: 2026-12-12。対象は main `e521a0e`（2026-12-10）時点の `internal/web/static/app.css` と storybook。目的は、CSS を安全に削除・整理するための手順と、スコープを意識した構造への移行案を決めること。描画性能と visual-diff の確立済みの話は `rendering-and-visual-diff.md`、ブラウザ自動化の使い分けは `browser-tools.md` を正とする。ここでは重複を避けて「削除判定」「構造改善」「次の改善候補」に絞る。

## 結論を先に

1. 調査時点では「明らかに dead」と断定できる class selector は見つからなかった。fixture gap を埋めた後の第一回 audit では、現行 markup/JS では発生し得ない `fieldset.field:has(:is(:user-invalid, [aria-invalid="true"]))` だけを削除した。custom property 側に未参照の定義はない。
2. ただし CSS は **約 55KB / 2,342 行 / 309 style rules / 349 selectors / 1,046 declarations** に育っている。`@layer` がなく、component・状態・media query・fallback がファイル末尾に追記型で混ざり始めている。削除より先に、**cascade layers + native nesting による局所化**を入れる価値が高い。
3. dead code 判定は coverage 単体でやらない。**「rendered HTML の静的在庫」「動的 class family の safelist」「CDP rule usage の union」「visual-diff」**の 4 点セットにする。coverage は削除の証明ではなく、fixture gap と検証盲点を見つける装置。
4. `@scope` は donut scope / scope proximity に魅力があるが、Baseline 2026 newly available で、2026-12 時点ではまだ widely available ではない。2026-12-12 の support policy では **Baseline newly available の機能は採用しない**ことになった。まず `@layer`（2022 以降 widely available）と CSS nesting（2023-12 cross-browser、2026 時点で widely available）を使い、`@scope` は他の CSS 改善完了後に再調査する。
5. ファイル分割・バンドル・minify は今も不要寄り。gzip 後は約 14.2KB で、versioned URL + immutable cache 済み。性能上の主問題は既に解決している。まずは単一ファイルの中で layer と component 境界を作る。

## 現状の棚卸し

### 定量

`app.css` の ad-hoc 解析（css-tree / Project Wallace analyzer / stylelint）では:

| 指標 | 値 | 解釈 |
|---|---:|---|
| サイズ | 54,907 bytes（gzip 約 14,237 bytes） | immutable cache 済みなら初回以外はほぼ無視できる |
| 行数 | 2,342 行 | 単一ファイルとしては読み切りが難しい規模 |
| style rules | 309 | keyframes 内 `to`/`from` を含めると 313 nodes |
| selectors | 349（unique 305） | grouped selector が 40 個分ある。coverage は rule 単位なので grouped selector の個別生死は分からない |
| declarations | 1,046（unique 541） | 半分近くは再利用・状態差分。重複 = 即悪ではない |
| custom properties | 74 種 | `var()` 未参照の定義は見えない。`--label-color` / `--toast-lift` は外部注入の入力変数 |
| `@media` | 31 | うち `@media (hover: hover)` が 21。状態を component に寄せる余地が大きい |
| `@supports` | 7 | fallback 意図がコメント付きで残っている。不用意に消せない |
| stylelint `no-descending-specificity` | 12 件 | 一部は意図的な component 内 override。機械修正はしない |
| stylelint `property-layout-mappings` | 168 件 | physical → logical の最大の機械的差分候補。ただし viewport 固定配置や正方形アイコンは例外がありうる |

### 構造上の特徴

現行ファイルはおおよそ次の順序になっている。

1. design token / theme（light/dark fallback 込み）
2. reset 的な box-sizing、base typography、header/nav
3. button、badge、tabs、form、list、detail、comment
4. markdown、error、view transition、responsive/touch
5. Pull requests / diff
6. markdown editor、responsive nav

問題は「header/nav」が前半と末尾に分かれ、「responsive」が全局末尾と component 内に混在し、「PR/diff」が共通 component 群の後に追加されていること。悪い構造というより、機能追加を安全に進めた結果の追記型構造に見える。

### class 利用の静的在庫

storybook が返す rendered HTML 側で見ると、CSS 側に selector がない class は 23 個あった。ただし性質がかなり違う。

- **外部生成物由来**: `language-go`, `markdown-icon*`, `mr-2` — goldmark / syntax highlight / alert icon 側の出力。CSS が無くても困らないなら触らない。
- **意味付け・構造フック**: `comment-author`, `comment-count`, `comments`, `diff-line`, `diff-ctx`, `diff-truncated`, `discussion-list`, `reply-collapsed` など。今は無スタイルでも、DOM 構造や state を表す意図がある。
- **form/label 系の命名残り**: `form`, `form-inline`, `issue-form`, `label-admin-form`, `label-list`, `label-row`, `label-scope` など。将来のスタイル対象か、単なる命名残りかが不明確。

逆に、静的 render には出ないが CSS にあるのは次の 9 class だった。

`btn-disabled`, `comment-new`, `markdown-preview`, `markdown-preview-empty`, `markdown-tab`, `markdown-tabs`, `toast`, `toast-close`, `toast-message`

これらは dead ではない。

- `btn-disabled` は pagination の端ページで server-render される。middle page の story しかなければ fixture gap。
- `comment-new` は partial-submit / SSE が付ける runtime state。
- `markdown-preview*`, `markdown-tab*` は markdown editor JS が生成する。
- `toast*` は toast.js が生成する。visual-diff は `toast()` を直接起動してこの穴を埋めている。

なお調査時点の storybook には workspace 管理画面と auth form の story がなかった。raw template 上の `workspace-*`, `auth-form`, `auth-switch` はこの棚卸しではカバーできていなかった。これは dead code ではなく fixture gap だった。

**含意**: 今の CSS に大きな死骸があるというより、「fixture/state coverage が薄い場所」と「無スタイルの semantic class の扱い」が未定なことが主要課題。

この調査に続く fixture gap 対応では、`StoryWorkspaceList` / `StoryWorkspaceFormErrors` / `StoryAuthLogin` / `StoryAuthRegisterErrors` / `StoryIssueListPagedFirst` / `StoryIssueListPagedLast` / `StoryIssueFormMarkdownEditor` を追加した。したがって inventory を再実行するときは、workspace/auth form と pagination 端ページの `btn-disabled` は static render 側で観測できる。markdown editor の visible/empty preview は静的 HTML を偽造せず、visual-diff の `StateMarkdownPreview` / `StateMarkdownPreviewEmpty` で観測する。

## 第一回 audit 実行結果（2026-12-12）

fixture gap 対応後の 65 story を対象に、監査時だけの一時 script で rendered HTML inventory、custom property graph、CDP `CSS.startRuleUsageTracking` を実行し、変更前後で `tools/visual-diff.sh update all` / `check all` を走らせた。raw JSON・ screenshot・一時 script は repo に残さない。

- **rendered HTML inventory**: CSS 側 138 class のうち static render に出ないのは `comment-new`, `markdown-preview`, `markdown-preview-empty`, `markdown-tab`, `markdown-tabs`, `toast`, `toast-close`, `toast-message` の 8 個だけだった。全部 JS runtime state family なので safelist 扱いで削除しない。pagination 端ページの `btn-disabled`、workspace/auth form は fixture gap 解消済みで観測できた。
- **custom property**: 定義 74 個はすべて通常 property から直接または transitive に参照されていた。CSS 内未定義の `--label-color` / `--toast-lift` は template/JS からの外部入力なので dead ではない。削除対象なし。
- **CDP rule usage**: 削除前の 309 style rules のうち 273 rules を、desktop light pass、narrow+dark+reduced-motion+no-hover+coarse-pointer pass、主要 interaction（dialog/copy/toast/markdown preview/details/focus/scroll）で観測した。残りは今回削除した fieldset ruleを除き、pseudo-state、SSE/POST runtime state、`@supports not` fallback、view-transition pseudo、environment media、browser coverage が弱い pseudo-element に分類できる。coverage 未到達だけを理由には削除しない。
- **削除**: `fieldset.field:has(:is(:user-invalid, [aria-invalid="true"]))`。現行の `<fieldset>` は issue/discussion の optional label checkbox と pull merge method radio だけで、server-rendered `aria-invalid="true"` はなく、constraint validation が発生する `required` / `pattern` なども持たない。merge method radio は最初から1つ checked なので、form-errors.js 経由の client-side `aria-invalid="true"` も発生しない。
- **判断保留**: CSS を持たない semantic/structure class（`diff-ctx`, `reply-collapsed`, form/label/workspace 系）の扱いは dead code ではなく別タスクの分類対象。grouped selector の片側だけの生死や `.nav-menu .site-nav .inline-form` のような重複 override は rule coverage では証明できないので、今回は残し、layer 化後の重複統合で扱う。

## dead code の認識方法

### 1. まず静的な在庫を取る（ただし raw template を信用しない）

この repo の Go template には、HTML 属性内で quoted string を持つ action が入る。

```gotemplate
<a class="tab {{if eq .Filter.Status "open"}}tab-active{{end}}" ...>
```

単純な regex で `class="..."` を取ると最初の `"open"` で attribute が終わったように見え、`eq` などの偽 class が出る。**dead code 判定の入力は raw template ではなく、storybook / 実 app が render した HTML を優先する**。

raw template 側は動的 family の発見に使う。

現状把握している動的 family:

| family | 展開例 | 備考 |
|---|---|---|
| `badge-{{status}}` | `badge-open`, `badge-closed`, `badge-merged` | issue/discussion/pull で共通 |
| `badge-file-{{.StatusLetter}}` | `badge-file-M/A/D/R` | `M/A/D/R` は storybook fixture 済み |
| `diff-{{.Kind}}` | `diff-meta/hunk/ctx/add/del` | `ctx` は無スタイルだが意味のある state class |
| `markdown-alert-*` | `note/tip/important/warning/caution` | goldmark-alert が生成 |
| JS runtime state | `comment-new`, `markdown-preview*`, `toast*` | 静的 render に出なくてよい |
| attribute state | `[data-copied]`, `[data-failed]`, `[aria-selected]`, `[hidden]` | class grep だけでは見えない |

### 2. custom property は別系統で調べる

custom property の dead code は selector coverage では分からない。次の 3 集合を比較する。

1. `--x: ...` の定義
2. `var(--x)` の参照
3. template/JS が外部注入する入力変数

この repo では `--label-color`（label badge の inline style）と `--toast-lift`（toast.js）が「CSS 内では未定義だが外部入力として正しい」例。逆に、定義済みで参照ゼロなら最有力の dead code になる。前回の `--danger-hover` 削除はこの型。

### 3. CDP rule usage tracking を「補助証拠」にする

実ブラウザ側の確認は Playwright の byte coverage より、CDP の rule usage tracking が扱いやすい。

```text
DOM.enable
CSS.enable
CSS.startRuleUsageTracking
# story を順に開くたびに CSS.takeCoverageDelta を取り、start/end offset で union
```

storybook の全 story に加えて、少なくとも次の matrix を意識する。

- light / dark
- desktop / narrow viewport
- reduced motion / no-preference
- hover/focus/user-invalid など pseudo-state
- details open/closed
- copy success/failure、toast、dialog open
- pagination の端ページ
- markdown editor の JS 生成状態

2026-12-12 に、この matrix の観測分担を次のように固定する。重要なのは、client runtime state を server-rendered fixture へ偽造しないことである。coverage は DOM state を「どこかで観測できたか」を追い、削除証明には使わない。

| 観測面 | storybook fixture | visual-diff | 実ブラウザ検証（verify-ui / CDP audit） |
|---|---|---|---|
| server-rendered な画面と状態（workspace 管理、auth form、pagination 端ページなど） | **正**。story を足して rendered HTML inventory に出す | 全 story 撮影で見た目回帰を見る | route/store/status code が本質のときだけ補助的に使う |
| markdown editor の初期状態（Write tab、preview は hidden） | markdown 本文を持つ form story を用意し、browser 上で JS が拡張した後に見る | 通常の story 撮影でカバー | 不要（見た目だけなら storybook で足りる） |
| markdown editor の preview runtime state（`.markdown-preview`、`.markdown-preview-empty`、`textarea[hidden]`、`aria-selected`） | 静的 fixture に偽造しない。preview 用の本文を持つ form story だけ置く | **正**。storybook の app mount が `POST /preview` を返せるので、tab click 後の State shot を撮る | preview fetch failure、CSP、実フォーム上の draft 連携など挙動の確認に使う |
| toast / copy success / dialog open の見た目 | 静的 fixture にしない | **正**。既存の State shot で操作して撮る | 生成経路（partial POST、clipboard 権限）を確認するときだけ使う |
| POST/SSE が付ける runtime state（`.comment-new`、submit progress、copy failure の `[data-failed]`） | 静的 fixture にしない | 見た目だけ必要なら DOM を直接操作した臨時 shot に留める | **正**。実 store、PRG、SSE、network failure を通して確認する |
| pseudo-state・環境 matrix（hover/focus/user-invalid、dark/narrow/reduced motion/coarse pointer） | server-render できる open/invalid state だけ story にする | light/dark は全 story、narrow/coarse pointer は代表 story と nav open/closed を touch 付き 360px viewport で撮る | **正**。CDP rule usage を取るときに実際に hover/focus/入力/viewport/emulation を駆動する |
| dynamic class family・attribute state（`badge-file-*`、`diff-*`、`[hidden]` など） | 代表的な展開形を story に出す | story 撮影で意図しない欠損を見る | coverage の safelist 判定材料にする。dead code 判定はしない |

この分担では、workspace/auth/pagination edge は storybook fixture の追加で埋める。markdown editor は「preview に必要な本文を持つ story」だけを fixture として足し、visible preview / empty preview は visual-diff の操作シナリオで観測する。`.comment-new` のような POST/SSE 生成 state は storybook fixture を増やす対象ではなく、実ブラウザ検証側の観測面として残す。

今回の ad-hoc 実行（light desktop + 主要 interaction のみ）では、309 style rules のうち 61 rules が未到達だった。ただし内訳はほぼ次の説明可能な群で、dead code 候補にはならない。

- hover/focus/user-invalid など未操作の pseudo-state
- dark mode fallback の `:root`
- reduced motion / coarse pointer / narrow viewport など環境 media
- `@supports not (...)` fallback（現在の Chrome では条件が false）
- view transition pseudo-element / keyframes
- 未実行の JS failure state（`data-failed` など）
- closed `<details>` の中だけに効く rule

### 4. coverage の罠

**rule usage は selector 単位ではなく rule 単位**。例えば:

```css
.btn-disabled,
.btn[disabled] { ... }
```

`.btn-disabled` が一度も出なくても、disabled button があれば rule 全体が used になる。grouped selector の片側だけが dead でも coverage では分からない。監査時だけ selector を分解するか、rendered HTML の静的在庫と併用する。

その他の罠:

- pseudo-element・keyframes・view-transition は rule usage の観測が弱い、または別扱いになる
- navigation をまたぐ coverage はブラウザ内部の stylesheet instance が変わるため、URL ではなく **stylesheet text / offset** で union する必要がある
- Playwright の CSS coverage を使った ad-hoc 実行では、同じ URL の entry が navigation ごとに複数返り、最後の entry だけが usage を持つ見え方になった。再現条件が不安定なので、この repo では既報どおり raw CDP の rule usage を使うほうがよい
- coverage は「発火しなかった」ことしか言えない。`@supports not` fallback は現行 Chrome では永遠に発火しないが、削除対象ではない

### 5. 削除するときの順序

安全な順番は次のとおり。

1. **visual-diff baseline を先に撮る**: `tools/visual-diff.sh update`
2. **custom property の未参照定義**を消す（影響範囲が最も小さい）
3. **rendered HTML / raw source / JS / tests のどこにも出ない selector**を、動的 family safelist 付きで消す
4. **同一見た目の重複 rule を統合する**（削除ではなく構造変更。visual-diff が主な保証）
5. **無スタイル class を markup から消すか、意味付けとして残すかを決める**（CSS dead code とは別タスク）

各 batch の後に `tools/visual-diff.sh check`。必要なら `go test ./...`。CSS だけの変更でも `TestStaticCSS` が typography / content-visibility の invariant を見てくれる。

## ツール比較

| 方法 | 強い点 | 弱い点 | この repo での扱い |
|---|---|---|---|
| rendered HTML の静的 class 棚卸し | 速い、動的 family を人間が分類できる | state coverage がない | 第一歩。必須 |
| PurgeCSS | 実績がある、safelist がある | runtime 生成 class は消しやすい。raw Go template の extractor を自前で書く必要がある | 継続導入は不要。試すなら rendered HTML を入力にし、safelist を明示 |
| UnCSS | jsdom 上で JS を少し実行できる | 最終リリースが古く、modern HTML/CSS（popover, details, anchor positioning 等）との相性が不安。interaction state は扱えない | この repo には向かない |
| Playwright CSS coverage | 実ブラウザの byte coverage が取れる | navigation/stylesheet instance の扱いが不安定。byte coverage は rule/selector 判定に直結しない | 補助。raw CDP を優先 |
| CDP `CSS.startRuleUsageTracking` | rule offset が取れ、delta を union できる。chrome-devtools/playwright 両方から呼べる | Chromium だけ。pseudo-state/環境 matrix は自分で駆動が必要 | 既存調査と同じく本命 |
| Project Wallace css-code-coverage / analyzer | coverage の整形、selector/specificity/token の定量化ができる | coverage 側は experimental。npm 依存 | CI 常設ではなく、監査時の `npx`/一時利用が合う |
| stylelint | duplicate/descending specificity/logical property/unknown property を機械化できる | 既定ルールをそのまま入れると意図的 fallback や viewport 物理配置まで炙り出す。npm toolchain を常設するかの判断が要る | ad-hoc 監査のみ。repo/CI には導入しない（2026-12-12 決定） |
| visual-diff | 見た目を壊したかの最終証拠になる | dead code そのものは検出しない | CSS 削除・並べ替え時の必須安全網 |

repo の方針（single Go binary、npm pipeline を常設しない）を考えると、**常設 linter より「監査手順と invariant test」を育てる方向が合う**。raw 出力や生成物はコミットしない。

## スコープを意識したリファクタリング方針

### 採用したい基本形: BEM ではなく layer + nesting + low-specificity

modern-web-guidance の css ガイドは、BEM で specificity を管理するより cascade layers と `:where()` を使う方向を推している。この repo の class は既に component root 命名（`.comment`, `.issue-row`, `.diff-file`）が多く、BEM 全面導入は不要。

最初の layer 案:

```css
@layer reset, base, layout, components, utilities, overrides;
```

- `reset`: box-sizing など最小限
- `base`: typography, link, form control, focus ring
- `layout`: container, header, nav, main-content
- `components`: buttons, badges, forms, cards, comments, markdown, PR/diff
- `utilities`: `.muted`, `.visually-hidden` など少数
- `overrides`: 例外的な page-specific 調整だけ

重要なのは、**unlayered style は layered style より優先される**こと。一部だけ layer 化すると cascade が読みにくくなる。見た目を変えない移行でも、原則として全 rule を layer に入れる big-bang か、層ごとの完全な移行にする。visual-diff は必須。

なお modern CSS ガイドは global reset を避ける方向だが、現行の `*, *::before, *::after { box-sizing: border-box }` はこの app では実害が少ない。web components を導入しない限りは pragmatic な例外として残し、layer 化の際に大きな議論へ広げないほうがよい。

### nesting で状態を component の近くへ寄せる

今は `@media (hover: hover)` が 21 個あり、base rule から離れた場所に状態が散らばっている。native nesting は 2023-12 に cross-browser 化し、2026 時点では widely available なので、プリプロセッサなしで使える。

例えば `.label-badge` は base / focus / hover / motion が別々の場所に見える。これを component 単位でまとめる:

```css
.label-badge {
  /* base style */

  &:focus-visible {
    max-inline-size: 100%;
  }

  @media (hover: hover) {
    &:hover {
      max-inline-size: 100%;
    }
  }

  @media (prefers-reduced-motion: no-preference) {
    transition: max-inline-size 0.3s;
  }
}
```

文字数や at-rule 数が劇的に減るわけではない。価値は**「この component の状態を全部ここで読める」**こと。nesting の深さは 1〜2 段に止め、descendant を深く追う必要があるものは component root class を増やす。

### `@scope` は採用せず後で再調査する

`@scope` は scope root と scope limit による donut scope、さらに scope proximity を cascade に導入する。nested theme や card のように「一番近い親の scope を勝たせたい」問題に強い。

ただし MDN では 2026-03 からの Baseline newly available。widely available ではない。2026-12-12 の support policy では Baseline newly available の機能を採用しないことになったため、現時点では spike も行わない。

現実的な順序:

1. まず `@layer` + nesting で component 境界を作る
2. 他の CSS 改善が完了した後に、Baseline status と必要性を再調査する
3. widely available になり、`.markdown-body` の typography や nested comment/theme のような proximity が意味を持つ場所で利益が残るなら、その時点で spike するか判断する

```css
/* 例: 将来の再調査で検討する形。現時点では採用しない */
@scope (.markdown-body) {
  p, li, blockquote {
    max-inline-size: 75ch;
    text-wrap: pretty;
  }
}
```

### specificity の扱い

現状の大半は class 1 個程度で、大きな specificity war にはなっていない。一方で、次のような高めの selector は意図が読みにくい。

- `.field:has(:is(...):is(...)) > :is(label, legend)`
- `.comment-list:has(> .comment:nth-child(50)) > .comment:nth-child(n + 3) .comment-body`
- `.nav-menu .site-nav .inline-form .btn`

完全に消す必要はないが、component の責務を分けた後は、state class や親の data 属性で読みやすくできるか再検討する。例えば long-thread 判定を CSS の `:has()` に残すのは意図的なので、無理に JS class に置き換えない。CSS で書けるなら CSS に寄せる方針は現行通りでよい。

## 具体的な改善候補（優先度順）

### A. cascade layers を入れる（見た目不変の構造変更）

最初にやるならこれ。目的は削除ではなく、今後の削除・移動を安全にすること。

作業手順案:

1. visual-diff baseline を撮る
2. 全 rule を現行の出現順のまま適切な layer に分ける
3. まず selector や declaration を変えず、`@layer` と section 移動だけに留める
4. light/dark check + `go test ./...`

落とし穴: unlayered style は layered style より強い。移行中だけ見た目が変わった場合は、layer 化漏れか layer order の間違いを疑う。

### B. component ごとに state/fallback を nesting へ寄せる

対象になりやすいのは:

- `.label-badge` / `.category-badge`
- `.toast`
- `.copy-btn`
- `.back-to-top`
- `.nav-menu`
- `.tab` / `.tabs`

`@supports` fallback は消さず、component 内で base/fallback/enhanced の順に読めるようにする。コメントに書かれている browser support の根拠を削らない。

### C. 無スタイル class の扱いを決める

CSS がない class 全てを消すのは危険。`diff-ctx` や `reply-collapsed` のように semantic state として意味がある。一方、`form-inline` や `label-row` のように、使う予定がない命名残りなら markup 側の noise になる。

2026-12-12 に決めたルール:

- **見た目上必要なもの**: CSS を足す
- **JS/test/partial target が使う behavior hook**: `data-*` へ寄せる
- **semantic stateとして意味があるもの**: class に残してよい。ただし ui-rules か component コメントで「無スタイル intentional」と書く
- **どれでもないもの**: markup から消す

これは CSS 削除と混ぜず、別 PR にしたい。

### D. flow-relative property へ段階移行する

stylelint の `property-layout-mappings` 試行では 168 件出た。ただし全部を機械修正しない。

優先して直しやすいもの:

- `border-left` → `border-inline-start`（blockquote, markdown alert）
- `padding-left` → `padding-inline-start`（markdown list）
- `margin-left` → `margin-inline-start`（nav menu の矢印など）
- `margin-top/bottom` → `margin-block-start/end`
- `width` → `inline-size`、`height` → `block-size`（レイアウト用途）

例外的に残してよいもの:

- viewport に物理的に固定する toast/back-to-top の `top/right/bottom/left`（RTL で位置を反転したいかを個別判断）
- 正方形アイコンや visually-hidden の 1px クリップ（physical な意味が強い）
- scroll や overflow の物理方向が UI 上の意味を持つ場所

変換は component 単位の小さな PR に分け、visual-diff で確認する。stylelint の autofix は shorthand まで広く触るので、最初は使わない。

### E. design token の重複と hardcoded visual effect を減らす

token 自体は健全だが、次は改善余地がある。

- `box-shadow` / 黒 translucent scrim が数パターン直書き（dialog, toast, nav, header, back-to-top）
- `background: var(--surface, #fff)` のような古い fallback が残っている可能性
- label/category badge の pill style がほぼ重複
- `badge-answered` / `badge-answer` が同じ見た目の別名

やりすぎない範囲で:

- `--shadow-sm/md/lg` や `--scrim` の semantic token を足す
- pill 共通部を grouped selector か共通 class に寄せる
- badge variant は「意味が違うなら別名のまま」「同じ意味なら統合」を決める

### F. theme fallback は widely available policy に基づき整理候補にする

light/dark token は 3 系統で定義している。

1. raw `--*-light` / `--*-dark`
2. `prefers-color-scheme` fallback
3. `light-dark()`

`light-dark()` は 2024-05 以降 Baseline widely available（一部注記あり）で、2026-12-12 にこの repo は Baseline newly available の機能を採用しない方針を決めた。したがって `prefers-color-scheme` fallback は削除候補にできる。ただし視覚互換の中心なので、layout/nesting の構造変更とは分けた小さな PR で visual-diff を確認しながら行う。

第一弾では触らず、logical property / token 整理の前後で別途判断する。

### G. ファイル分割は後回し

分割候補はある。

- `tokens/base.css`
- `components.css`
- `markdown.css`
- `pulls-diff.css`
- `motion.css`

ただし、複数 `<link>` をページごとに出し分ける仕組みが必要で、`@import` を使うと waterfall になる。現在は gzip 約 14.2KB + immutable cache なので、分割で得る性能は小さい。split は「app.css が 100KB を超えた」「PR/diff CSS が全体の半分になった」「page-specific asset 配線を別理由で作る」などの trigger が出てからでよい。

### H. CSS invariant test を増やす

既に `TestStaticCSS` は px font-size、root font-size、content-visibility の placeholder などを固定している。同じ方針で増やせるもの:

- `var(--x)` の未定義参照を検査（allowlist: `--label-color`, `--toast-lift`）
- dynamic class family の safelist を test data として固定（`badge-file-M/A/D/R`, `diff-meta/hunk/ctx/add/del` など）
- `@layer` 導入後は layer 名と順序を固定
- `content-visibility` / reduced-motion / focus-visible のような accessibility invariant を必要なものだけ追加

これは dead code 検出そのものではないが、「消していいもの」と「壊してはいけないもの」を repo 側に残す方法として安い。

## 推奨ロードマップ

1. **docs だけ先に確定**（この文書）。browser support policy と「coverage を dead code 判定に使わない」既存方針を踏襲する。
2. **ad-hoc 監査の準備**: repo には script を常設せず、監査時の一時 script/`npx` で rendered story HTML + raw source から class/custom property inventory を出し、CDP rule usage と照合する。
3. **layer 導入 PR**: 見た目不変。declaration はほぼ触らない。
4. **nesting / section 再編 PR**: component ごとに小分け。visual-diff 必須。
5. **dead code 削除 PR**: inventory で確実なものだけ。現時点では大量削除は期待しない。
6. **logical property / token 整理 PR**: 手作業で意味判断しながら。
7. **`@scope` の再調査**: 1〜6 が完了した後。現時点では実装せず、Baseline status と必要性を確認して spike の要否を判断する。

## 参考にした一次情報

- MDN `@scope`: Baseline 2026 newly available、donut scope、scope proximity、`:scope` specificity
  <https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/At-rules/@scope>
- MDN `@layer`: Baseline widely available since 2022-03、unlayered style は layered style より強い
  <https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/At-rules/@layer>
- MDN CSS nesting / `&`: cross-browser since 2023-12
  <https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/Selectors/Nesting_selector>
- modern-web-guidance `css`: cascade layers、`:where()`、overmatching 回避、`@scope`、design token tier
- PurgeCSS safelist: runtime 生成 class は見つからないため safelist / 完全な class 名が必要
  <https://www.purgecss.com/safelisting>
- UnCSS README: jsdom + page-load JS だけで、click 等の interaction state は扱えない
  <https://github.com/uncss/uncss>
- Playwright Coverage API: Chromium only、CSS coverage は stylesheet text と byte ranges
  <https://playwright.dev/docs/api/class-coverage>
- Project Wallace css-code-coverage: browser coverage の post-process。複数 URL report の mergeなど
  <https://github.com/projectwallace/css-code-coverage>
- Stylelint rules: `no-duplicate-selectors`, `no-descending-specificity`, `property-layout-mappings`
  <https://stylelint.io/user-guide/rules/>
