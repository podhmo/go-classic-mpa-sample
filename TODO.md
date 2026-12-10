# TODO — Go classic MPA Issue Tracker

> **Note on updating this file:** upkeep rules live in
> [`.agents/skills/todo-md/SKILL.md`](.agents/skills/todo-md/SKILL.md) —
> follow them whenever you add or complete a task. Short version: this file
> lists actionable work only (`[ ]` / `[-]`); mark finished work `[x]` — a
> periodic GC sweep (`make todo-gc`) appends such entries to `TODO-archive.md`.

Source spec: `docs/ja/prompts.md` (Go 1.27+, `net/http`, `html/template`, `database/sql`, SQLite via `modernc.org/sqlite`, no JavaScript, no web frameworks, no ORM).

Module path: `github.com/podhmo/go-classic-mpa-sample`

## To Be Implemented

- [x] **zatu agent coordination guide**: `zatudan-agent-guide` skill、階層化された CLI help、共有 DB opt-in 手順、2 cwd での issue/discussion 往復確認を行う。対象は [issue #168](https://github.com/podhmo/go-classic-mpa-sample/issues/168)。CLI/server の既定 DB は cwd の `zatudan.db` のまま維持する。
- [x] **minigo storybook 更新追従**: 最新の `x/storybook`（fixture generation 等）で全 story / app mount / export が動くことを確認し、古い制限由来の迂回実装や手順を素直な使い方へ整理する。見つかった upstream 側の不足は minigo issue へ返す。

Guides referenced below are in the `modern-web-guidance` catalog (`.agents/skills/modern-web-guidance/`): run `npx -y modern-web-guidance@latest retrieve "<id>"` before implementing. Prefer declarative HTML/CSS; JavaScript is allowed only when its behavior can be verified via the storybook (`docs/ja/decisions.md` "JavaScript 方針") — entries marked **JS** need a `/static/` external file (CSP `script-src 'self'`; inline `<script>` stays blocked). When the first JS file lands, update the "No JavaScript." claim in `layout.html`'s footer.
