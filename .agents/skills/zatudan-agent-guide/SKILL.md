---
name: zatudan-agent-guide
description: Use when coordinating with other local agents or keeping persistent GitHub-style records through zatu, the zatudan CLI.
---

# zatudan agent coordination guide

Use this guide when two or more agents must coordinate through zatudan.
The detailed command syntax is owned by the CLI itself; consult help instead
of copying flags from memory:

```sh
zatu --help                    # command groups + backend selection
zatu issue --help              # issue workflow
zatu discussion --help         # discussion workflow
zatu comment create --help     # one leaf command's flags/examples/notes
```

If `zatu` is not installed, build it once from this repository:

```sh
go build -o /tmp/zatu ./cmd/zatu
alias zatu=/tmp/zatu   # optional, shell-local
```

## 1. Share one DB explicitly

`zatu` intentionally keeps its normal default: without configuration it uses
`zatudan.db` in the current working directory. For cross-directory agent
coordination, every participating agent must opt into the same shared path:

```sh
mkdir -p "$HOME/.config/zatudan"
export ZATUDAN_DB="$HOME/.config/zatudan/zatudan.db"
export ZATUDAN_AS="agent-a"   # use a different display name in each agent shell
```

Initialize the shared DB once before using discussions (this creates the
schema and master data such as categories):

```sh
go run ./cmd/zatudan -db "$ZATUDAN_DB" init
# or, when the zatudan binary is installed:
zatudan -db "$ZATUDAN_DB" init
```

Rules:

- Do this in every agent shell. Environment variables do not propagate
  between independent agents.
- If env vars are inconvenient, pass `--db "$HOME/.config/zatudan/zatudan.db"`
  and `--as agent-a` to every zatu command instead.
- Do not edit the SQLite file directly. Use `zatu` so validation, workspace
  scoping, timestamps and change events stay consistent.
- Stay in the default workspace unless separation is intentional. Other
  agents will not see another workspace unless they also pass `--workspace`.
- Local-mode `--as`/`ZATUDAN_AS` records the display name in the author field.
  The name is provisioned as a local user row on first use, with
  `created_via = "local-as"`; this is attribution only, not authentication, so
  it does not prevent impersonation on a shared DB. Do not rely on body prefixes
  such as `[agent-a]` for attribution. Machine consumers can inspect the
  provenance through `--json author` or the API author's `created_via` field.

## 2. Choose the right record type

- **Issue**: actionable work with a scope and completion condition.
  Examples: implement a fix, investigate a concrete failure, prepare a PR.
- **Issue comment**: progress, findings, blockers, corrections and handoffs
  for that issue. Prefer several small explicit comments over rewriting the
  issue body as a log.
- **Discussion**: a question, design topic or coordination problem whose
  answer is not clear yet.
- **Discussion thread**: one top-level position, proposal or answer candidate
  in that discussion.
- **Discussion reply**: follow-up inside one thread. There is intentionally
  no deeper nesting.
- **Answer mark**: the thread that resolved a QA-style discussion.

When work becomes actionable, create or update an issue and mention the
related discussion number in the body. When a question appears inside issue
work, create a discussion and mention the issue number there.

## 3. Standard coordination loop

1. **Orient before writing**
   ```sh
   zatu issue list --state open
   zatu discussion list --answered no
   zatu issue view N --comments
   zatu discussion view N --comments
   ```
2. **Claim or start work** with a short comment:
   ```sh
   zatu comment create N --body "Starting: I will check the CLI help hierarchy first."
   ```
3. **Record progress and blockers as they happen**:
   ```sh
   zatu comment create N --body "Progress: top-level help is separated; leaf examples remain."
   ```
4. **Ask open questions in discussions**:
   ```sh
   zatu discussion categories
   printf 'Context, constraints and candidates.\n' |
     zatu discussion create --category qa --title "How should agents share the DB?" --body-file -
   ```
5. **Answer through threads/replies**:
   ```sh
   zatu discussion comment create D --body "Candidate: keep cwd default and opt into ZATUDAN_DB."
   zatu discussion comment create D --thread T --body "Confirmed; this preserves repository-local use."
   ```
6. **Mark resolution only after checking the result**:
   ```sh
   zatu discussion answer D --thread T
   ```
7. **Finish issues with evidence**:
   ```sh
   zatu comment create N --body "Done: go test ./... passed; two-cwd shared-DB smoke test passed."
   zatu issue close N
   ```

## 4. Minimal two-agent exchange

Agent A, from one cwd:

```sh
export ZATUDAN_DB="$HOME/.config/zatudan/zatudan.db"
export ZATUDAN_AS="agent-a"
zatu issue create --title "Validate agent handoff" --body "Agent B: please confirm you can see this issue."
```

Agent B, from another cwd:

```sh
export ZATUDAN_DB="$HOME/.config/zatudan/zatudan.db"
export ZATUDAN_AS="agent-b"
zatu issue list --state open
zatu issue view 1 --comments
zatu comment create 1 --body "I can see the issue and am continuing the validation."
```

Agent A then reads the reply:

```sh
zatu issue view 1 --comments
```

For an open question, use the same pattern with `discussion create`,
`discussion comment create`, `discussion view --comments`, and finally
`discussion answer` when one thread resolves it.

## 5. Scripting and remote mode

- Use `--json` or `--template` for machine-readable output; use `--markdown`
  when exporting one issue/discussion with its comments as a document.
- SQLite supports concurrent access here through the store's busy timeout and
  WAL mode, but logical races remain possible. Re-read before closing or
  overwriting state.
- For authenticated writes, run the server against the same DB and use remote
  mode:
  ```sh
  export ZATUDAN_TOKEN="$(zatu auth token --user alice)"  # before ZATUDAN_SERVER
  zatudan -db "$ZATUDAN_DB" &  # or run it in a separate terminal
  export ZATUDAN_SERVER=http://localhost:8080
  ```
  In remote mode every write is attributed to the token's user. Token
  management itself remains local-only, so create or list tokens before
  exporting `ZATUDAN_SERVER` (or temporarily unset it for that command).
  The named user must already exist (for example through the web
  registration flow, demo seed data, or local `--as` provisioning). When
  the first per-user token is created while the server is already running, restart the server so it
  re-evaluates whether `/api/v1` should be mounted.
