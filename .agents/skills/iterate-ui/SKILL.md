---
name: iterate-ui
description: Use when changing go-classic-mpa-sample UI (`internal/web/templates/`, `internal/web/static/`, `story_pages.go`, or web handlers/pages) to iterate in the homemade storybook without the app DB/server. Switch to `verify-ui` for real-app behavior.
---

# Iterate on the UI without the backend

The detailed, human-facing storybook guide is
`docs/ja/for-ui-designer.md`; treat it as the canonical reference for the
server, index UI, export, and hot-reload behavior. This skill is only the
agent checklist — keep it thin and update the canonical guide rather than
copying details here.

## Required loop

1. Start once and keep running:

   ```sh
   make storybook-watch          # classic only; or make storybook
   make storybook-library-watch  # classic + Laravel comparison in one index
   ```

2. Edit templates, static assets, fixtures/stories, or renderer/view-model
   code. Classic stories and Laravel views/stories are reread per request,
   so a browser reload is enough. Restart is expected only for compiled host
   Go code (`internal/laravelapp` handlers or `internal/laravelstory`).
3. Check the narrowest relevant surface first:
   - existing page → its story plus the group's variants grid
   - new state → add a print story in `internal/web/story_pages.go`
   - new page/handler → add its render helper/story, and a `StoryHttp*` when
     route status or headers matter
   - narrow layout → the width switcher/grid at 360px
4. In a headless context use `curl` or playwright-cli against the storybook.
   Attach screenshots to the PR when the change is visual.
5. Run the regression net before finishing:

   ```sh
   make test-storybook
   ```

   It intentionally uses `-count=1` because stories are interpreted at
   runtime. For corpus-wide visual coverage use `tools/visual-diff.sh`.

## Hard rules

- Do not start `zatudan`, create a DB, or seed data for markup/CSS iteration;
  the storybook renders against fake data precisely to avoid that.
- Story files in `internal/web` carry `//go:build story`; they never ship in
  the app binary. Keep stories and fixtures in `story_pages.go` as pure
  script.
- Every print story declares `//storybook:group renderXxx` in its doc
  comment. Do not rely on minigo's last-call inference; trailing helpers can
  steal the group.
- JavaScript policy lives in `docs/ja/decisions.md` ("JavaScript 方針"):
  declarative HTML/CSS first, JS only when its behavior is verifiable through
  the storybook, and external `/static/` files only because inline scripts are
  blocked by CSP.
- When the question becomes "does it work in the real app" — real store, PRG,
  middleware, browser events, console/CSP — switch to the `verify-ui` skill.
