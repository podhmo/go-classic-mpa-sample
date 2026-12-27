# `@scope` 採用可否の事前調査

調査日: 2026-12-13。対象は main `bcb5136` 時点の `internal/web/static/app.css`、templates、および公開されている Baseline/browser 情報。結論だけの正は `docs/ja/decisions.md` の「`@scope` 採用可否の事前調査」に置き、この文書には selector 単位の棚卸しと mechanics の補足情報を残す。実装や spike は行わない。

## support policy との照合

- **結論: 現時点では採用も spike もしない**。`@scope` は Baseline 2026 newly available（2026-03-24 から）。web-features の見通しでは widely available は 2028-09-24 であり、この repo の「Baseline newly available の機能は採用しない」方針をまだ満たさない。
- **最新 browser では使えるが policy は変わらない**: 2026-12-13 時点の stable は Chrome/Edge 159、Firefox 162、Safari 27.2 で、いずれも Baseline 判定上の必要版を超えている。ただし採用基準は「今の最新版で動くか」ではなく Baseline status なので、実装・spike ともに行わない。
- **初期実装版と Baseline 判定版を混同しない**: 生の at-rule だけなら Chrome/Edge 118、Safari 17.4、Firefox 146 から使える。一方 web-features の `scope` は `CSSScopeRule` と `@scope` 内 nesting selector (`&`) の semantics も含むため、Baseline 判定上は Chrome/Edge 143、Firefox 146、Safari 26.4 になる。Safari 26.0〜26.3 は input/textarea への適用不足で partial implementation 扱い、Chrome/Edge 143 は `&` を `:where(:scope)` として扱う semantics の floor になっている。
- **再調査 trigger**: `@scope` が Baseline widely available になる、repo の support policy が変わる、または nested theme/component 状態の衝突が実害として出るまで実装しない。今回の調査だけで「現行 policy では不採用」と判断できるため、最小 spike plan も作らない。

参考: [MDN `@scope`](https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/At-rules/@scope)、[web-features explorer `scope`](https://web-platform-dx.github.io/web-features-explorer/features/scope/)、[caniuse css-cascade-scope](https://caniuse.com/css-cascade-scope)、[Firefox 146 release notes](https://developer.mozilla.org/en-US/docs/Mozilla/Firefox/Releases/146)。

## 現行 selector の棚卸し

実際の衝突や読みにくさは小さく、layer/native nesting/class 命名で大半は十分に管理できている。`@scope` で意味がありそうなのは「ベース rule が一部 subtree へ漏れ、reset/override で打ち消している」2系統だけだった。

| 分類 | 具体 selector | 棚卸し |
| --- | --- | --- |
| `@scope` で解決できる | `.markdown-body code` / `.markdown-body pre code` | inline code の background/border/padding が `pre code` にも当たり、後者で transparent/0/padding 0 へ reset している。`@scope (.markdown-body) to (pre)` なら box 系装飾を pre 配下から除外できる。font-family/font-size は pre 内でも必要なので、全 declaration を無条件移動できるわけではない。 |
| `@scope` で解決できる | `.field > label` / `.label-picker > .label-option` | label picker の `<label class="label-option">` は generic field label の display/font-weight/margin に一度当たり、専用 rule で flex/weight/margin を上書きしている。`@scope (.field) to (.label-option)` で generic rule から除外できるが、浅い 1 箇所の override なので得は小さい。 |
| `@scope` でも解決しない | `.comment-list:has(> .comment:nth-child(50)) > .comment:nth-child(n + 3) .comment-body` | 複雑さは subtree 境界ではなく、件数・順序・accessibility を条件にした content-visibility 制御にある。`@scope` は兄弟数や nth-child 条件を簡単にしない。 |
| `@scope` でも解決しない | `.copy-btn` 内の `.comment:hover &` / `.comment:focus-within &` | parent の hover/focus 状態で child を出す挙動であり、scope root/limit の問題ではない。native nesting の逆参照としては既に局所的。 |
| `@scope` でも解決しない | `.copy-btn[data-copied] + .copy-tip` / `.issue-actions .btn[data-copied] + .copy-tip` | adjacent sibling と state attribute の結線であり、scope で除去できる結合ではない。comment header と issue actions の重複は component 抽出の問題。 |
| `@scope` でも解決しない | `.comment:target` / `.comment-new` | 同じ ring を anchor target と JS 付与 state に適用しているだけで、衝突ではない。共通化するなら selector list か token でよい。 |
| `@scope` でも解決しない | `.issue-actions .btn` / narrow viewport の `.issue-actions .btn, .issue-actions .inline-form ...` | base component を page context と viewport で調整している。`@scope` は responsive 条件や layer 間の勝敗を整理しない。 |
| `@scope` でも解決しない | `.nav-menu` 内の `.site-nav` / `.site-nav .inline-form .btn` | narrow viewport 用の overlay layout で、条件は media query。scope proximity ではなく layout override の問題。 |
| `@scope` でも解決しない | `.label-badge` の `--label-color` 参照 | DB 由来色を inline custom property で受け取る設計であり、selector scope の問題ではない。 |
| 現行構造で十分 | `.btn` / `.btn-primary` / `.btn-danger` / `.btn-quiet`、`.card`、`.badge` / `.badge-open` / `.badge-closed` / `.badge-merged` | アプリ全体で再利用する primitive/state class であり、global に置く意図が明確。layer と exact modifier で十分。 |
| 現行構造で十分 | `.site-nav > a:not(.btn)` / `.site-nav > a[aria-current="page"]:not(.btn)` | direct child と attribute state で既に絞れており、余分な descendant matching はない。 |
| 現行構造で十分 | `.breadcrumb > ol > li + li::before` | 構造と generated separator の結線は意図的。`@scope` で DOM 結合が弱まるわけではない。 |
| 現行構造で十分 | `.comment` / `.comment-reply` / `.comment-hidden` / `.comment-hidden-body .comment-body` | nested reply が `.comment` の base を共有するのは意図的で、semantic modifier も明示されている。衝突ではない。 |
| 現行構造で十分 | `.diff .line-no` / `.diff .line-text` / `.diff-hunk .line-text` / `.diff-add` / `.diff-del` | diff table 内の部品名と state が explicit。複数 diff-file 間で同じ見た目を共有することが目的なので scope は不要。 |
| 現行構造で十分 | `.markdown-alert-note/tip/important/warning/caution` と各 `.markdown-alert-title` | variant class が明示され、plain blockquote とは別要素（goldmark-alert は `div.markdown-alert` を生成）なので衝突していない。 |
| 現行構造で十分 | `.field:has(> :user-invalid) > .field-error-pending` / `.field:has(:is(...)) > :is(label, legend)` | validation state の selector は複雑だが、scope ではなく `:has()`/state pseudo-class の表現力が主題。 |
| 現行構造で十分 | `.visually-hidden` / `.skip-link` / `.muted` | utility は global 適用が目的であり、scope すると利用側ごとの例外が増える。 |

## `@scope` mechanics がこの repo に与える影響

- **scope root/limit**: standalone `@scope (root) to (limit)` なら root は inclusive、limit は exclusive。root 内だが limit subtree には入らない対象を選ぶ donut scope に使える。inline `<style>` 版もあるが、この repo では外部 `app.css` と CSP 方針があるため、将来使うとしても standalone block だけを検討する。
- **inheritance は漏れる**: `@scope` は selector 適用範囲を絞るだけで、root/limit 内で設定した inherited property は limit の外側の子孫へも継承され得る。色や font の隔離機構としては使えない。
- **specificity**: scoped rule 内の bare selector と `&` は `:where(:scope)` が前置された扱いで scope root 自体の specificity を足さない。明示の `:scope` は pseudo-class なので specificity を足す。`&` semantics に engine/version 差があったため、将来使うなら Baseline 判定版を確認し、少なくとも `&` を使う rule は主要 engine で computed style を検証する。
- **proximity**: 同じ対象に複数 scope が競合したとき、DOM tree 上で近い scope root が勝つ。ただし importance/cascade layer/specificity など上位の基準が先に効くため、現在の layer order を置き換える仕組みではない。この repo には nested theme class がなく、proximity を必要とする実害は見つからなかった。

## 将来採用する場合に必要な guard

visual-diff で最低限必要なもの:

- `StoryIssueDetailMarkdownRich` に inline code と fenced code の両方を残し、light/dark で `.markdown-body code` / `.markdown-body pre code` の border/background/padding/font-size が変わらないことを確認する。
- `StoryDiscussionFormNew` / `StoryDiscussionFormErrors` で label picker の `.label-option` が flex のまま 1 行に並び、長い label が truncate することを確認する。
- 変更が component layer に広がる場合は narrow viewport 代表 story（issue list/detail）も確認し、scope proximity が layer override の見え方を変えていないか見る。

`TestStaticCSS` で最低限必要なもの:

- `@scope` block は top-level に置かず、declared layer の内側だけに置く。layer order/unlayered rule guard を維持する。
- scope root/limit の組を table-driven allowlist で固定する。最初の候補は `@scope (.markdown-body) to (pre)` と `@scope (.field) to (.label-option)` だけで、汎用の root pattern や広い limit pattern は許可しない。
- inline `<style>` の `@scope` を template に導入しないことを検査する。
- scoped rule 内の明示 `:scope` と `&` の使用箇所を allowlist し、specificity/proximity に影響する selector をレビュー可能にする。

## 関連

- [CSS の dead code 整理とスコープ設計リファクタリング調査](css-improvement.md)
- [設計判断の記録](../../ja/decisions.md)
