# AGENTS.md

このリポジトリで作業するエージェントは `docs/ja/policy.md` に従うこと。

## ドキュメント

- `docs/ja/policy.md` — 作業ポリシー（タスク分解・サブエージェント運用・記録ルール・検証方針）。**必ず読んで従う**
- `docs/ja/pitfalls.md` — 過去にハマった落とし穴（作業前に目を通すとよい）
- `docs/ja/decisions.md` — 設計判断の記録（変更時は追記する）
- `docs/ja/bugs.md` — 既知のバグ・問題点（発見したら重要度つきで記録）
- `docs/ja/open-questions.md` — 実装前に判断が必要な論点（回答が必要なものを転記し、回答後は TODO.md へ移す）
- `docs/ja/prompts.md` — 元の仕様書
- `docs/ja/roadmap.md` — バージョン計画（v1: issue tracker 現行 / v2: アカウント+discussions / v3 候補）
- `docs/ja/for-ui-designer.md` — デザイン担当者向け。css/js/html を書き換えながら見た目を確認する人が、自作 storybook でアプリ本体なしに試行錯誤する手順
- `docs/ja/ui-rules.md` — UI 規約の集約（現行実装の「正」・採用した代案・変更予定・N/A を一元化）。UI を触る作業では先に参照する
- `TODO.md` — タスクの分解・進捗（追加・完了・GC の運用ルールは `.agents/skills/todo-md/SKILL.md` に必ず従う）
- `TODO-archive.md` — 完了済みタスクの追記専用アーカイブ（直接編集しない、`make todo-gc` で自動追記）

## スキル

- `.agents/skills/todo-md/` — TODO.md / TODO-archive.md の運用ルール。タスクの追記・完了・部分完了時は必ず参照する
- `.agents/skills/go-structure-maintenance/` — declscope を使った定期構造 maintenance。namespace/core/shared/qualify の判断基準と測定手順。大きな構造変更後や `make check-declscope` 失敗時に参照する
- `.agents/skills/modern-web-guidance/` — HTML/CSS・クライアント側UIの実装・更新前に参照する
- `.agents/skills/iterate-ui/` — UI 変更時の storybook 中心の反復チェックリスト。UI を触る作業では必ず参照する
- `.agents/skills/verify-ui/` — UI 変更後に実サーバ + playwright-cli で動作確認へ広げるときのスキル
- `.agents/skills/zatu-cli/` — issue/discussion を gh 風 CLI `zatu` で操作するスキル（使い方の正は `zatu --help`）
- `.agents/skills/zatudan-agent-guide/` — 複数エージェントが共有 DB を明示し、issue/discussion/comment/thread で進捗・質問・決定をやり取りするスキル

## 主要コマンド

```sh
go run ./cmd/zatudan                    # 手動起動 (http://localhost:8080、マスターデータのみ)
go run ./cmd/zatudan -seed              # 手動起動 + demo データ投入
tools/dev-server.sh start verify        # 実ブラウザ検証用の使い捨てサーバ（URL/PID/DB/log を記録）
go run ./cmd/zatudan -db app.db init    # DB スキーマ+index を明示的に初期化
go run ./cmd/zatu --help                # issue/discussion を操作する gh 風 CLI（全階層で --help 有効）
tools/demo-history.sh [DB]              # zatu のみでデモ履歴をリプレイ（CLI の実行リファレンスでもある）
tools/demo-pr-history.sh [DB] [REPO]    # 実 git repo + `zatu pr` で PR 履歴をリプレイ
go test ./...               # 全テスト（unit + store + E2E）
make test-storybook         # storybook の回帰テスト（-count=1 固定）
make check-declscope        # declscope の exportedness / ownership 検査（v0.28.0 pin）
go vet ./... && out="$(git ls-files '*.go' | xargs gofmt -l)" && test -z "$out"  # 静的解析・フォーマット確認（コミット前に。third_party を除外）
go fix ./...                # モダナイズ（必要に応じて）
make todo-gc                # TODO.md の [x] 項目を TODO-archive.md へ移す
```

実ブラウザでの画面検証が必要なら `playwright-cli`（`.claude/skills/playwright-cli` スキル参照、`pnpm dlx @playwright/cli` 経由）を使える。UI 変更後の動作確認フローは `.agents/skills/verify-ui/` 参照。
