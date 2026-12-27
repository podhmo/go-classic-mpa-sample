# minigo を使った感想

対象バージョン: `github.com/podhmo/minigo/cmd/minigo@02968cc39e3a2db0742774a6738f7a0ba8b96b65`

## 良かった点

- `minigo inspect symbols SetIssueStatus --limit 0` は、同名メソッドが `Store`/`ScopedStore`/adapter/fake/client/handler に広がっている全体像を最初に掴むのに便利だった。`rg` で始めると interface 宣言と実装宣言が混ざって見えるが、symbols は宣言らしさを分けて見やすかった。
- `minigo inspect refs Store.SetIssueStatus --limit 0 --json` は concrete な `Store` への直接参照を test フラグ付きで返した。課題4で `CreateIssue` でも試すと total 40 が自作集計の direct+test 40 と一致し、直接参照の洗い出し自体は正しかった。interface 経由は `IssueStore.SetIssueStatus` のように interface 側の symbol を別途指定すると取れた。
- nested module や build constraints で検索対象から外れたファイル名を警告で出すのはよかった。警告がなければ `internal/web/story_pages.go` を見落としていた可能性がある。
- `minigo help inspect` と module cache の `skills/minigo-agent-guide/SKILL.md`・`references/inspect-and-special-forms.md` だけで基本操作に入れた。外部ドキュメントを探し回らなくてよかった。

## 使わなかった機能と理由

- `inspect impl` は使わなかった。課題1では「interface の宣言を変えるか」だけでなく、HTTP API の形を固定したまま CLI/backend 境界へ波及させるかを判断する必要があり、実装一覧より呼び出し側と型の意味を読む方が重要だったため。
- `inspect doc` は使わなかった。今回必要だったのは宣言のコメントより、正確な signature・receiver・build tag・呼び出し位置だったため。
- `inspect outline` は試したが、依存 module に対する `--in` の構文を誤り、`--in does not apply to outline` になった。その後は必要な情報を module cache のソースを直接読んで済ませたので、正しい構文を再確認してまで使わなかった。

## 迷った点・不足していた点

- build tag 付きファイルの扱いが一番迷った。`story` タグで除外される旨の警告は出るが、`story` 側と `!story` 側を両方カバーする調査を minigo のどの指定で行うのが適切か、実行中には判断しにくかった。今回は漏れ確認を優先して `rg` に切り替えた。
- `refs Store.<method>` と `refs <Interface>.<method>` は別の問い合わせだった。最初は concrete symbol 側の結果だけで interface 経由も出ると読み違えた。method 名から関係する interface symbol を逆引きする案内があると迷わなかったはず。
- 呼び出し receiver が本当に `*store.Store` か、同じメソッド名を持つ `ScopedStore`/client/fake かを機械的に確定するには物足りなかった。課題4ではこの区別と、interface 全体を `*Store` が満たすかの判定が核心なので `go/types` ベースの自作集計に切り替えた。
- interface 経由の参照から、その interface の宣言位置まで同じ出力内で辿りたかった。課題1では `internal/api/issues.go` や `internal/web/issues.go` の handler から宣言を逆に確認する必要があり、minigo の出力だけでは接続が分かりにくかった。
- 「実装していない interface」を調べる用途には向かなかった。課題3では `database/sql/driver` の interface 一覧を `go doc` で作り、実装が存在しないことをソース全体で確認する必要があった。存在しないものの確認は検索系ツール全般の苦手領域だが、interface 対応表を出す機能があると助かった。
- 依存 module 内の調査では build constraints の警告が多く、どの除外が今回の質問に関係するか判断しにくかった。`modernc.org/sqlite` は generated code も大きく、最終的には直接 `rg`/`nl` で必要ファイルを読むほうが速かった。

## 切り替え判断

minigo は「最初の全体像」と「同名宣言・参照候補の洗い出し」には有効だった。一方、正確さが要求される今回の課題では、build tag 付きファイルの網羅、receiver の静的型、interface 満足関係、存在しない interface の確認が必要だったため、最終確認は `rg`、`go doc`、module cache のソース、`go/types` に切り替えた。この切り替え自体はプロンプトの想定どおりで、minigo に無理に寄せるより早く正確に進められた。
