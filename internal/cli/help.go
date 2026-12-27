package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// leafHelpExtra is the prose that cannot be derived from flag definitions:
// when to use a command, a small realistic invocation, and coordination
// notes for agents sharing one tracker database.
type leafHelpExtra struct {
	summary  string
	examples string
	notes    string
}

var leafHelpExtras = map[string]leafHelpExtra{
	"issue list": {
		summary: "Find actionable work and check its current state before starting or updating it.",
		examples: `  zatu issue list --state open
  zatu issue list --search "is:open label:bug"
  zatu issue list --state all --json id,title,status`,
		notes: "Search supports is:open, is:closed, label:NAME and author:NAME qualifiers in addition to plain text.",
	},
	"issue view": {
		summary: "Read one issue with its context before editing, commenting, closing or reopening it.",
		examples: `  zatu issue view 12 --comments
  zatu issue view 12 --markdown
  zatu issue view 12 --json title,status,comments --comments`,
		notes: "--comments is usually the right form for agents: it includes the prior progress and open questions that a bare view omits.",
	},
	"issue create": {
		summary: "File a concrete, actionable unit of work for yourself or another agent.",
		examples: `  printf 'Context, acceptance criteria and links go here.\n' | \
    zatu issue create --title "Implement CLI help examples" --body-file -
  zatu issue create --title "Investigate flaky CLI test" --label bug`,
		notes: "Prefer a body with context and completion criteria. Use labels for routing; use a discussion instead when the work itself is still unclear.",
	},
	"issue edit": {
		summary: "Correct the canonical issue text when the scope or acceptance criteria changed.",
		examples: `  zatu issue edit 12 --title "Implement CLI help examples"
  zatu issue edit 12 --body-file updated-body.md
  zatu issue edit 12 --label bug --label enhancement`,
		notes: "Do not use edit as a progress log: add a comment instead, so the history remains visible to other agents. Use issue close/reopen for state changes.",
	},
	"comment create": {
		summary: "Add a progress update, finding, blocker or handoff note to an issue without rewriting its history.",
		examples: `  zatu comment create 12 --body "Started: reproducing the default-DB path locally."
  printf 'Result: fixed; remaining risk is PR repo detection.\n' | zatu comment create 12 --body-file -`,
		notes: "Small explicit updates are easier for another agent to resume from than one large final message. Include what changed, what is verified and what remains.",
	},
	"discussion list": {
		summary: "Scan open questions, design topics and answered discussions before starting a coordination thread.",
		examples: `  zatu discussion list --category qa --answered no
  zatu discussion list --search "agent coordination"
  zatu discussion categories`,
	},
	"discussion view": {
		summary: "Read a discussion together with its threads and replies before answering or marking a resolution.",
		examples: `  zatu discussion view 8 --comments
  zatu discussion view 8 --markdown`,
		notes: "Threads are top-level responses; replies stay inside a thread. --comments shows both, including the answer mark.",
	},
	"discussion create": {
		summary: "Start a question or open-ended coordination topic that is not yet an actionable issue.",
		examples: `  zatu discussion categories
  printf 'Context, constraints and candidate answers go here.\n' | \
    zatu discussion create --category qa --title "How should agents hand off work?" --body-file -`,
		notes: "Use categories to make the topic discoverable. When a thread resolves the question, mark it with zatu discussion answer.",
	},
	"discussion edit": {
		summary: "Correct the canonical discussion text when the question or context changes.",
		examples: `  zatu discussion edit 8 --title "How should agents hand off work?"
  zatu discussion edit 8 --category general`,
	},
	"discussion comment create": {
		summary: "Start a thread in a discussion, or reply inside an existing thread.",
		examples: `  zatu discussion comment create 8 --body "Candidate: use issues for execution and discussions for open questions."
  zatu discussion comment create 8 --thread 3 --body "This worked in my verification because both agents shared the DB."`,
		notes: "Omit --thread for a new top-level thread. Pass --thread for a reply; nested replies beyond that are intentionally not modeled.",
	},
	"discussion answer": {
		summary: "Mark the thread that resolved a question, or remove that mark with --unmark.",
		examples: `  zatu discussion answer 8 --thread 3
  zatu discussion answer 8 --thread 3 --unmark`,
		notes: "Only QA-style discussions use the answer mark. The mark points at a thread, not an individual reply.",
	},
	"discussion categories": {
		summary: "List the valid category slugs accepted by discussion create/list/edit.",
		examples: `  zatu discussion categories
  zatu discussion categories --json slug,name`,
	},
	"label list": {
		summary: "Inspect label names before using them in issue/discussion create or edit commands.",
		examples: `  zatu label list
  zatu label list --kind discussion`,
	},
	"workspace list": {
		summary:  "List isolated tracker workspaces and their issue/discussion counts.",
		examples: `  zatu workspace list`,
		notes:    "Most coordination belongs in the default workspace. Use another workspace only when the separation is intentional, because agents will not see it unless they pass --workspace.",
	},
	"workspace create": {
		summary:  "Create an isolated workspace for a separate project or experiment.",
		examples: `  zatu workspace create experiment --name "Experiment"`,
	},
	"auth token": {
		summary: "Issue a per-user API token for remote mode, where writes are attributed to that user.",
		examples: `  zatu auth token --user alice
  export ZATUDAN_TOKEN="$(zatu auth token --user alice)"`,
		notes: "The plaintext token is printed once on stdout. Token management is local-only, so create it before exporting ZATUDAN_SERVER. Local-mode writes can use --as for unauthenticated attribution; use remote mode when authenticated authorship matters.",
	},
	"auth token list": {
		summary: "List issued token ids and owners without exposing plaintext tokens.",
		examples: `  zatu auth token list
  zatu auth token list --user alice --json id,user`,
	},
	"api": {
		summary: "Call the remote JSON API directly when the typed commands do not cover an endpoint.",
		examples: `  zatu api /issues -f state=open
  zatu api /issues/12/comments -X POST -f body="Progress update"`,
		notes: "Requires --server/ZATUDAN_SERVER. -f values are strings; -F parses numbers, booleans and null.",
	},
	"completion": {
		summary:  "Print the static shell completion script for bash, zsh or fish.",
		examples: `  zatu completion zsh > ~/.zsh/completions/_zatu`,
	},
}

// printLeafUsage writes one leaf command's usage line plus its flag set
// (the flag definitions are the source of truth — no duplicated flag
// lists in help strings). The flag package's own "Usage of ..." header
// stays on io.Discard; this replaces it.
//
//declscope:shared
func (o Options) printLeafUsage(fs *flag.FlagSet, argHint string) {
	renderLeafUsage(o.stdout, fs, argHint)
}

//declscope:shared
func leafUsageError(fs *flag.FlagSet, argHint, msg string) error {
	var b strings.Builder
	renderLeafUsage(&b, fs, argHint)
	return usageError{msg: msg, usage: b.String()}
}

func renderLeafUsage(w io.Writer, fs *flag.FlagSet, argHint string) {
	fmt.Fprintf(w, "usage: zatu %s", fs.Name())
	if argHint != "" {
		fmt.Fprintf(w, " %s", argHint)
	}
	fmt.Fprint(w, " [flags]\n")
	extra := leafHelpExtras[fs.Name()]
	if extra.summary != "" {
		fmt.Fprintf(w, "\n%s\n", extra.summary)
	}
	hasFlags := false
	fs.VisitAll(func(*flag.Flag) { hasFlags = true })
	if hasFlags {
		fmt.Fprint(w, "\noptions:\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
		fs.SetOutput(io.Discard)
	}
	if extra.examples != "" {
		fmt.Fprintf(w, "\nexamples:\n%s\n", extra.examples)
	}
	if extra.notes != "" {
		fmt.Fprintf(w, "\nnotes:\n  %s\n", extra.notes)
	}
}
