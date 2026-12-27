# `answers/4-usage`: `*store.Store` 公開メソッド利用集計

`minigo inspect outline` と `minigo inspect refs` を使い、`internal/store` の `*store.Store` の公開メソッド全92個の参照件数を集計して CSV（`method,direct,via_interface,test`）を出力する独立した Go モジュールです。

## 前提

- `PATH` 上に `minigo` があること（本作業ではコミット `b8e03ef37332eab17409bcb5ecfdaba0314d6835` をビルドしたものを使用）。
- Go 1.27 以上。

## 実行方法

```sh
cd answers/4-usage
go run . -repo ../.. -out ../4-usage.csv
```

標準出力に出す場合は `-out` を省略します。

```sh
cd answers/4-usage
go run . -repo ../..
```

## オプション

- `-repo`: 対象リポジトリのルートディレクトリ（デフォルト `.`）
- `-out`: 出力 CSV のパス（省略時は標準出力）
- `-also-tags`: `minigo inspect refs` に渡す追加ビルドタグ（カンマ区切り、デフォルト `e2e,story`。空文字で無効化）

## 集計ルール

1. `minigo inspect outline --json ./internal/store` で `Store` 型に属する公開メソッド（`internal/store/store.go` 内の `members` と、他ファイルのトップレベル宣言の両方）を列挙する。
2. 全メソッドをまとめて `minigo inspect refs --json --limit 0 --also-tags e2e --also-tags story` に渡す（`cmd/storybook`、`tools/todo-gc`、`answers/4-usage` などの別モジュールは `minigo` により自動的に除外される）。
3. 各メソッドについて次を数える:
   - `direct`: `refs` のうち `test` が `false` の件数
   - `via_interface`: `via_interface` のうち `test` が `false` の件数
   - `test`: `refs` および `via_interface` のうち `test` が `true`（`*_test.go`）の件数の合計
4. 未解決（`undecided`）と `notes` は標準エラー出力に出す。本リポジトリのコミット `dc1d1106e4c5b3022dd2c271b0f8b38de057432b` では `undecided` は 0 件。

## 注意点

- `via_interface` は `*store.Store` が構造的に満たすインターフェース経由の参照件数です。たとえば `Store.UpdateComment` は実行時には `*store.ScopedStore` や `*client.Client` が使われる `cli.issueCommentBackend` を `*store.Store` も構造的に満たすため 1 件計上されます。同様に `Store.Close` の `via_interface=7` には `cli.tokenStore`（3件）と `io.Closer`（4件）が含まれます。
- `internal/storetest/*.go` は `_test.go` ではないため、`via_interface` 側に計上されます。
- `--also-tags e2e,story` の有無で `4-usage.csv` の値に差分がないことを確認済みです。
