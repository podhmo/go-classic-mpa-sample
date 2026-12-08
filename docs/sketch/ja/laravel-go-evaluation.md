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

minigo podhmo/minigo#1502 で multi-book index ergonomics も改善された。consumer 側の再検証では、classic/Laravel lane の jump link と `<details>` collapse、filter 時の empty lane 非表示と match lane の自動 open、collapsed lane を skip する keyboard navigation、embedded grid で外側 toolbar だけに幅切替を残す挙動、direct grid で `embed=1` を除去して grid 自身の幅切替を出す挙動を実 browser で確認した。Laravel `resources/views` の UI-only hot reload も引き続き動く。

残る制約: multi-book static export は upstream 未実装。shared `/static/` は first-match で、この repo では classic を先に置く。application fallback は same-origin path の意味を book ごとに変えられないため full page route は classic 側だけを mount し、Laravel lane は page/fragment render の比較に使う。ただし Laravel migrated list endpoints と Laravel fixture ID の detail live endpoints は classic route と衝突しない範囲で fixture app へ proxy するため、storybook console の 404 noise は解消した。non-default fixture の live URL には fixture 識別 query を残すため、workspace empty state が初回 SSE 後の fragment refetch で default fixture に置き換わる問題も防いだ。fixture は read-only なので、mutation 後の SSE/partial DOM semantic verification は従来どおり実サーバで行う。軽微な upstream UX として、filter へ表示上の namespaced identity どおり `classic/` と入れると 0 件になり、`classic` では絞り込める。


## laravel/go skeleton clone の再確認（2026-12-09）

`https://github.com/laravel/go` を shallow clone して確認した（HEAD `b112e2d`）。skeleton 自体は application template であり framework 本体ではないが、`go.mod` は `go.laravel.com v0.3.0`、`.agents/skills/` に version-matched docs の読み方・resource handler・validation・testing・upgrade の運用知識が同梱されている。今回の実験が「module version に対応する docs/source を読む」方針だったこと自体は、この skill 構成とも一致する。

確認できた点:

- `writing-laravel-go-apps` は `go list -m -f '{{.Dir}}/docs' go.laravel.com` で module 同梱 docs を引く運用を明示する。Laravel PHP や他 framework から類推しないという従来方針は正しい。
- `route.Handle` の standard handler は v0.3.0 でも「body を自動 parse せず自分で読む」契約のまま。legacy fallback と workspaceless redirect を normal handler にしない判断は v0.3.0 でも成立する。
- v0.3.0 の upgrade note では `route.Fallback` が GET/HEAD 専用になった。zatudan は最初から `route.Handle("/{fallback...}", legacy)` なのでこの behavior change の直撃は避けられる。むしろ fallback を `route.Fallback` にしなかった判断が効いている。
- `Session.Now` は current request only の public API として両 version で明示されている。ただし validation old input の `_old_input` key 自体は public API ではないため、partial 422 で使っている current-request-only old input workaround は残る。
- SSE `web.Event` は v0.3.0 でも `Name/Data/ID` だけで retry field はない。legacy `retry: 3000` を省いた判断は変わらない。
- `StartSession` は v0.3.0 でも non-AJAX/non-prefetch GET を previous URL に記録する。EventSource には `X-Requested-With` が付かないため、detail form validation を explicit detail URL へ寄せた判断は変わらない。
- `TrimStrings` は v0.3.0 でも input transform として残り、`Except` は field 単位の global 設定。markdown preview だけ whitespace を保ちつつ create/edit の persisted body は trim する、という route-local の typed-input 契約はないため、preview は raw form 読みのままが適切。
- testing skill は HTTP feature test を中心に据える。zatudan は framework test client ではなく `httptest` で front controller 全体を叩いているが、strangler 構成では legacy fallback まで含む end-to-end oracle を優先する必要があるため方向は一致する。

ずれている点・注意点:

- skeleton convention は `handlers/<resource>/` の lean CRUD handler package。zatudan の実験 code は既存 `internal/laravelapp` に resource struct method を集めている。これは idiomatic な greenfield layout ではなく、既存 `internal/web` との strangler boundary を小さく保つための実験配置として扱う。全面移行を採用するなら resource package 分割を再検討する。
- auth skill は `auth.Session`・policy・explicit authorization を前提にするが、現行 zatudan は wiki-like な anonymous/edit contract で legacy users/sessions が system of record。framework の authorization pattern を strangler 移行中に持ち込まない判断は変えない。
- v0.3.0 では CSRF mismatch が 419 ではなく 403 + `X-CSRF-Error: token-mismatch` になる。現在の実装と test は v0.2.0 の 419 を前提にしているため、version upgrade をするなら test/comment/browser expectation を一緒に更新する必要がある。
- v0.3.0 では Laravel 標準 auth の user type が `auth.Authenticatable` interface を実装する。zatudan は Laravel auth を使っていないので直接影響はないが、将来 auth ownership を移す場合の cost が明示された。
- skeleton には `upgrading-laravel-go` skill があり、upgrade 手順自体も agent 向けに同梱されている。beta 追従を続けるなら、この repo 側にも同種の upgrade skill を取り込む価値がある。

現時点の判断: 実装は v0.2.0 pin のまま進めてよいが、pulls の大きな slice へ入る前に v0.3.0 へ追従するかは別途決める。少なくとも CSRF 419 前提が v0.3.0 で変わることは oracle matrix に含める。

## 次に同じ実験を再開するとき

1. 対象 version を確認する。この repo の実装は `go.laravel.com` v0.2.0 pin、2026-12-09 時点の skeleton は v0.3.0。
2. route、GET/POST、CSRF、validation status、redirect/fragment、old input、draft cleanup、SSE topic、no-JS fallback、browser assertions を resource ごとの oracle matrix として先に書く。
3. classic app と experimental slice を同じ contract で検証し、framework を使うこと自体より boundary が既存挙動を保てるかを見る。
