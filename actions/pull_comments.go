package actions

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/pullgit"
)

var ErrAnchorPath = errors.New("pull comment anchor path is outside the diff")

func BuildPRComment(ctx context.Context, repo services.PullRepo, pr *store.PullRequest, body, path, line, side string) (store.PRCommentInput, error) {
	in := store.PRCommentInput{Body: strings.TrimSpace(body)}
	if path == "" {
		return in, nil
	}

	lineNo, _ := strconv.Atoi(line)
	if err := gitrepo.ValidatePath(path); err != nil || lineNo < 1 ||
		(side != "" && side != "right" && side != "left") {
		return in, store.ErrInvalidAnchor
	}
	if side == "" {
		side = "right"
	}
	from, to := pullgit.FilesRange(ctx, repo, pr)
	changes, err := repo.ChangedFiles(ctx, from, to)
	inDiff := false
	if err == nil {
		for _, change := range changes {
			if change.NewPath == path || change.OldPath == path {
				inDiff = true
				break
			}
		}
	}
	if err != nil || !inDiff {
		return in, ErrAnchorPath
	}

	in.Path, in.Line, in.Side = path, lineNo, side
	anchorSHA := pr.HeadSHA
	if pr.Open() {
		if sha, err := repo.RevParse(ctx, pr.HeadRef); err == nil {
			anchorSHA = sha
		}
	}
	in.AnchorSHA = anchorSHA
	snippetSHA := anchorSHA
	if side == "left" {
		snippetSHA = pr.MergeBaseSHA
		if pr.Open() {
			if mb, err := repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef); err == nil {
				snippetSHA = mb
			}
		}
	}
	if snippetSHA != "" {
		if snippet, _, err := repo.Snippet(ctx, snippetSHA, path, lineNo, 2); err == nil {
			in.DiffSnippet = snippet
		}
	}
	return in, nil
}
