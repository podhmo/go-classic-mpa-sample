# declscope を使った Go リアーキテクチャ計画

調査日: 2026-12-13。対象は main `5b754c4` 相当、ツールは [mpyw/declscope](https://github.com/mpyw/declscope) v0.26.0。元の論点は [issue #183](https://github.com/podhmo/go-classic-mpa-sample/issues/183) の「goの掃除と整理」。先行調査として、minigo 側の実験記録 `podhmo/minigo` `docs/sketch/ja/experiment-declscope.md` も参照した。

## 結論を先に

1. declscope の `boundary` は「バグ件数」ではなく、**ファイル名と宣言の所有権が合っているか**の catalog として使う。このリポジトリでは production code で 385 件、test 込みで 438 件だった。件数そのものより、どの宣言がどの namespace から必要とされているかを見る。
2. 全面導入の第一歩として package を分割しない。declscope の前提どおり flat package を保ち、**共有基盤は shared と明示し、置き場所の悪い helper は正しい file/namespace へ移す**。大きな package split は import cycle と exported API の増加を招くので採らない。
3. `-fix` を全件適用しない。`-fix` は boundary を shared に広げる操作なので、所有権違いを直さず現状維持を宣言してしまう。今回はツールの報告を信じて、まずファイル位置とシンボル名を人間が調整し、本当に共有なものだけ `//declscope:shared` とする。
4. naming rule (`qualify`) は全体有効化しない。`Store` や HTTP handler の method が feature file に分かれる現行構造に機械的な prefix を付けると、`IssuesGetIssue` のような逆に読みにくい名前になる。ただし `body` / `author` / `parseTime` のように汎用すぎる局所名は、所有権を表す名前へ個別に直す。
5. 第一回の実施対象は `internal/export`・`internal/store`・`internal/gitrepo`・`internal/client`。小さく、かつ「feature 間をまたぐ helper」「実行基盤」「DTO 変換」という典型パターンを含む。`internal/api`・`internal/web`・`internal/cli` は第二回以降に route registration の所有権を含めて扱う。

## 調査結果

production code (`-test=false`) の boundary 件数:

| package | reported | 主な構造 |
|---|---:|---|
| `internal/web` | 195 | `web.go` / `render.go` の共有基盤と feature handler が相互参照 |
| `internal/api` | 84 | `api.go` の handler/DTO/write helper と各 resource handler が相互参照 |
| `internal/cli` | 56 | command registry / output helper / feature command が相互参照 |
| `internal/gitrepo` | 18 | git 実行基盤・validation・merge-tree parser・cache の所有権が混在 |
| `internal/client` | 16 | HTTP 基盤は shared でよいが、DTO 変換 helper が issue/label file に寄っている |
| `internal/store` | 11 | `Store.db` / SQL helper は共有基盤。一方 `commitTx` や `isUniqueViolation` の置き場所は所有者とずれている |
| `internal/export` | 5 | PR export が issue/discussion export の markdown helper を直接利用 |

test 込みでは 438 件。test 側の多くは `newTestStore` や fixture helper の共有なので、production の所有権を決めた後に fixture file へ寄せるか `shared` と明示する。第一回では production code を優先する。

## 採用する境界の考え方

declscope は exported/unexported の下に、package 内の file/namespace scope を追加する。ここでは次のように読む。

- **private**: その file/namespace だけが触る実装詳細。既定値なので注釈は不要
- **shared**: 同じ package の他 feature から使う内部基盤。`//declscope:shared` で意図を明示する
- **core**: package の中心になる型や public contract を持つ file。core に置くだけでは shared にはならない
- **explicit namespace**: 1 つの抽象が複数 file に分かれるときだけ `//declscope:namespace` で束ねる

重要なのは、shared を増やすこと自体は目的ではないこと。shared にするのは「この宣言は package 内の共通基盤である」と言えるものだけにし、feature 固有の helper が偶然他 feature から使われている場合は移動または命名で所有権を直す。

## 第一回の実施計画

### `internal/export`: markdown 表現 helper の所有権を分ける

現状は `pulls.go` が `markdown.go` の `body`・`oneLine`・`author`・`rfc3339`・`moderationSuffix` を使っている。これは PR export が issue/discussion export の private implementation に依存しているように見えるが、実体は markdown export 共通の表現 helper である。

- 共有 helper を `format.go` へ移す
- 汎用すぎる名前を markdown 出力の文脈が分かる名前へ変える
  - `body` → `writeMarkdownBody`
  - `oneLine` → `markdownOneLine`
  - `author` → `markdownAuthor`
  - `rfc3339` → `markdownRFC3339`
  - `moderationSuffix` → `markdownModerationSuffix`
- `labelNames` / `yesNo` は issue/discussion export だけが使うので `markdown.go` に残し、private のままにする

### `internal/store`: SQL 基盤と transaction 基盤を feature file から出す

現状の主要 crossing は次の2系統。

- `Store.db`、`scanner`、`checkAffected`、`checkVersionedAffected`、`nullID` などの SQL 基盤を各 feature file が使う
- `commitTx` が `changes.go` にありながら全 mutator から使われ、`isUniqueViolation` が `labels.go` にありながら `pulls.go` からも使われる

実施内容:

- SQL 共通 helper を `sql.go` に集める。`scanner` は `rowScanner`、`nullID` は `nullAuthorID` に改名し、意味を所有者から読めるようにする
- `commitTx` を change notification の watcher から切り離し、transaction 基盤として `tx.go` へ移す
- `isUniqueViolation` を label 固有 helper から SQL 基盤へ移す
- `Store.db` は単一 `Store` 型に対する feature method 群の共通基盤なので、package 内 shared と明示する
- `scanModeration` / `setHidden` / `normalizePage` は file 名と意味が合っているため移動せず、cross-feature で使う意図だけ shared と明示する

### `internal/gitrepo`: 実行・validation・merge-tree parsing・cache を分ける

現状は `gitrepo.go` が public contract、git 実行、env 整形、version parser を持ち、`ops.go` が validation helper、`merge.go` が merge-tree parserを持っている。実際の利用方向はそれぞれ複数 file にまたがる。

実施内容:

- git 実行基盤 (`gitResult`、`runGit`、`Repo.run`、`identityEnv` など) を `run.go` へ分け、shared な内部基盤として明示する
- ref/path/SHA validation を `validate.go` へ集め、`checkRevArg` は `validateRevArg`、`isHex` は `isHexObjectID` に改名する
- `parseVersion` は repository resolution だけが使うので `resolve.go` へ移し、`parseGitVersion` に改名する。対応する test も `resolve_test.go` 側へ寄せる
- `parseMergeTreeNames` は merge-tree output の parser として独立させ、merge / merge check の双方から使う shared helper にする
- pull pair cache は read-only git query の implementation なので、cache file と ops file を明示的な namespace として束ねる。`Repo` が cache 型を保持する部分だけ shared と明示する

### `internal/client`: wire DTO 変換を feature file から出す

現状は `discussions.go` や `pulls.go` が `issues.go` の `userFromDTO` / `moderationFromDTO` / `parseTime`、`labels.go` の `labelFromDTO` を使っている。これらは issue/label 固有ではなく API wire format の共通変換である。

実施内容:

- DTO 変換 helper を `dto.go` に集める
- `parseTime` は `parseAPITime` に改名し、wire format の時刻であることを名前に出す
- `Client` の HTTP 基盤 (`do`、`wsPath`、`requestOptions` など) は feature method 群の共通基盤なので、package 内 shared と明示する

## 第二回以降の方向

`internal/api`・`internal/web`・`internal/cli` は、単に helper を shared にするだけでは構造が改善しない。中心にあるのは composition root が feature handler 群を直接知っていることなので、次の方向で別 PR に分ける。

1. route/command registration を feature file 側へ移し、feature の公開入口だけを shared にする
2. `api.go` / `web.go` / `cli.go` は transport・rendering・output の共通基盤として core/shared を明示する
3. template/render/output helper の所有権を整理し、cross-feature helper は utility file へ移す
4. test fixture helper を `fixture_test.go` などへ集めるか、shared であることを明示する
5. 必要になった段階で `.declscope.yaml` と baseline を導入し、新規 crossing だけを CI/検証コマンドで止める

## 検証方法

第一回の実施後は次を確認する。

```sh
go test ./...
go vet ./...
go vet -tags story ./...
out="$(git ls-files '*.go' | xargs gofmt -l)" && test -z "$out"
```

declscope は v0.26.0 を pin し、第一回の対象 package では production code の boundary が 0 になることを確認する。

```sh
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 -test=false \
  ./internal/export ./internal/store ./internal/gitrepo ./internal/client
```

全体の survey も記録し、残件が `internal/api`・`internal/web`・`internal/cli` に集中していることを確認する。raw output はコミットせず、結果は PR とこの文書への追記、または `docs/ja/decisions.md` の判断記録に蒸留する。

## 却下する案

- **全件 `-fix`**: すべてを shared に広げるため、所有権違いを保存してしまう
- **機械的な prefix rename**: `qualify` の suggested fix は候補名であって best name ではない。特に `Store` / handler method 全体への適用は読みにくい
- **大きな package split**: feature 間共有型が多く、exported API を不必要に広げる。declscope を使う目的は flat package を保ちつつ内部境界を見える化することなので逆方向
- **baseline を最初に全件作る**: 現状を封印する前に、小さい package で ownership の正し方を確立する。baseline は残件の意味を説明できるようになってから検討する
