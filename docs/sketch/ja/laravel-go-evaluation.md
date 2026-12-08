# laravel-go 評価メモ

Laravel Go 対応は採用決定ではなく、**既存 MPA contract に laravel-go がどこまで適合するか**、および **minigo/storybook に足りない検証機能は何か**を評価する実験として扱う。詳細な観測ログと分析は `docs/sketch/ja/devin-session-analysis-pr158/` を参照。

## 評価の前提

- 永続利用を前提に blueprint や環境へ固定投資しない。必要なときだけ、対象 version を明示して skeleton / module source を shallow clone または `go mod download` で参照する。
- API や semantics は version-matched な一次情報（`laravel/go` skeleton、`go.laravel.com` の module source/docs、同梱 Skills）から確認する。Laravel PHP や他フレームワークから類推しない。
- 残りの移行・検証作業は `TODO.md` に分解して保持する。次の slice だけでなく残件全体を追跡する。

## 観測済みの invariant

- Laravel session driver は実験では `memory` を使う。Laravel session は CSRF/flash 状態だけに限定し、login ownership は legacy 側に残す。長い markdown body を old input として flash すると cookie session は 4KB を超える。
- fragment 422 の old input は current request だけに閉じる。`FlashInput` は次の full-page GET にも漏れるため使わず、必要なら `Session.Now("_old_input", ...)` でそのレスポンス限りの状態にする。
- framework 側に current-request-only input flashing API がない限り、この workaround は採用判断ではなく実験再現のためのメモとして扱う。

## storybook の再評価（2026-12-08）

minigo podhmo/minigo#1499/#1500 で `x/storybook.Library` が入ったため、以前の「multi-book / single index は未解消」という判定は更新する。consumer 側では `cmd/storybook` の repeated `-book name=dir` と `-app-fallback classic` で classic / Laravel の2 book を1 server・1 index・1 live-reload stream に束ね、`make storybook-library(-watch)` で使う。

UI-only iteration の現在の期待値:

- classic (`internal/web`) の template/story/static 編集は browser reload だけで反映され、`-watch` では自動 reload される。実 browser 検証では、`make storybook-library-watch` を立てたまま classic template の一時 marker が open preview へ自動表示され、復元後に消えることを確認した。
- Laravel (`internal/laravelapp`) の story 編集も minigo 側で reload される。加えて storybook 用 constructor (`laravelapp.NewStorybook`) が Laravel debug view loader を有効にするため、`resources/views` 編集も restart なしで反映される。実 browser 検証でも `issues/show.html` の一時 marker が open preview へ自動表示され、復元後に消えた。
- `internal/laravelapp` の Go 実装や `internal/laravelstory` の compiled host 側を変えた場合は Go process の再コンパイルが必要なので storybook restart が要る。これは multi-book の不足ではなく compiled boundary の性質である。

残る制約: multi-book static export は upstream 未実装。shared `/static/` は first-match で、この repo では classic を先に置く。application fallback は same-origin path の意味を book ごとに変えられないため classic 側だけを mount し、Laravel lane は page/fragment render の比較に使う。UI 上の軽微な摩擦として、library 内で grid を開くと外側 toolbar と埋め込み grid header の両方に幅切替が出る。実害はないが、全幅比較を慎重に見るときは direct `/books/<book>/grid/...` を開くと分かりやすい。

## 次に同じ実験を再開するとき

1. 対象 version（2026-12-06 時点の観測では `go.laravel.com` v0.2.0）を確認する。
2. route、GET/POST、CSRF、validation status、redirect/fragment、old input、draft cleanup、SSE topic、no-JS fallback、browser assertions を resource ごとの oracle matrix として先に書く。
3. classic app と experimental slice を同じ contract で検証し、framework を使うこと自体より boundary が既存挙動を保てるかを見る。
