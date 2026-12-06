---
name: verify-ui
description: Use after a UI change on go-classic-mpa-sample when the homemade storybook is no longer enough and the change must be exercised in the real running app end-to-end — real routing/middleware, the real SQLite store, PRG redirects, view transitions across navigations, JavaScript event behavior, or console/CSP errors — by driving a real browser with playwright-cli against a disposable dev-server instance.
---

# Verify UI changes against the real app

The homemade storybook (see the `iterate-ui` skill) is the iteration
loop — but it renders pages against fake data and cannot prove what
only the real app has: the actual mux and middleware chain, the SQLite
store, POST→Redirect→GET flows, cross-document view transitions on
real navigations, and the real CSP response headers. When a change
needs that level of proof, run the app and drive a real browser.

## Start the app

Use the disposable dev-server helper. It builds a temporary binary, chooses
a free port, creates a scratch DB, seeds demo data, waits for `/login` to
answer HTTP 200, and prints the verification target:

```sh
tools/dev-server.sh start verify
```

Keep the printed target (`url`, `port`, `db`, `pid`, `log`, `binary`) with
the verification evidence. It proves which server the browser is using and
keeps scratch state under `/tmp`; do not commit raw logs, DBs, binaries, or
`.playwright-cli/` output. Use a distinctive instance name when more than
one server is needed.

Explicit targets are available when the test needs them:

```sh
tools/dev-server.sh start verify --port 18080 --db /tmp/e2e.db
tools/dev-server.sh start empty --no-seed   # master data only, no demo rows
```

Seeded demo data is the default because most UI verification needs issues,
comments and labels with zero setup. `--no-seed` is for intentionally
testing the master-data-only empty state. The seeded login is `demo` /
`demo`; use it for flows that require an authenticated user.

Lifecycle commands use the same instance name:

```sh
tools/dev-server.sh status verify
tools/dev-server.sh logs verify
tools/dev-server.sh stop verify
```

Do not substitute `go run ./cmd/zatudan` for this flow: the captured `go run`
PID is the Go tool wrapper, and killing it can leave the real child server
serving the port. The helper runs the built binary directly and `stop`
kills only the recorded process after checking that it is the recorded
binary. The binary is a snapshot of the tree at `start` time — after editing
app code, stop and start the instance again. After stopping, confirm the port
no longer answers before trusting negative evidence.

## Drive the browser with playwright-cli

Command-level usage lives in `.claude/skills/playwright-cli`. If the
global command is absent, run the same commands through
`pnpm dlx @playwright/cli` (for example,
`pnpm dlx @playwright/cli open ...`). Copy the `url` printed by
`dev-server.sh start`; `<port>` below is a placeholder, not a literal URL.
The usual session shape:

```bash
playwright-cli open http://127.0.0.1:<port>/
playwright-cli snapshot            # refs for click/fill targets
playwright-cli click e15
playwright-cli fill e5 "title" --submit
playwright-cli console             # unexpected JS errors / CSP violations
playwright-cli screenshot --filename=after-change.png
```

Run every playwright-cli command from the repository working directory; the
CLI's browser-session state is cwd-dependent, so omitting `workdir` can make
an open browser appear as `(no browsers)`. Start from clean browser state:
close an existing browser before `open` (or use a fresh named session), and
close it after collecting evidence. Otherwise cookies/login state from the
previous run leaks into this one. `run-code` also does not open a browser by
itself: if it reports `The browser 'default' is not open`, run `open` first
in the same working directory/session and then rerun the code.

On this box a `.playwright/cli.config.json` pinning the chromium
executable may be required (see `docs/ja/pitfalls.md`); the repo
blueprint generates it at session start.

## What to check

Pick from this list what the change actually touches — the storybook
already covers markup/CSS variants, so this pass is about **behavior**:

- **The changed flow end-to-end**: submit the real form, follow the
  PRG redirect, confirm the flash/updated list renders from the store.
- **JavaScript (when present — policy in `docs/ja/decisions.md`)**:
  events fire and mutate the DOM as intended; JS is only allowed
  because this skill makes it verifiable. `console` must show no
  unexpected errors (see "Reading playwright-cli output" for validation
  and autofocus noise).
- **CSP**: `console` and `requests --static` show no blocked resources.
  Plain `requests` hides static requests, so it is not enough for CSP or
  asset evidence. Inline `<script>` is blocked regardless of the current
  `script-src` policy — inline JS is the classic failure; check the
  served directive in `internal/web/web.go`.
- **View transitions / CSS-only behavior**: click a real navigation
  (not `goto`) and confirm the transition/range styling engages.
- **Viewport**: `playwright-cli resize 360 800` for the narrow layout
  the storybook `?w=360` only approximates.
- **Regression**: `go test ./...` still covers server-side behavior;
  this skill is the visual/interactive complement, not a replacement.

## Reading playwright-cli output

Use `.claude/skills/playwright-cli` for command syntax. These are the
interpretation rules for this app's verification:

- **Strict mode violation** means the locator matched multiple elements; it
  does not mean the feature is missing. Use `snapshot` or `find` to inspect
  the surrounding row/form, choose the intended element's ref, and act on
  that ref. After a partial DOM swap, take a fresh snapshot because refs go
  stale.
- **A `beforeunload` modal means the click did not navigate**. The modal
  message can be empty; judge it by the modal kind and by what happens after
  the dialog action. When a dirty form is expected to warn, use
  `dialog-dismiss` to stay or `dialog-accept` to allow the pending
  navigation, and record which choice the test needed. If the dialog
  appears after a successful save/post or from a clean form, treat it as an
  app dirty-tracking bug — do not accept it just to make the test pass.
- **An intentional validation POST can look like a console error**. Chromium
  logs `[ERROR] Failed to load resource: the server responded with a status
  of 422` and `requests` shows `[POST] ... => [422]` even when invalid input
  is supposed to produce that 422. Count it as expected only while testing
  the validation path and only when the rendered error/focus behavior is
  correct; a 422 during a success-path submit is still a failure.
- **Autofocus INFO messages are not JS errors**. Chromium can emit `[INFO]
  Autofocus processing was blocked because a document already has a focused
  element` on a partial 422 swap, or `... because a document's URL has a
  fragment` after fragment navigation. Do not count the INFO itself as a
  failure, but do not use it as proof of focus either — verify the active
  element or snapshot.
- **Partial fragment updates need immediate composite evidence**. Capture
  the unchanged URL, active element, toast text, updated DOM and `console`
  immediately after the submit, before another action or navigation can
  clear them. A compact probe is enough:

  ```bash
  playwright-cli eval "() => ({url: location.href, active: document.activeElement?.id || document.activeElement?.tagName, toast: [...document.querySelectorAll('[role=status],.toast')].map(x => x.textContent.trim()).filter(Boolean)})"
  ```

  In `requests --static`, a successful partial comment/post-like flow is
  usually a `200` POST followed by a `200` fragment GET rather than a full
  page navigation.
- **`console` is scoped to the current navigation**. A console error visible
  on one page is gone after `goto`/form navigation even if it was never
  reviewed. Check `console` immediately after each significant action and
  before navigating away; a clean console at the end only covers the final
  page.
- **Use `requests --static` as the first network trace**. It can show the
  exact PRG chain (`POST ... => [303]` followed by `GET ... => [200]`) and
  fragment traffic. Plain `requests` may hide too much for asset/CSP
  evidence, and rows can occasionally be absent or stale; do not infer that
  a feature is missing from network rows alone. When the exact redirect
  chain matters and `requests --static` is insufficient, capture navigation
  responses and walk `response.request().redirectedFrom()` inside one
  `run-code` script; otherwise the POST action, final URL and rendered
  store state are enough.

## Hard rules

- Verify against the real server, not the storybook, when the question
  is "does it work in the app" — storybook fakes the store and adds
  its own chrome around the page.
- A `playwright-cli console` free of unexpected errors after each
  significant step is part of done for any JS- or CSP-touching change; a
  blocked-script violation means the change does not work in production
  either.
- Screenshots/short videos of the verified flow belong on the PR for
  visual changes (`gh pr comment --attach`, see
  `.claude/skills/playwright-cli/references/pr-attachments.md`).
