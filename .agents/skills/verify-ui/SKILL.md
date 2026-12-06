---
name: verify-ui
description: Use after a UI change on go-classic-mpa-sample when the homemade storybook is no longer enough and the change must be exercised in the real running app end-to-end — real routing/middleware, the real SQLite store, PRG redirects, view transitions across navigations, JavaScript event behavior, or console/CSP errors — by driving a real browser with playwright-cli against `go run ./cmd/zatudan` on :8080.
---

# Verify UI changes against the real app

The homemade storybook (see the `iterate-ui` skill) is the iteration
loop — but it renders pages against fake data and cannot prove what
only the real app has: the actual mux and middleware chain, the SQLite
store, POST→Redirect→GET flows, cross-document view transitions on
real navigations, and the real CSP response headers. When a change
needs that level of proof, run the app and drive a real browser.

## Start the app

```sh
go run ./cmd/zatudan -seed                    # http://127.0.0.1:8080, db: zatudan.db
go run ./cmd/zatudan -seed -db /tmp/e2e.db    # scratch DB — demo issues seed on first launch
```

Always pass `-seed` (or `ZATUDAN_SEED=1`) for UI verification: without it
the server starts with master data only (workspace, labels, categories)
and empty issue/discussion tables. `SeedDemoData` is a no-op on a
non-empty table, so a fresh `-db` file gives you demo issues, comments
and labels with zero setup. The `init` subcommand exists for schema
maintenance but is **not** needed to run the app.

Verify that the server you are driving is the one you started. On a shared
box port 8080 may already belong to another agent's server; a successful
`curl http://127.0.0.1:8080/...` does not prove your scratch DB is in use.
If startup says `address already in use`, do not test that URL as your own —
restart with an explicit free port such as
`go run ./cmd/zatudan -seed -db /tmp/e2e.db -addr 127.0.0.1:18080`, and keep
the startup log `(db: /tmp/e2e.db)` with the evidence.

Before browser work, write down the verification target: address, DB path,
server log path, the `go run` wrapper PID, and the PID actually listening on
the port. The startup line already carries the address and DB path; capture
the listener and command line with:

```sh
lsof -tiTCP:18080 -sTCP:LISTEN
ps -o pid,ppid,cmd -p $(lsof -tiTCP:18080 -sTCP:LISTEN)
```

Keep the log under `/tmp` and cite this target note in the verification
evidence; do not commit raw logs, DBs, or `.playwright-cli/` output.

The PID captured for `go run ./cmd/zatudan` is the Go tool wrapper, not the
server. Killing that wrapper can leave the child binary in `go-build/.../exe/`
serving the port. Stop the listener instead, then confirm the port is closed:

```sh
lsof -tiTCP:18080 -sTCP:LISTEN | xargs -r kill
```

## Drive the browser with playwright-cli

Command-level usage lives in `.claude/skills/playwright-cli`
(`pnpm dlx @playwright/cli` when the global command is absent). The
usual session shape:

```bash
playwright-cli open http://127.0.0.1:8080/
playwright-cli snapshot            # refs for click/fill targets
playwright-cli click e15
playwright-cli fill e5 "title" --submit
playwright-cli console             # JS errors / CSP violations — must stay empty
playwright-cli screenshot --filename=after-change.png
```

Run every playwright-cli command from the repository working directory; the
CLI's browser-session state is cwd-dependent, so omitting `workdir` can make
an open browser appear as `(no browsers)`. `run-code` also does not open a
browser by itself: if it reports `The browser 'default' is not open`, run
`open` first in the same working directory/session and then rerun the code.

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
- **CSP**: `console` and `requests` show no blocked resources. Inline
  `<script>` is blocked regardless of the current `script-src`
  policy — inline JS is the classic failure; check the served
  directive in `internal/web/web.go`.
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
- **A `beforeunload` modal means the click did not navigate**. When a dirty
  form is expected to warn, use `dialog-dismiss` to stay or `dialog-accept`
  to allow the pending navigation, and record which choice the test needed.
  If the dialog appears after a successful save/post or from a clean form,
  treat it as an app dirty-tracking bug — do not accept it just to make the
  test pass.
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

## Hard rules

- Verify against the real server, not the storybook, when the question
  is "does it work in the app" — storybook fakes the store and adds
  its own chrome around the page.
- A `playwright-cli console` free of unexpected errors is part of done
  for any JS- or CSP-touching change; a blocked-script violation means
  the change does not work in production either.
- Screenshots/short videos of the verified flow belong on the PR for
  visual changes (`gh pr comment --attach`, see
  `.claude/skills/playwright-cli/references/pr-attachments.md`).
