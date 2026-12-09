# minigo / x/storybook gaps メモ

Laravel Go リアーキテクチャ中に見つかった minigo と `x/storybook` の不足・迂回を集約する。個々の再現条件や過去の経緯は `storybook-with-minigo.md`、`laravel-go-evaluation.md`、PR #158 系の分析資料にも残る。

## 2026-12-09時点の inventory

### multi-book static export 未対応

`-book` 複数 lane mode では `-o` static export を拒否している。これは zatudan 側の制限ではなく `x/storybook` 側の未実装で、consumer は `-http` live server で確認する。unified index を静的 export したい場合は upstream 対応が必要。

### shared `/static/` は entry order の first-match

Library には book ごとの namespaced static URL があるが、story HTML 内の absolute `/static/app.css` は book namespaceを知らない。したがって shared `/static/` は entry order の first-matchになり、同名assetを lane ごとに変えられない。zatudan は classic/laravel が同じapplication assetを使うので問題ないが、本当に lane ごとのassetが必要なら upstream で URL rewrite か book-aware resolution が要る。

### `Book.Static` は book dir 基準ではなく実行cwd基準

`Book.Static` を省略した場合だけ `<Book.Dir>/static` になる。明示 path は `filepath.Abs` 相当で実行cwdから解決されるため、assetを `resources/static` のような application root 側へ移すと、multi-book consumer がcwdに依存する pathを指定する必要がある。zatudan は `applicationStaticDir` で book dir から repo root を推定し、失敗時だけcwd fallbackしている。upstream では `Static` を `Book.Dir` 基準で解決する option、または `StaticFS`/absolute resources hook があると consumer の迂回を消せる。

### compiled host boundary は interpreter の外

Laravel lane は minigo interpreting ではなく compiled Go host (`internal/laravelstory`) が renderする。これは Laravel framework/context/sqlite fixtureを minigo に bindするより deterministic で速いが、Go host codeの変更は storybook process再起動まで反映されない。`resources/views` と `resources/static` はdisk read/FileServerなのでUI編集 loopは維持できている。upstream gapというより boundary design の代償だが、compiled hostのreload hookがあれば改善できる。

### fixture は read-only

storybook fixture appは `sqlite::memory:` へのSQL fixtureを正とし、route proxy対象の判定だけnarrow fixtureStoreを使う。mutation後のSSE/partial DOM semantic verificationはstorybookではなく実サーバで行う。stateful interactionをstorybookに寄せるには、fixture mutation semanticsをhost側で設計する必要がある。

### filter表示名と一致規則の小さな不一致

unified indexのfilterは表示上 namespaced identity (`classic/...`) を見せるが、`classic/` まで入力すると0件になり、`classic` では絞り込める。実害は小さいが upstream UX gap として残す。
