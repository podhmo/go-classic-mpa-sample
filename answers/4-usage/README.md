# Store 公開メソッド利用集計

実行方法:

```sh
cd answers/4-usage
./run.sh
```

`answers/4-usage.csv` を再生成します。詳細な参照位置を見るときは次を実行します。

```sh
cd answers/4-usage
go run . -root ../.. -detail >/tmp/4-usage.csv
```

集計方法:

- `internal/store` の `Store` について、`*Store` の method set にある exported method を対象にします。
- selector 式 (`x.Method`) 1 か所を 1 件として数えます。interface の宣言や、interface への代入だけでは数えません。
- `direct` は、`_test.go` 以外で receiver の静的型が `store.Store` / `*store.Store` のものです。
- `via_interface` は、`_test.go` 以外で receiver の静的型が interface であり、`*store.Store` がその interface を構造的に満たすものです。動的型が実際に `*Store` かどうかは区別しません。このため `io.Closer` のような小さい interface 経由の参照も含まれます。
- `test` は `_test.go` 内の direct/interface を合計したものです。
- `go/packages` でテストを含めて `./...` を load します。build tag なしと `-tags=story,e2e` の 2 回を実行し、同じソース位置の重複は除きます。`cmd/storybook` など nested module は root module の `./...` に入らないため対象外です。
