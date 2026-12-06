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

## 次に同じ実験を再開するとき

1. 対象 version（2026-12-06 時点の観測では `go.laravel.com` v0.2.0）を確認する。
2. route、GET/POST、CSRF、validation status、redirect/fragment、old input、draft cleanup、SSE topic、no-JS fallback、browser assertions を resource ごとの oracle matrix として先に書く。
3. classic app と experimental slice を同じ contract で検証し、framework を使うこと自体より boundary が既存挙動を保てるかを見る。
