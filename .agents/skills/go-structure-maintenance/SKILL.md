---
name: go-structure-maintenance
description: Periodic Go ownership/structure maintenance for this repository using declscope. Use for scheduled structural audits, after large feature/refactor rounds, when `make check-declscope` fails, or before adding/changing `//declscope:` directives, namespaces, core files, or `.declscope.yaml`.
---

# Go structure maintenance with declscope

このリポジトリでは、declscope を「警告を機械的に消す linter」ではなく、flat package 内の所有権を定期点検する道具として使う。正規の背景記録は `docs/sketch/ja/declscope-rearchitecture.md`、作者側の意図は [mpyw の記事](https://zenn.dev/yumemi_inc/articles/go-declscope-file-scoped-private) と declscope v0.26.0 同梱 skill を参照する。

## 自動化できるもの・できないもの

定期的にそのまま実行できるのは、すでに採用済みの invariant である。

```sh
make check-declscope
go test ./...
go vet ./...
go vet -tags story ./...
```

`make check-declscope` は通常/story 両 configuration で `shrink` と analyzer を実行し、boundary・surplus・unused・directive を検査する。ここは決定論的なので、CI や定期自動実行に向く。

一方、`qualify` と namespace/core の判断は全自動化しない。これらは「名前を変えろ」という報告ではなく、「宣言名・ファイル名・namespace が同じ関心範囲を指しているか」という設計問いなので、file move、file rename、`//declscope:namespace`、`//declscope:core`、vocabulary、rename のどれが正しいかをその都度判断する。全件 `-fix` や機械的な prefix rename は禁止。

## 定期 audit の手順

大きな feature 追加後、構造 refactor 後、または数週間〜1か月程度の maintenance で次を行う。

1. まず `make check-declscope` を通す。boundary が出たら新しい越境を塞ぐ。既存の shared を広げる前に、呼ぶ側を移す・helper を正しい file へ移す・論理単位を同じ namespace に束ねる、の順で考える。
2. `declscope survey` で declared/baselined/core の状態を見る。reported 0 でも baseline や core だらけなら「決めた」ではなく「隠した」可能性がある。
3. `qualify` は throwaway config で測定する。リポジトリに `.declscope.yaml` を置かず、次の一時 file を使う。

```sh
cat >/tmp/declscope-qualify.yaml <<'EOF'
rules:
  naming:
    qualify: ondemand
    exported: true
EOF
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 survey -config /tmp/declscope-qualify.yaml ./...
```

4. 気になる package は `inspect` で namespace saturation を見る。`grep` で件数を数えず、survey/inspect の JSON か markdown を読む。

```sh
go run github.com/mpyw/declscope/cmd/declscope@v0.26.0 inspect -config /tmp/declscope-qualify.yaml ./internal/web
```

5. raw output はコミットしない。判断したことだけを PR body、`docs/ja/decisions.md`、必要なら `docs/sketch/ja/declscope-rearchitecture.md` に蒸留する。

## トリアージ順

`qualify` の残件は上から順に処理する。最初のほうで潰れると後続の rename candidate が消えることがある。

1. **namespace が間違っている**: 複数形ファイル名が作る `issues` と識別子の単数形 `Issue` がずれているような場合は、production file と対応する `*_test.go` の両方に `//declscope:namespace issue` を書く。既存 file の大量 rename は避ける。
2. **中心 contract が core になっていない**: package の主題そのもの（例: `api.go` / `web.go` / `cli.go` / `client.go` / `store.go`）は `//declscope:core` にする。core は shared を意味しないので、公開範囲は別途判断する。
3. **1つの論理単位が複数 file に分かれている**: 例は `gitrepo.go` + `ops.go` + `errors.go`、`markdown.go` + `format.go`。同じ namespace または core に束ね、不要になった shared/ignore を削除する。
4. **shared が広すぎる**: file-level shared は「file 全体が共有基盤」と言える場合だけ。実際に越境する declaration だけへ narrow する。private implementation detail は `//declscope:private` で戻す。
5. **file の関心が広すぎる**: saturation が高い file は split candidate。共有基盤 file を安易に core にしない。core に入れすぎると、その中だけ flat package に戻る。
6. **語彙の問題**: `PR` のような domain abbreviation や、`hide` が `moderation` の一部であるような関係は vocabulary candidate。vocabulary は config 変更なので owner に確認する。
7. **最後に個別 rename**: 名前が単に間違っているものだけを直す。diagnostic が提案する prefix は答えではなく候補。

## 現在知られている qualify 論点

2026-12-15 時点の残件は、個別 rename より先に次の判断を必要とする。詳細は `docs/sketch/ja/declscope-rearchitecture.md` の「記事再読後の見直し」を参照。

- `pull` namespace に対する `PR` 略称
- `moderation` namespace に対する `HideReason*`
- `transport` / `output` / `runtime` のような大きな共有基盤 file を core にするほど中心か、概念 file に分けるべきか
- `account` に user/session/API token が混在している点
- `comment` に thread/reply が混在している点

これらは定期的に再測定するが、0 にすることが目的ではない。新規構造が既存の判断に従っているか、shared/core/namespace が過剰に広がっていないかを見るのが目的である。

## `.declscope.yaml` を追加するとき

config はリポジトリオーナーの運用決定なので、agent が audit の途中で勝手に追加しない。`qualify` を有効化する場合は、少なくとも次を owner と確認する。

- `rules.naming.qualify: ondemand` を採用するか
- `rules.naming.exported: true` を採用するか
- `pull: [pr]` のような vocabulary をどこまで入れるか
- 残っている構造論点を file split / core / vocabulary のどれで解くか

config を追加したら `make check-declscope` が自動で拾う。有効化後も、diagnostic を全件 rename で消さず、この skill のトリアージ順を使う。
