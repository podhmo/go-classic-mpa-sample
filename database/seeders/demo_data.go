package seeders

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

const (
	seedStatusOpen         = "open"
	seedStatusClosed       = "closed"
	seedKindLabelIssue     = "issue"
	seedCategoryFormatOpen = "open"
	seedCategoryFormatQA   = "qa"
)

type seedCategory struct {
	Name        string
	Slug        string
	Description string
	Format      string
}

// seedDemoModels inserts the demo corpus through Laravel models and the query
// builder. The frozen classic store keeps its own plain-SQL compatibility copy
// internally so this production corpus can remain model-owned.
func seedDemoModels(ctx context.Context) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		hasIssues, err := model.Query[models.Issue]().Exists(ctx)
		if err != nil {
			return err
		}
		if !hasIssues {
			if err := seedIssuesAndLabelsModels(ctx); err != nil {
				return err
			}
		}

		hasCategories, err := model.Query[models.DiscussionCategory]().Exists(ctx)
		if err != nil {
			return err
		}
		if !hasCategories {
			categories := make([]models.DiscussionCategory, 0, len(seedCategoryRows))
			for _, c := range seedCategoryRows {
				categories = append(categories, models.DiscussionCategory{Name: c.Name, Slug: c.Slug, Description: c.Description, Format: c.Format})
			}
			if err := model.CreateMany(ctx, categories); err != nil {
				return err
			}
		}

		hasDiscussions, err := model.Query[models.Discussion]().Exists(ctx)
		if err != nil {
			return err
		}
		if !hasDiscussions {
			if err := seedDiscussionsModels(ctx); err != nil {
				return err
			}
		}

		demoHash, err := (hash.Hasher{}).Make("demo")
		if err != nil {
			return err
		}
		if _, _, err := model.FirstOrCreate[models.User](ctx,
			db.Values{"name": "demo"},
			db.Values{"password": demoHash, "created_at": time.Now().UTC()},
		); err != nil {
			return err
		}
		return nil
	})
}

func seedModelTime(now time.Time, age time.Duration) time.Time {
	return time.Unix(now.Add(-age).Unix(), 0).UTC()
}

func seedWorkspaceModel(ctx context.Context) (*models.Workspace, error) {
	workspace, err := model.Query[models.Workspace]().Scope(models.WorkspaceWithSlug(models.DefaultWorkspaceSlug)).First(ctx)
	if err == nil {
		return &workspace, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}
	workspace, err = model.Query[models.Workspace]().Oldest("id").First(ctx)
	if err != nil {
		return nil, err
	}
	return &workspace, nil
}

func seedIssuesAndLabelsModels(ctx context.Context) error {
	workspace, err := seedWorkspaceModel(ctx)
	if err != nil {
		return err
	}
	labels, err := model.Query[models.Label]().
		WhereNull("workspace_id").
		Scope(models.LabelOfKind(seedKindLabelIssue)).
		Scope(models.LabelActive).
		Get(ctx)
	if err != nil {
		return err
	}
	labelIDs := map[string]int64{}
	for _, label := range labels {
		labelIDs[label.Name] = label.ID
	}

	now := time.Now().UTC()
	for _, si := range seedIssues {
		created := seedModelTime(now, si.age)
		updated := created
		if si.status == seedStatusClosed {
			updated = seedModelTime(now, si.age-4*time.Hour)
		}
		issue := models.Issue{
			Title:     si.title,
			Body:      si.body,
			Status:    si.status,
			CreatedAt: created,
			UpdatedAt: updated,
		}
		if err := model.CreateRelated(ctx, workspace, &issue, "issues"); err != nil {
			return err
		}
		for _, name := range si.labels {
			labelID, ok := labelIDs[name]
			if !ok {
				continue
			}
			if err := model.AttachTo(ctx, &issue, "labels", labelID); err != nil {
				return err
			}
		}
		comments := make([]models.Comment, 0, len(si.comments))
		for _, c := range si.comments {
			comments = append(comments, models.Comment{Body: c.body, CreatedAt: seedModelTime(now, c.age)})
		}
		if err := model.CreateManyRelated(ctx, &issue, comments, "comments"); err != nil {
			return err
		}
	}
	return nil
}

func seedDiscussionsModels(ctx context.Context) error {
	workspace, err := seedWorkspaceModel(ctx)
	if err != nil {
		return err
	}
	categories, err := model.Query[models.DiscussionCategory]().Get(ctx)
	if err != nil {
		return err
	}
	categoriesBySlug := map[string]models.DiscussionCategory{}
	for _, category := range categories {
		categoriesBySlug[category.Slug] = category
	}

	now := time.Now().UTC()
	for _, sd := range seedDiscussionRows {
		created := seedModelTime(now, sd.age)
		updated := created
		for _, thread := range sd.threads {
			if at := seedModelTime(now, thread.age); at.After(updated) {
				updated = at
			}
			for _, comment := range thread.comments {
				if at := seedModelTime(now, comment.age); at.After(updated) {
					updated = at
				}
			}
		}
		discussion := models.Discussion{
			Title:     sd.title,
			Body:      sd.body,
			CreatedAt: created,
			UpdatedAt: updated,
		}
		model.Associate(&discussion, categoriesBySlug[sd.category], "category")
		if err := model.CreateRelated(ctx, workspace, &discussion, "discussions"); err != nil {
			return err
		}
		threads := make([]models.DiscussionThread, 0, len(sd.threads))
		for _, seedThread := range sd.threads {
			threads = append(threads, models.DiscussionThread{
				IsAnswer:  seedThread.isAnswer,
				Body:      seedThread.body,
				CreatedAt: seedModelTime(now, seedThread.age),
			})
		}
		if err := model.CreateManyRelated(ctx, &discussion, threads, "threads"); err != nil {
			return err
		}
		for i, seedThread := range sd.threads {
			comments := make([]models.DiscussionComment, 0, len(seedThread.comments))
			for _, seedComment := range seedThread.comments {
				comments = append(comments, models.DiscussionComment{Body: seedComment.body, CreatedAt: seedModelTime(now, seedComment.age)})
			}
			if err := model.CreateManyRelated(ctx, &threads[i], comments, "comments"); err != nil {
				return err
			}
		}
	}
	return nil
}

type seedComment struct {
	body string
	age  time.Duration
}

type seedIssue struct {
	title    string
	body     string
	status   string
	age      time.Duration
	labels   []string
	comments []seedComment
}

var seedIssues = []seedIssue{
	{
		title:  "Crash when opening an empty project",
		body:   "The app panics with an index-out-of-range error when a project with no files is opened.\n\nSteps to reproduce:\n1. Create a new project\n2. Do not add any files\n3. Press Open",
		status: seedStatusOpen,
		age:    6*24*time.Hour + 12*time.Hour,
		labels: []string{"Bug"},
		comments: []seedComment{
			{body: "Reproduced on macOS and Linux. Windows seems unaffected.", age: 6*24*time.Hour + 6*time.Hour},
			{body: "Bisected to the changes in the file scanner last week.", age: 6 * 24 * time.Hour},
		},
	},
	{
		title:  "Add dark mode to the settings page",
		body:   "Several users asked for a dark theme. A `prefers-color-scheme` media query should cover most of it without any JavaScript.",
		status: seedStatusOpen,
		age:    5 * 24 * time.Hour,
		labels: []string{"Feature", "Enhancement"},
		comments: []seedComment{
			{body: "I can pick this up. Proposal: two CSS custom property sets toggled by the media query.", age: 4*24*time.Hour + 18*time.Hour},
			{body: "Sounds good. Please keep the contrast ratio at AA or better.", age: 4*24*time.Hour + 9*time.Hour},
			{body: "Draft palette posted; the dark surface color still needs work.", age: 4 * 24 * time.Hour},
		},
	},
	{
		title:  "Typo in the getting-started guide",
		body:   "\"Recieve\" should be \"Receive\" in the second paragraph.",
		status: seedStatusClosed,
		age:    4*24*time.Hour + 6*time.Hour,
		labels: []string{"Documentation"},
		comments: []seedComment{
			{body: "Fixed, thanks for the report.", age: 4 * 24 * time.Hour},
		},
	},
	{
		title: "Search slows down with 10,000+ records",
		body: `Search latency grows roughly linearly once the record count crosses about ten thousand. On a mid-range laptop a query that used to return instantly now takes around two seconds.

A quick profile shows almost all of the time is spent in the substring scan rather than in sorting or pagination, so an index alone probably will not fix it.

Possible directions: an FTS5 virtual table, a trigram index, or simply capping the scanned window when a filter already narrows the result set. Measurements for each option are welcome before we pick one.`,
		status: seedStatusOpen,
		age:    3 * 24 * time.Hour,
		labels: []string{"Bug", "Enhancement"},
		comments: []seedComment{
			{body: "Confirmed. At 50k records the same query takes ~9s.", age: 2*24*time.Hour + 20*time.Hour},
			{body: "FTS5 sounds promising; I will benchmark it against a trigram approach.", age: 2*24*time.Hour + 8*time.Hour},
		},
	},
	{
		title:  "Improve onboarding for first-time users",
		body:   "New users currently land on an empty list with no guidance. A short welcome tour or a set of sample items would help.\n\nIdeas: seed demo issues, add an inline hint on empty states, and link the guide from the header.",
		status: seedStatusOpen,
		age:    2 * 24 * time.Hour,
		labels: []string{"Feature", "Enhancement", "Documentation"},
		comments: []seedComment{
			{body: "Seeding a few demo issues on first launch seems like the cheapest win.", age: 24 * time.Hour},
		},
	},
	{
		title:  "Export issues as CSV",
		body:   "Needed for monthly reporting. Columns: id, title, status, labels, created_at, updated_at.",
		status: seedStatusOpen,
		age:    24*time.Hour + 3*time.Hour,
		labels: []string{"Feature"},
	},
	{
		title:  "Update screenshots in the user manual",
		body:   "The manual still shows the old two-column layout. Retake all screenshots with the current UI.",
		status: seedStatusClosed,
		age:    8 * time.Hour,
		labels: []string{"Documentation"},
		comments: []seedComment{
			{body: "Half of them are done; the list page ones remain.", age: 4 * time.Hour},
			{body: "All screenshots updated and merged.", age: 2 * time.Hour},
		},
	},
}

type seedDComment struct {
	body string
	age  time.Duration
}

type seedDThread struct {
	body     string
	age      time.Duration
	isAnswer bool
	comments []seedDComment
}

type seedDiscussion struct {
	title    string
	body     string
	category string // slug
	age      time.Duration
	threads  []seedDThread
}

var seedCategoryRows = []seedCategory{
	{Name: "Announcements", Slug: "announcements", Description: "Project news and updates.", Format: seedCategoryFormatOpen},
	{Name: "General", Slug: "general", Description: "Anything about this tracker.", Format: seedCategoryFormatOpen},
	{Name: "Ideas", Slug: "ideas", Description: "Share ideas for new features.", Format: seedCategoryFormatOpen},
	{Name: "Q&A", Slug: "qa", Description: "Ask the community — one comment can be marked as the answer.", Format: seedCategoryFormatQA},
}

var seedDiscussionRows = []seedDiscussion{
	{
		title:    "Welcome to the issue tracker",
		body:     "This project now has a **Discussions** tab alongside Issues.\n\nUse issues for trackable work and discussions for open-ended questions, ideas, and announcements.",
		category: "announcements",
		age:      7 * 24 * time.Hour,
	},
	{
		title:    "How do you use labels versus milestones?",
		body:     "We use labels for triage today. How do other teams separate \"what kind of work\" from \"when it ships\" in a tracker this small?",
		category: "general",
		age:      5 * 24 * time.Hour,
		threads: []seedDThread{
			{body: "Labels for *kind*, milestones for *when*. In this app labels already cover the kind side.", age: 4*24*time.Hour + 12*time.Hour},
			{
				body: "Agreed — I would not add milestones until release planning actually hurts.",
				age:  4 * 24 * time.Hour,
				comments: []seedDComment{
					{body: "Seconded. The closed/open split plus labels has been enough so far.", age: 3*24*time.Hour + 18*time.Hour},
				},
			},
		},
	},
	{
		title:    "Keyboard shortcuts for moving between pages",
		body:     "I keep reaching for `j`/`k` to move between rows. Worth adding, or is the tab order already good enough?",
		category: "ideas",
		age:      3 * 24 * time.Hour,
		threads: []seedDThread{
			{body: "The no-JS constraint makes this awkward, but a `<kbd>` friendly tab order would already help.", age: 2*24*time.Hour + 6*time.Hour},
		},
	},
	{
		title:    "Why is my CSV export empty?",
		body:     "I filtered the issue list and hit export, but the file only contains the header row. What am I doing wrong?",
		category: "qa",
		age:      2 * 24 * time.Hour,
		threads: []seedDThread{
			{body: "Does the filter itself return rows? An empty export usually means the filter matched nothing.", age: 2*24*time.Hour - 4*time.Hour},
			{
				body:     "The export honors the `status` filter too — `status=open` drops closed rows. Try `status=all` in the URL before exporting.",
				age:      24 * time.Hour,
				isAnswer: true,
				comments: []seedDComment{
					{body: "That was it — thank you!", age: 20 * time.Hour},
				},
			},
		},
	},
}

// ensureCategories seeds categories inside tx when the table is empty.
