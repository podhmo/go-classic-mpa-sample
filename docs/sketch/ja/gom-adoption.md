# Gom を go-classic-mpa-sample に入れると嬉しそうな場所の検討

調査・スパイクの記録。2026-12-31 時点の main（`0d52ad1`）を対象に、公開版 `github.com/podhmo/gom/cmd/gom@v0.2.0` をインストールし、embedded guide（`gom guide`）と `gom info` の出力を基準に検討した。結論だけ先に書くと、**全面導入はこのリポジトリの方向性に合わないが、小さく試すなら PR files 画面の unified diff parser がいちばん適している**。次候補は issue search query parser。PR lifecycle / merge rule はドメイン上いちばん sum type 向きだが、SQL/git/HTTP の境界が厚いので初回導入には重い。

## 調査方法

- `GOTOOLCHAIN=go1.27.3 go install github.com/podhmo/gom/cmd/gom@v0.2.0` で `gom version v0.2.0` をインストールした。
- `gom guide` で embedded `gom-agent-guide` / `idiomatic-gom` を取り出し、`gom list`、`gom info str`、`gom info list`、`gom info result`、`gom info Go.Slice` を確認した。
- `internal/{store,web,api,cli,gitrepo,export,events}` を読み、文字列 enum 相当・状態遷移・純粋な parser/transformer・副作用境界を洗った。
- unified diff parser を対象に小さな Gom package を書き、scratch module と、このリポジトリ内の一時的な `spikes/gom-diffparse` で `gom test` / `go test` を試した。spike のソースだけを `docs/sketch/ja/gom-adoption-spike/` に残し、generated `.go` と `go.mod` 変更はコミットしていない。

## 前提: このリポジトリとの相性

このリポジトリは「classic な Go MPA」を明示的な題材にしていて、README は `net/http` / `html/template` / SQLite、no framework / no ORM / no build step を売りにしている。Gom は readable Go を出力する transpiler なので、generated `.go` を commit すれば **利用者や CI が常に gom compiler を必要とするわけではない**。それでも、編集者向けには次の新しい工程が入る。

- `.gom` を編集したら `gom test` / `gom build` で generated `.go` を再生成する
- `.gomi` で public surface を管理する
- `github.com/podhmo/gom` runtime/stdlib への module dependency を持つ
- gom compiler と Go toolchain の version 整合を意識する

したがって「Go だけで書く素朴さ」を全面に出す場所には入れず、**閉じた状態集合や parser のように型付けの利益が大きい package だけに限定**するのがよい。

もう1つ重要な制約がある。Gom の exhaustive `match` は Gom 内部では強いが、generated Go を呼ぶ通常の Go caller は exhaustiveness checking を受けない。`LineKind` のような sum type を generated Go の interface として受け取って Go 側で type switch しても、新しい variant が増えたときに Go compiler は漏れを指摘しない。つまり、**Gom に入れるなら判断ロジックも Gom 側に寄せ、Go 側には完成した値や操作だけを返す**形でないと利益が半減する。

## v0.2.0 toolchain から分かったこと

### `gom info` / `.gomi`

`gom info` の初期 draft は implementation にある宣言を広く public surface に出す。spike でも `parse` だけでなく `logical_lines`、`field_at`、`hunk_start`、`step`、`parse_lines`、`ParseState` まで `.gomi` に出た。公開したくない helper は `.gomi` から宣言を消す。

その後で `gom info -o ...` を再実行しても、v0.2.0 の positive-only regeneration は既存 interface に無い helper を勝手に再公開しなかった。生成された `.go` でも、`.gomi` に残した `Parse` / `LineKind` / `DiffLine` は exported、消した helper は `parseState` / `logicalLines` / `hunkStart` のように unexported になっていた。`.gomi` は Go 側の exportedness にも効くので、この運用は重要。

### stdlib surface

`gom list` が返す importable stdlib は v0.2.0 時点で `cmp` / `list` / `option` / `result` / `str` だけ。`gom info str` の surface は `length` / `get` / `slice` / `runes` と小さい。文字列 parser を書く場合は `import go "strings"` / `import go "strconv"` を普通に使うことになる。Gom の Go interop は薄くてよいが、「pure な parser だから Gom stdlib だけで書ける」わけではない。

### Go toolchain version との結合

最初は手元の Go 1.27.1 で build された `gom` を使い、このリポジトリで `gom test` を実行したところ、`strconv` / `strings` の import が `E0203`（export data version mismatch）で失敗した。このリポジトリの `go.mod` は `go 1.27.3` で、Go 側は auto toolchain で 1.27.3 を使う。gom binary もそれに合わせて build する必要がある。

```sh
GOTOOLCHAIN=go1.27.3 go install github.com/podhmo/gom/cmd/gom@v0.2.0
```

これで `gom test spikes/gom-diffparse` は通った。導入するなら、この version ルールを Makefile か環境 blueprint に書かないと再現性が低い。

### その他

- `gom test` は assertion diff のため `github.com/google/go-cmp` を要求する。`go get github.com/podhmo/gom/rt/testutil@v0.2.0` の案内どおりに入れると動いた。
- v0.2.0 には `gom surface` が無い。main ブランチ側の新しい inspection 機能を使いたい場合は、公開版ではなく source checkout 運用が必要になる。
- `gom info` / `gom guide` は release binary に embedded されているため、repo checkout を読まなくても toolchain と同じ版の知識を参照できる。これは agent 向けにはかなり使いやすい。

## spike: unified diff parser

spike ソース:

- `docs/sketch/ja/gom-adoption-spike/diffparse.gom`
- `docs/sketch/ja/gom-adoption-spike/diffparse.gomi`

内容は `internal/web/pulls.go` の `parseUnifiedDiff` に相当する小さな parser。`LineKind` を sum type にした。

```gom
type LineKind =
  | Meta
  | Hunk
  | Context
  | Add
  | Del

type DiffLine = { kind: LineKind, old_no: Int, new_no: Int, text: String }

fn parse (diff: String) -> List DiffLine
```

結果:

- scratch module で `gom test diffparse` が成功した。
- このリポジトリへ一時的に `spikes/gom-diffparse` としてコピーし、`github.com/podhmo/gom v0.2.0` を require した状態では `go test ./spikes/gom-diffparse` が成功した。
- handwritten Go からは `Parse(diff)` が `list.List[DiffLine]` を返す。`list.List` は underlying が slice なので `len` / index / type switch は普通に書けた。
- ただし Go caller 側の type switch は網羅性チェックされない。

生成物の感触:

| 対象 | 大きさ |
| --- | ---: |
| `diffparse.gom` | 3,062 bytes |
| `diffparse.gomi` | 199 bytes |
| generated `diffparse.go` | 11,122 bytes |
| generated internal test `.go` | 4,492 bytes |

generated `.go` は読めないものではないが、かなり冗長で、`gom/rt` と `gom/stdlib/{list,option,result,str}` に依存する。`//line` 対応と runtime registration のため、手書き Go の 40 行程度の parser と比べると artifact noise は大きい。

spike から見えた言語面の感触:

- `else if` は書けず、`else { if ... }` にする必要がある。ただし prefix 判定が多い diff parser は `if` chain より `match` + guard に寄せたほうが平坦に書けた。`step` は `_ if strings.HasPrefix ...` の arm を順に並べ、最後の unguarded `_` を context 行にしている。guard 付き arm は exhaustiveness の根拠にならないので、最後の catch-all が重要。単純な二値選択は `if` 式のほうが自然だった。
- required labeled arguments は internal worker の `parse_lines` で `~state` / `~acc` に使った。再帰呼び出しで補助引数の役目が見え、この種の worker には合う。一方で Gom call では label 省略が error ではなく partial application になる点には注意が必要。また `str.slice lo hi s` のような同型引数が並ぶ stdlib API こそ label 欲しくなるが、consumer 側からは変えられない。
- `strings.Split` の戻り値は Go slice でも boundary ではそのまま `List String` として扱えた。明示変換なしで `let lines = strings.Split (text, "\\n")` と書け、slice interop は意外と自然だった。
- `strings.IndexByte` の第2引数は `Byte` で、Gom の `','` literal は `Char` なので型が合わない。今回は `strings.Index` に寄せた。
- 逆に、再帰的な parse loop は self-tail-recursion が Go loop に lowering され、生成コードの構造は悪くなかった。

## 候補の評価

| 候補 | 適性 | 理由 |
| --- | --- | --- |
| `internal/web/pulls.go` の unified diff parser / file split / row annotation | **高（条件つき）** | `meta/hunk/ctx/add/del` は明確な alternatives。hunk 行番号の状態遷移もあり、sum type + exhaustive match の題材としていちばん自然。`parseUnifiedDiff` 自体の直接テストが無く、pure core として切り出す価値もある。ただし template は `diff-{{.Kind}}` のような文字列を期待するので、Go 境界で string への adapter は残る。 |
| `internal/store/search.go` の issue search query parser | **中〜高** | tokenizer が quote state を持ち、`is:` / `label:` / `author:` / plain term という閉じた分類がある。pure で副作用がなく、既存テストもある。ただし現行仕様は小さく、Go 実装も短い。GitHub 風 query 構文を増やす予定があるなら有効。 |
| `internal/store/pulls.go` の PR lifecycle / merge reservation | **中** | `open/closed/merged`、merge reservation、invalid transition、merge in progress はドメイン上いちばん状態機械らしい。一方で正しさの核心は SQL の atomic guard と git 副作用の順序にあり、pure decision table へ分けても DB 側制約は残る。二重実装になると逆に危険なので、初回の試し場には向かない。 |
| `internal/store/validate.go` + `internal/web/locale.go` の validation error taxonomy | **中** | `required/too_long/pattern_slug/hex_color` と field 名は閉じた組で、現在は Go 側 nested switch + fallback になっている。Gom 内で error taxonomy と message mapping まで持てば exhaustive match が効く。ただし message catalog と html/template は強く Go 側に根付いている。 |
| `internal/store/moderation.go` の hide reason | **中〜低** | `spam/abuse/off-topic/...` は固定集合で、schema CHECK・HTML select・API・CLI・locale にまたがる。概念には合うが、現状は validation と表示名の薄い mapping だけ。runtime dependency まで入れるほどではない。 |
| `internal/gitrepo/merge.go` の merge method / merge plan | **中〜低** | `merge/squash/rebase` は閉じた集合で、worktree path と plumbing path に switch が分かれている。method ごとの plan を pure に寄せる余地はある。ただし subprocess、cleanup、env、CAS、error wrapping が本質なので、Gom に入れても副作用 shell は厚いまま。 |
| `internal/export` の markdown rendering | **低** | pure function ではあるが、ほとんど string interpolation と builder への出力。状態機械や代数的な alternatives が少なく、Gom の強みが出にくい。 |
| `internal/events` の change kind / hub | **低** | kind は固定集合だが、本体は Go channel、mutex、SSE の resource lifecycle。Gom の型で小さく良くなる部分より、Go の concurrency shell が大きい。 |
| `internal/store` の SQL/query/transaction 全体 | **低** | `database/sql`、transaction、dynamic SQL、scan が中心。Gom は副作用を消さないので、広く入れても所得が少ない。 |
| `internal/api` / `internal/web` handler / `internal/cli` 全体 | **低** | HTTP、flag、template、JSON、git/store 呼び出しの transport shell。ここは idiomatic-gom の言う「Go shell」側に残すべき場所。 |

## 推奨する進め方

現時点では **本導入はしない**のがよい。理由は、対象になりそうな pure core がまだ小さく、generated artifact・runtime dependency・toolchain version 管理のコストが勝つため。

それでも試すなら、対象は unified diff parser だけに絞る。

1. まず現在の `parseUnifiedDiff` / `splitUnifiedDiffs` に Go 側の回帰テストを足し、行番号・`\\ No newline`・複数ファイル・rename/delete を固定する。
2. `internal/web` から pure diff parser を切り出す設計を先に決める。少なくとも `internal/web` の unexported helper のまま Gom 化はしない。
3. `internal/diffparse` のような小さな package に `.gom` / `.gomi` / generated `.go` を置き、`.gomi` には `Parse` と必要な型だけ残す。
4. Go 側 adapter は既存の `diffLine{Kind: "..."}` へ変換するか、Gom 側で `kind_css` のような完成した文字列を返すかを決める。後者のほうが判断を Gom 側に寄せられる。
5. `github.com/podhmo/gom v0.2.0` を通常依存にし、generated `.go` を commit する。`replace ../gom` は開発時だけとし、公開 contract にしない。
6. `gom test` による再生成と `go test ./...` を通す make target、ならびに `GOTOOLCHAIN` ルールを用意する。
7. 1 ファイルだけ入れて、generated diff の大きさ・レビュー負荷・test 時間・Go caller の使いにくさを見る。合わなければ spike として捨てる。

第2候補を試すなら `internal/store/search.go` だが、こちらは「query syntax を育てる」予定があって初めて意味がある。現状の `is:` / `label:` / `author:` 程度なら Go のままで十分。

PR lifecycle は概念的には最も Gom 向きだが、導入順としては最後でよい。先に owner-improvements で挙がっている PR 業務ロジックの一元化や、SQL guard と pure transition rule の関係を整理しないと、「Gom で正しそうに見えるが DB 側は別の rule を持つ」状態になりやすい。

## 判断メモ

- Gom の強みは「Go にない exhaustive match」と「domain alternatives を型にする」ことであり、この repo でも確かに題材はある。
- ただしこの repo の多くの alternatives は DB/API/UI では文字列として serialize される。generated Go caller は exhaustive checking を受けないため、Gom に入れただけでは境界全体が強くならない。
- それでも parser のように Gom 内部で完結する判断が多い場所では効く。いちばん素直なのは unified diff parser。
- この repo の思想（classic Go、no build step）との兼ね合いでは、導入は「常時有効な構成変更」ではなく、小さな opt-in experiment として扱うのが自然。
