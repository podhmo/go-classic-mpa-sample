# Open questions

`docs/sketch/ja/owner-improvements.md`（PR #113）や `docs/sketch/ja/interface-consumer-review.md` から派生した、実装前に判断が必要な論点を記録する。
1項目につき、止まっている作業・選択肢・決める人を書く。回答が得られたら TODO.md に移し、ここでは解決済みとして残すか整理する。

## PR pin の git subprocess を書き込み transaction の外へ出せるか

状態: 回答済み（2026-11-26、podhmo）— pin 失敗は許容し、後で修復できる運用にする。厳密な transaction 結合より、pin 欠損を検出・再作成できる方向で進める。

止まっている作業: `owner-improvements.md` §1.6。`CreatePullRequest` は現在 transaction 内で `git update-ref` を実行し、その間 DB の write lock を保持する。

選択肢:

- A: DB commit 後に pin し、失敗時は PR 行を補償削除する。ロック時間は減るが、pin 完了前に PR が読める。
- B: pin 用の下書き状態を導入し、pin 成功後に open へ遷移する。schema と状態遷移が増える。
- C: 現状の transaction 内 pin を維持し、subprocess timeout だけ短くする。実装は最小だがロック保持は残る。

判断: podhmo。A を選ぶ場合でも、補償削除では取り消せない読み取りを許容するか決めたい。

## remote CLI の 404 を store sentinel にどう写像するか

状態: 回答済み（2026-11-26、podhmo）— C: 各 client method が endpoint 文脈付きで record missing だけ `store.ErrNotFound` に写像する。API 変更はしない。

止まっている作業: bugs.md #27、`owner-improvements.md` §1.6。`errors.Is(err, store.ErrNotFound)` の local/remote 差を埋めたいが、repo 未検出で未 mount になった `/api/v1/pulls...` の 404 まで record missing として扱うと誤分類になる。

選択肢:

- A: `*client.Error.Is` で 404 を一律 `store.ErrNotFound` に写像する。実装は1メソッドだが、missing route と missing record を区別できない。
- B: API が machine-readable error code（例: `code: "not_found"` / `"route_not_found"`）を返し、client は record missing だけ写像する。互換性のため additive に進める必要がある。
- C: 各 client method が「この endpoint では 404 = record missing」という文脈付きで写像する。API 変更は不要だが写像点が増える。

判断: podhmo。

## PR merge の直列化と `prservice` をどこまで先に入れるか

状態: 回答済み（2026-11-26、podhmo）— B: まず api/cli/web の3箇所に最小の CAS を入れ、service 抽出は後で行う。lease/復旧は実装しやすい最小範囲に任せる。

止まっている作業: bugs.md #36（並行 merge）、`owner-improvements.md` §1.1・§1.5・§3.1。

選択肢:

- A: 先に `internal/prservice` へ create/close/merge/comment を集約し、その1箇所に `merging_at` CAS・deadline・復旧を入れる。安全だが差分が大きい。
- B: まず api/cli/web の3箇所に最小の CAS を入れ、service 抽出は後で行う。早いが一時的に重複が増える。
- C: service 抽出と CAS を1つの PR にまとめる。レビューは重いが中間状態を避けられる。

判断: podhmo。予約の lease/復旧（プロセス死亡時に git 側の適用有無をどう照合するか）もあわせて決めたい。

## PR files 画面の再設計の範囲をどこまでにするか

状態: 回答済み（2026-11-26、podhmo）— A+B: 不正マークアップと N+1 git 起動を直し、行コメント form は JS を増やさず `?line=` 付き GET でサーバー側に描画する。大規模な再設計はしない。

止まっている作業: `owner-improvements.md` §2.5・§4.4・§5.3。

選択肢:

- A: まず不正マークアップと N+1 git 起動だけ直す。行コメント form は1個共有にし、JS で移動する。
- B: JS を増やさず、`?line=` 付き GET でサーバー側に form を描画する。MPA らしいが遷移が増える。
- C: テーブル化・インラインコメント・ファイル折り畳み・word-diff までまとめて再設計する。

判断: podhmo。C にする場合は storybook での検証観点も決める。

## FTS5 と検索クエリ構文の仕様

状態: 回答済み（2026-11-26、podhmo）— C: FTS より先に `is:open label:bug author:demo` のパーサだけ入れる。条件はすべて AND、web/CLI/API で同じ文法にする。

止まっている作業: `owner-improvements.md` §2.2・§4.2。

選択肢:

- A: `trigram` tokenizer を使い、現在の substring 検索に近い意味論を保つ。3文字未満は従来の `instr` に fallback。
- B: `unicode61` を使い、日本語は限定的と割り切る。実装は単純。
- C: FTS より先に `is:open label:bug author:demo` のパーサだけ入れる。

判断: podhmo。AND/OR の意味論、web/CLI/API で同じ文法にするかも決める。

## 楽観的排他の API 互換性と衝突 UX

状態: 回答済み（2026-11-26、podhmo）— B: `If-Match` は任意。指定時だけ `version` を照合し、web フォームは常に hidden version を送る。不一致時の差分表示は実装しやすい最小範囲に任せる。

止まっている作業: `owner-improvements.md` §4.1。

選択肢:

- A: すべての更新 API で `If-Match` を必須にする。安全だが既存 CLI/API クライアントを壊す。
- B: `If-Match` は任意。指定時だけ `version` を照合し、web フォームは常に hidden version を送る。
- C: API は version ベース、web は updated_at 確認だけに留める。

判断: podhmo。不一致時に差分をどこまで表示するか（本文だけか、title/labels/status も含めるか）も決める。

## API 拡張の優先順位と互換性ポリシー

状態: 回答済み（2026-11-26、podhmo）— 今は API 拡張しない。ページング拡張、コメント取得 endpoint、token scope/expiration はいずれも先送り。

止まっている作業: `owner-improvements.md` §4.3。

論点:

- `Link` ヘッダだけ先に入れるか、最初から keyset cursor にするか。
- コメント一覧/単体取得を resource ごとに追加するか。
- API token の scope/expiration を入れるか。token なし起動後の API mount をどうするか。

判断: podhmo。外部クライアントを壊してよいバージョン境界がないため、原則 additive に進めるかも確認したい。

## 書く体験（Preview・下書き・参照リンク）の範囲

状態: 回答済み（2026-11-26、podhmo）— D: 3つを1つの writing experience PR にまとめる。下書きは投稿成功時だけ自動削除し、保持期限も手動クリア導線も設けない。TODO.md へ移した。

止まっている作業: `owner-improvements.md` §5.1。

選択肢:

- A: `POST /preview` + Write/Preview タブだけ先に入れる。
- B: 下書きの localStorage 自動保存だけ先に入れる。
- C: `#12` を issue リンク化する server-side markdown 拡張だけ先に入れる。
- D: 3つを1つの「writing experience」PR にまとめる。

判断: podhmo。下書き保存の保持期間・手動クリア導線を入れるかも決める。

## ナビゲーション・キーボード操作の方針

状態: 一部回答済み（2026-11-26、podhmo）— モバイル nav は `<details>` メニューに畳む（TODO.md へ移した）。キーボード shortcuts は今は入れない。最後に見た workspace の cookie 復帰は後回し。

止まっている作業: `owner-improvements.md` §5.2。

選択肢:

- モバイル nav は `<details>` メニュー化するか、横スクロールにするか。
- `/`、`c`、`j`/`k`、`?` の shortcut を入れるか。入れるなら無効化設定をどこに置くか。
- 最後に見た workspace を cookie に覚える仕様は、複数 workspace を使う人の意図しない切替を起こさないか。

判断: podhmo。storybook の `?w=360` と keyboard-only 操作で確認する。

## 大規模リファクタの境界と順序

状態: 一部回答済み（2026-12-14、podhmo）— interface 境界の再設計（composition root、workspace scoped backend、resource/role 単位への分割）は TODO.md へ移した。`store.write` helper、モデレーション controller 化、巨大ファイル分割、テンプレート共通化の順序は未回答。

止まっている作業: `owner-improvements.md` §3.2〜§3.6。

論点:

- `store.write` helper、モデレーション controller 化のどちらを先に行うか。
- 巨大ファイル分割（i18n/web pulls/story_pages）をリファクタと同じ PR に入れるか、機械的移動だけ別 PR にするか。
- 重複テンプレート共通化で markup の細かい差分をどこまで許容するか。

判断: podhmo。レビューしやすさ優先なら、機械的移動→小さな helper→大きな挙動変更の順がよい。interface 境界の作業自体は TODO.md を参照する。

## interface 再設計の厳密化をどこまで進めるか

状態: 未回答。

止まっている作業: `docs/sketch/ja/interface-consumer-review.md`、TODO.md の「interface 境界の再設計」。

選択肢:

- A: 確定タスク（composition root、workspace scoped backend、resource/role 単位への分割）に留める。CLI backend は store-like でも、小さな contract に分かれば十分と判断する。
- B: A に加え、CLI backend を application service 化する。`authorID`、pin callback、SHA 解決、merge reservation など local/remote で意味の違う引数を contract から外し、`internal/prservice` 側へ寄せる。
- C: B に加え、entity/input/filter を `internal/model` 的な依存の薄い package へ分離する。依存方向は厳密になるが、monolith 内の語彙移動としては大きい。

論点:

- interface の粒度を resource/role 単位に留めるか、handler/usecase 単位まで下げるか。後者は consumer-defined としては厳密だが、結線と命名が増える。
- workspace scoped access は `store.ScopedStore` concrete の再利用で十分か、consumer 側の scoped factory interface まで設けるか。
- `tokenStore.Close` の lifecycle 分離や merge reservation capability の命名など、小さな修正を大きな再設計へ混ぜるか、触った箇所で随時行うか。

判断: podhmo。B/C はやらない選択肢もありうる。特に C は interface の利用側定義とは独立した語彙整理なので、単体 monolith の間は見送ってもよい。

## 一覧のライブ化は passive banner に限定するか

状態: 回答済み（2026-11-26、podhmo）— C: 一覧のライブ化は行わない。実装タスクにはしない。

止まっている作業: `owner-improvements.md` §4.5。

選択肢:

- A: 「新しい項目が N 件あります — 再読み込み」だけ出す。MPA の原則と両立しやすい。
- B: 一覧行の自動差し替えまで行う。便利だが表示位置やフィルタ状態の扱いが難しい。
- C: 一覧のライブ化は行わない。

判断: podhmo。

## 一括操作と空状態の導線をどこまで入れるか

状態: 回答済み（2026-11-26、podhmo）— 空状態の導線追加も一括操作も今は入れない。実装タスクにはしない。

止まっている作業: `owner-improvements.md` §5.4。

選択肢:

- A: 空状態の「作成する」「フィルタを解除」リンクだけ入れる。
- B: 一覧で close/label の一括操作まで入れる。
- C: 両方入れる。

判断: podhmo。一括操作は destructive action の確認 UX を決める必要がある。

## CSS の browser support policy を Baseline のどこに置くか

状態: 回答済み（2026-12-12、podhmo）— Baseline newly available の機能は採用しない。`@scope` は他の CSS 改善が完了した後の再調査対象とし、現時点では spike も行わない。

止まっている作業: `docs/sketch/ja/css-improvement.md` の theme fallback 整理、`@scope` spike、将来的な `prefers-color-scheme` fallback 削除。

選択肢:

- A: Baseline widely available だけを必須にする。古い fallback を計画的に消せるが、`@scope` の本導入は待つ。
- B: Baseline newly available を enhancement-only で採用する。新機能を早く試せるが fallback の二重記述が残る。
- C: 機能ごとに support 方針を決める。柔軟だが判断基準が散りやすい。

判断: podhmo。`light-dark()` / native nesting のような widely available 済みの機能は使ってよい。`@scope` の再調査 TODO は CSS 構造改善ロードマップの末尾で扱う。

## CSS audit tooling を常設するか

状態: 回答済み（2026-12-12、podhmo）— A寄り。script/CI は常設しない。手順は `css-improvement.md` を正とし、見通しを良くする必要が出たら「頻繁には呼ばない」修飾付きの skill/docs へ切り出す。

止まっている作業: `css-improvement.md` の dead code audit 第一回、coverage matrix の固定、監査結果を再現可能にする方法。

選択肢:

- A: ad-hoc な `npx` / 一時 script のままにする。npm toolchain は増えないが手順の再現性が低い。
- B: rendered HTML inventory + dynamic class safelist + CDP rule usage を出す read-only script を `tools/` に置く。CI には載せない。
- C: audit を CI または定期チェックに載せる。検出は早いが、coverage を dead code 判定へ誤用する圧力が増える。

判断: podhmo。B/C は採用しない。監査で使う一時的な raw JSON はコミットせず、必要になったときに再生成する。

## stylelint を継続導入するか

状態: 回答済み（2026-12-12、podhmo）— A: 監査時だけ `npx` で使い、repo には導入しない。

止まっている作業: `css-improvement.md` の logical property 整理、duplicate/descending specificity の監査、CSS invariant test の拡充。

選択肢:

- A: stylelint は監査時だけ `npx` で使い、repo には導入しない。npm pipeline を常設しない方針と合う。
- B: 少数ルールだけの stylelint config を置き、継続監査する。検出は安定するが npm 依存が増える。
- C: stylelint は使わず、Go の `TestStaticCSS` invariant だけを育てる。依存は最小だが specificity/property 系の検出力は低い。

判断: podhmo。stylelint config は repo に置かない。`TestStaticCSS` の invariant は必要なものだけ別途育ててよい。

## CSS を持たない semantic class の扱いをどこまで統一するか

状態: 回答済み（2026-12-12、podhmo）— B: behavior hook は `data-*` へ寄せ、semantic state だけ class に残す。

止まっている作業: `css-improvement.md` の「無スタイル class の扱い」、dead code audit で出た `diff-ctx` / `reply-collapsed` / form/label 系命名残りの分類。

選択肢:

- A: 意味のある state/structure class は CSS がなくても残し、intentional であることを component コメントか `ui-rules.md` に書く。
- B: behavior hook は `data-*` へ寄せ、semantic state だけ class に残す。責務は明確だが markup/JS を移行するコストがある。
- C: CSS/JS/test/partial target のどこにも使われない class は markup から消す sweep を先に行う。noise は減るが semantic 情報を失う可能性がある。

判断: podhmo。個別の移行時に semantic state と behavior hook を分類し、behavior hook は `data-*` へ寄せる。
