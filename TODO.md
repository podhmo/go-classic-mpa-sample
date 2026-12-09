# TODO — Go classic MPA Issue Tracker

> **Note on updating this file:** upkeep rules live in
> [`.agents/skills/todo-md/SKILL.md`](.agents/skills/todo-md/SKILL.md) —
> follow them whenever you add or complete a task. Short version: this file
> lists actionable work only (`[ ]` / `[-]`); mark finished work `[x]` — a
> periodic GC sweep (`make todo-gc`) appends such entries to `TODO-archive.md`.

Source spec: `docs/ja/prompts.md` (Go 1.27+, `net/http`, `html/template`, `database/sql`, SQLite via `modernc.org/sqlite`, no JavaScript, no web frameworks, no ORM).

Module path: `github.com/podhmo/go-classic-mpa-sample`

## To Be Implemented

- [-] **Laravel Go らしいリアーキテクチャ**: PR #158 で導入済みの strangler migration を土台に、Laravel Go で最初から書いた場合に近い skeleton layout / resource handler / services/actions 構成へ寄せる。固定軸は古典的 SSR とモダンブラウザ機能の利用で、Inertia/React 化は目的にしない。計画の正は `docs/sketch/ja/laravel-go-rearchitecture.md`。
  - [x] **リアーキテクチャ計画の記録**: upstream `laravel/go` v0.3.0 skeleton、同梱 skills、version-matched framework docs を再確認し、現行構成との差分・再検討する decisions・段階計画を `docs/sketch/ja/laravel-go-rearchitecture.md` と `docs/ja/decisions.md` に記録する。
  - [x] **bootstrap/routes/resources layout 分離**: `internal/laravelapp/app.go` の route table や app wiring を `bootstrap/`、`routes/`、root `resources/` へ behavior unchanged で移し、storybook/test の constructor も追従する。
  - [x] **小さい resource handler package 化**: workspaces/auth/shell/preview/labels を `handlers/<resource>/` へ移し、handler struct 中心の monolith から package-level CRUD action 中心の構成へ寄せる。
  - [x] **issues/discussions/pulls handler package化**: 大きい resource を `handlers/issues`、`handlers/discussions`、`handlers/pulls` へ分割し、custom verb 相当は sub-resource の意味で整理する。shared form/fragment helper の owner を決める。
  - [x] **services/actions の導入**: store/repo/hub を `services.From` 経由に寄せ、comment mutation、moderation、pull merge/status/repair-pin などの multi-step operation を `actions/` へ切り出す。cmd/zatudan 起動処理との責務も見直す。
  - [x] **legacy browser fallback の解体**: browser HTML の残存 ownership を inventory し、workspaceless compatibility redirect、JSON API composition、static assetsのresources/bootstrap分離は済み。production fallbackはstyled 404だけのnarrow adapterとし、classic renderer/template/storyはproduction所有物ではなくcomparison corpusとして残す判断を記録する。
  - [-] **persistence/auth の再設計**: cost を考慮しない方針に基づき、Laravel ORM/model・auth/session を使わない既存判断を再検討する。timestamp encoding、merge reservation token/expiry分離、Laravel sqlite connection/migration/database session table、legacy storeとの shared pool は導入済み。password hashのlogin-time bcrypt migration、Laravel session direct化、browser users read/writeのmodel action化、browser workspace create/delete/read projection、browser label management read/writeのmodel/action化、browser issue create/update/delete/statusとcomment create/edit/delete/hideのmodel transaction化、browser issue list/detail/comment read projectionのmodel/eager-load化、browser discussion create/update/delete、thread/reply create、answer mark、thread/reply moderationのmodel transaction化、browser discussion list/detail/thread/reply read projection、browser pull list/detail/files/comment read projectionのmodel/eager-load化、browser pull create/update/close/reopen/merge reservation/comment write/moderationのmodel transaction化、browser issue/discussion formとlabel managementのlabel read統一も済み。browser workspace lookup、workspaceless compatibility redirectのresource解決、production API/CLIのworkspace read/write、issue/comment/label read projection、issue/comment write、discussion read/write、pull read/write、label write、API token read/write/startup detection、production serverのchange watcher watermark/polling/purge、startup/initのworkspace/category/shared label master data seedingもmodel/action/seeder統一済み。remember-me loginはframeworkの `remember_web` cookie/session再認証へ移行済みで、legacy session upgrade bridgeは撤去済み。残りは legacy sessions table/schema owner撤去可否、他resourceのoptimistic concurrency/transaction ownership/changes atomic writeである。
  - [-] **API/test/storybook の整理**: `/api/v1` compatibility と Laravel API routes の owner を再判断し、大型 `app_test.go` は resource feature test へ分割済みで、残りは API owner と storybook boundary/minigo gaps の再評価である。services.Store union、storybookの大型fixtureStore narrowing、production API/static compositionのbootstrap分離は済みで、compiled host boundary、minigo/x/storybook の不足を再評価する。
- [x] **Laravel Go 移植実験**: `docs/sketch/ja/laravel-go.md` の strangler fig 方針に沿って、Laravel front controller と fallback を動かし、小さい resource から段階移植する。完全移行ではなく実験的な vertical slice の検証から始める。
  - [x] **一次情報調査**: 公式 skeleton、pkg.go.dev、version-matched docs を `docs/sketch/ja/laravel-go.md` に整理する。
  - [x] **workspace vertical slice**: `/workspaces` 一覧・作成・削除確認/削除を Laravel handler + view に移し、それ以外の route を legacy fallback で維持する。
  - [x] **workspace slice の parity 回収**: Laravel view 側の i18n、language switcher、pulls navigation、static cache busting、login/register の next URL など、legacy layout とずれている部分を埋める。
  - [x] **workspace live-update slice**: Laravel view の storybook coverage、`Response.Fragment` による workspace list partial、`web.StreamEvents` による SSE invalidation を小さい vertical slice で検証する。
  - [x] **labels 管理の Laravel 移行**: list/create/edit/update/archive/restore を legacy URL のまま移し、storybook coverage を追加する。
  - [x] **storybook lane 統合**: legacy app corpus と Laravel corpus を1つの index で見られるようにする。minigo `x/storybook.Library` を consumer 側へ接続し、Laravel view の UI-only 編集が restart なしで反映されることも確認した。
  - [x] **storybook fixture の live endpoint noise 整理**: unified library では Laravel fixture page の SSE URL が classic-only fallback へ向かい、browser console に 404 noise が出ていた。non-conflicting list endpoint と Laravel fixture ID の detail endpoint だけを `laravelstory.ServeLiveFixture` 経由で Laravel fixture app へ proxy し、console noise を消す。
  - [x] **auth login/logout slice**: auth/session ownership を legacy store に残す方針を決め、`/login` GET/POST と `/logout` POST を Laravel route/view へ移し、safe next、shared session cookie、validation redirect-back/old input、legacy layout でも失効できる tokenless logout contract を検証する。
  - [x] **auth register slice**: `/register` GET/POST を Laravel route/view へ移し、name trim、100文字上限、password 8–256文字、duplicate name、即時 login session、safe next を legacy contract と比較しながら検証する。
  - [x] **issues list/delete/live update slice**: 小さい方の issues list を Laravel へ移し、filters/pagination/delete confirmation/delete POST/fragment/SSE invalidation を legacy contract と比較しながら検証する。
  - [x] **discussions list/delete/live update slice**: issues list と対称に discussions list を Laravel へ移し、category/answered/q/sort filters、pagination、delete confirmation/delete POST、fragment/SSE invalidation、list-visible mutation の change topic を検証する。
  - [x] **form-driven partial POST の移行設計**: `X-Partial` POST、Laravel validation の `InputError`/`WithErrors`/422 fragment、redirect-back/old-input contract の対応を決める。
  - [x] **discussion create slice**: 小さい write slice として discussion create form/POST を Laravel へ移し、category/label validation、redirect-back/old input、draft cleanup cookie、成功後の legacy detail 遷移を検証する。
  - [x] **form partial helper + discussion edit slice**: form-driven partial POST を shared helper 化し、discussion create/edit に適用する。detail/thread/edit を比較し、最小境界の edit を移行して validation、redirect-back/old input、draft cleanup、CSRF、version conflict、live update topic を検証した。
  - [x] **issue edit slice**: discussion detail/thread/comment と小さい form を比較し、最小境界の issue edit form/POST を Laravel へ移す。validation、redirect-back/old input、markdown editor/draft cleanup、CSRF、version conflict、live update topic を検証した。
  - [x] **次 resource の移行判断**: discussion detail/thread/comment と issue create/status を比較し、legacy renderer との境界が最小の issue create を選ぶ。status POST は form markup が legacy detail renderer に埋め込まれ、Laravel CSRF token bridge が必要なため後回しにした。
  - [x] **issue create slice**: issue create form/POST を Laravel へ移し、validation、redirect-back/old input、current-request-only partial old input、markdown editor/draft cleanup、CSRF、legacy session author、live update topic、実ブラウザ遷移を検証した。
  - [x] **次 write slice の移行判断**: issue status、issue detail/comment、discussion detail/thread/comment を比較し、CSRF token を無理に bridge しない coherent な最小境界として issue detail/comment を選ぶ。status は article fragment を共有するため同じ slice で移す。
  - [x] **issue detail/comment slice**: issue detail、comment create、status POST、article/comments fragments を Laravel へ移し、validation、redirect-back/old input、current-request-only partial old input、CSRF、legacy session author、live update topic、fragment response を検証する。
  - [x] **issue detail remaining write slice**: comment edit/delete/hide/unhide、markdown export、detail SSE の所有境界を決めて移した。comment moderation は legacy partial fragment と moderation form の整合を検証した。
  - [x] **markdown preview slice**: `/preview` と `/w/{workspace}/preview` の所有境界を決めて移した。stateless endpoint として CSRF/session を外しつつ、legacy cross-origin protection・body limit・workspace linkify・markdown whitespace を保つことを検証した。
  - [x] **discussion detail/thread/reply slice**: detail renderer、thread/reply composer、answer mark、edit/delete/hide/unhide、threads/replies/article fragments、detail SSE、markdown export を Laravel へ移す。nested lookup、fragment response、reply draft restore、live update topic を検証する。
  - [x] **legacy compatibility route の整理**: `/issues`、`/discussions` など workspaceless redirect/compat route を Laravel へ移すか legacy fallback に残すか決める。
  - [x] **go.laravel.com v0.3.0 追従判断**: skeleton clone は v0.3.0 を使い、CSRF mismatch が 419 から 403 + `X-CSRF-Error` へ変わっている。pulls slice へ入る前に upgrade するか v0.2.0 pin を続けるか決める。
  - [x] **pulls browser slice の分割判断**: git-backed PR list/detail/create/edit/files/comments/status/repair-pin/merge/events/fragments を vertical slice に分解し、gitrepo ownership と SSE/fragment/comment moderation の境界を決める。
  - [x] **pulls browser slice の移行**: 分割判断に従って pulls routes を Laravel へ移し、git-backed merge/status/comment contract、CSRF、live update、partial response を検証する。
    - [x] **pulls metadata shell slice**: `/pulls` list、`/pulls/new` + create、`/pulls/{id}/edit` + update を移し、repo injection、ref normalization、create pin、CSRF、validation、pagination/filter、version conflict を検証する。
    - [x] **pulls detail live/moderation slice**: detail、article/comments fragments、detail SSE、comment edit/delete/hide/unhide を移す。comment create POST は files page 側 form も同じ endpoint を使うため次 slice に残す。
    - [x] **pulls files/comment creation slice**: files changed page と `/pulls/{id}/comments` POST を一緒に移し、diff rendering、rename/left-side anchor、snippet snapshot、partial append、CSRF を検証する。
    - [x] **pulls git mutation slice**: status close/reopen、repair-pin、merge confirmation/POST を移し、pin、merge reservation、conflict/dirty/concurrent update、timeout、PRG/fragment contract を検証する。
    - [x] **pulls legacy browser cleanup**: legacy HTML pulls handlers/routes/templates/renderers の dead code を外し、API/CLI ownership を変えずに browser route の最終 parity を確認する。
  - [x] **残存 shell/static/API 境界の判断**: home、locale endpoint、static assets、JSON API、404 fallback を Laravel へ移す対象とするか、legacy ownership のまま残すかを docs に決める。
  - [x] **shell home/locale slice**: root redirect と `/locale` endpoint を Laravel へ移し、default workspace fallback、Referer sanitization、lang cookie、legacy direct/test contract を検証する。
  - [x] **Laravel error page parity slice**: migrated Laravel routes の 404/409/422/500 が framework generic page になっている差分を洗い出し、legacy styled error page 相当を Laravel view/custom error rendering で再現するか決めて実装する。
  - [x] **Laravel ORM/model 移行判断**: 既存 `internal/store` の system of record を維持するか、Unix timestamp schema conversion を含めて Laravel ORM へ移すかを実験結果から判断する。
- [x] **minigo storybook 更新追従**: 最新の `x/storybook`（fixture generation 等）で全 story / app mount / export が動くことを確認し、古い制限由来の迂回実装や手順を素直な使い方へ整理する。見つかった upstream 側の不足は minigo issue へ返す。

Guides referenced below are in the `modern-web-guidance` catalog (`.agents/skills/modern-web-guidance/`): run `npx -y modern-web-guidance@latest retrieve "<id>"` before implementing. Prefer declarative HTML/CSS; JavaScript is allowed only when its behavior can be verified via the storybook (`docs/ja/decisions.md` "JavaScript 方針") — entries marked **JS** need a `/static/` external file (CSP `script-src 'self'`; inline `<script>` stays blocked). When the first JS file lands, update the "No JavaScript." claim in `layout.html`'s footer.
