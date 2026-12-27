# `minigo` を使った感想（feedback）

対象ビルド: `b8e03ef37332eab17409bcb5ecfdaba0314d6835`（`go1.27.0 linux/amd64`）

結論から言うと、`minigo inspect` は課題1・3・4のような Go コード調査で非常に実用度が高く、特に型チェックをせずにモジュール全体（依存モジュールや標準ライブラリを含む）をまたいで `refs` / `impl` / `outline` / `def` を数秒で返せる点が強力だった。

---

## 良かった点

- **`minigo inspect refs` の精度と情報量が非常に高い**
  - 課題1で `Store.SetIssueStatus` を引いた際、直接参照だけでなく `via_interface`（`storetest.IssueStore`, `web.unscopedWorkspaceStore`）と同シグネチャの他メソッド 7 個を自動で列挙してくれたため、`api.issueStore` / `web.issueStore` / `cli.issueBackend` / `client.Client` / `fakeStore` / `storyStore` まで迷わず辿れた。
  - 課題4では 92 メソッドを 1 回の呼び出し（約 4 秒）で集計し、`undecided` も 0 件だった。`Close` の `via_interface` で `resp.Body.Close()` 等が誤って混入せず、`io.Closer` と `cli.tokenStore` の 7 件だけを正確に拾えたのは驚いた。
- **ビルドタグやネストモジュールなど「見落とし」を `notes` で明示してくれる**
  - 初回の `refs` で `story` / `e2e` タグ付きファイルが未読であることを stderr に出してくれたおかげで、`--also-tags story --also-tags e2e` を付け直して `internal/web/story_pages.go:1109` を見つけられた。
- **`--in <dependency>` が超便利**
  - 課題3で `go.mod` のバージョンのまま `modernc.org/sqlite@v1.62.0` に対して `impl` や `refs`（`net/url.ParseQuery`）を叩けたのが圧倒的に速く正確だった。`minigo inspect outline database/sql/driver` で Go 1.27.3 の標準ライブラリ（`RowsColumnScanner` を含む）もそのまま読めた。
- **`--json` の出力設計が素直**
  - `refs` / `via_interface` / `undecided` / `test` が綺麗に分離されており、課題4の集計プログラムがとても短く書けた。
- **`minigo help inspect` が簡潔かつ実用的**
  - ガイドの別ファイルを読まなくても `minigo help inspect` だけでほぼ全タスクを遂行できた。

---

## 迷った点・引っかかった点

1. **`outline --json` のメソッド配置がファイル位置によって変わる**
   - `type Store` と同じ `internal/store/store.go` にあるメソッドは `decl.Members` の下に入り、別ファイル（`issues.go` など）のメソッドはトップレベルの `decls` に入る。最初は `decls` の中だけでフラットに見えるか、すべて `Members` に集約されるかと思ってしまい、確認してから両方走査するコードを書いた。
2. **`--also-tags` と `--tags` の違い**
   - `symbols` / `refs` / `impl` は `--also-tags` を受け付けるが、`def` は `--tags` しか受け付けない。ヘルプには書いてあるものの、直前のコマンドからコピペして 1 回エラーを踏んだ。
3. **モジュールキャッシュ未ダウンロード時のエラー**
   - 課題2で最初に `minigo inspect symbols --in github.com/yuin/goldmark/v2/renderer/html` を実行したとき、キャッシュディレクトリが存在しない旨のエラーになった（`go mod download` を実行すれば解決）。
4. **`def` で存在しない名前やパッケージを複数渡したときの出力**
   - 1 つでも見つからないと exit 1 になるのは良いが、課題2で `ast.FencedCodeBlock` と間違えて指定した際、エラーは stderr ではなく stdout 寄り？に出る部分も含め、複数引数指定時の出力境界がやや見にくかった（特に長い定義とエラーが混ざる場合）。
5. **型が構造的に満たすインターフェースと「実際に渡ってくる型」の違い**
   - 課題4の `Store.UpdateComment` で `cli.issueCommentBackend` が、`Store.DeleteWorkspace` で `cli.workspaceBackend` が `via_interface` としてカウントされた。定義上は正しい（「`*store.Store` が満たすインターフェース経由」なので）が、リファクタリング時に「実際にこのメソッドを呼ぶ可能性があるか」を知りたい人には少しノイズになることもある。

---

## 使わなかった機能とその理由

- **`minigo run` / `minigo repl` / `minigo test` / `minigo vet` / `minigo gen-intrinsics`**:
  - 今回の課題1〜4は「コード調査（1, 3, 4）」と「既存パッケージへの小変更 + `go test`（2）」であり、スクリプト実行やホスト埋め込みは必要なかった。
  - 課題4も、最初は `inspect.SearchIn` を `minigo run` から使う案を考えたが、`minigo inspect refs --json --limit 0` を 1 回呼ぶ Go プログラム（独立した `go.mod` で依存ゼロ）にしたほうが、再実行しやすく `minigo` 自体へのモジュール依存も不要でシンプルだった。
- **一般的なドキュメントコメントの確認（`view_file` を併用）**:
  - 課題3で `Driver.Open` の長い doc コメントから SQLite 本体の URI パラメータ名（`mode`, `cache`, `immutable`, `nolock`, `psow`, `modeof`）を一覧確認する場面や、`newConn` 周辺の行番号確認では `view_file` が早かった。

---

## 足りなかった点・改善があると嬉しい点

- **インターフェースの「ドキュメントコメントのみ」や「実装している全インターフェース一覧（逆引き）」**:
  - 課題3では `minigo inspect outline database/sql/driver` で 30 個のインターフェース名を拾ってから `minigo inspect impl --in modernc.org/sqlite` に列挙して渡した。「`modernc.org/sqlite` の型が `database/sql/driver` のどのインターフェースを実装しているか」を一発で聞けるコマンド（パッケージ×パッケージ、または型→実装済みインターフェース）があるとさらに楽。
- **関数内ローカル型やファイル内行番号付きでの `var _ = ...` 検索**:
  - `minigo inspect refs` に無いリテラル文字列・コメント検索（例: `var _ driver.` の確認）は `git grep` や `grep` に切り替えた。
- **`outline --json` で「ある型の全メソッド（別ファイル含む）」をまとめるオプション**:
  - `Store` のメソッドを列挙したいとき、`go doc` のようにレシーバ型単位でフラットに取れると集計スクリプトが書きやすい。
- **呼び出し元の `def` で `--also-tags` もしくは自動タグ推測**:
  - `refs` / `symbols` で `story_pages.go:1109` を見つけたあと、そのまま同じフラグで `def` を叩けると手戻りが減る。
