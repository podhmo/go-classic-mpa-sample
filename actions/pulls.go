package actions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log"
	"math/big"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

func nullableText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// PullInput carries validated values for create/update. BaseRef/HeadRef are
// already normalized by the caller; BaseSHA/HeadSHA are the create-time
// resolutions recorded for display.
type PullInput struct {
	BaseRef         string
	HeadRef         string
	BaseSHA         string
	HeadSHA         string
	Title           string
	Body            string
	ExpectedVersion int64
}

// CreatePull inserts an open pull and records its list invalidation hint in
// one transaction. The protective git pin remains outside the transaction,
// matching the legacy contract: a failed pin leaves the row visible and is
// reported as ErrPinFailed so the UI can offer repair.
func CreatePull(ctx context.Context, in PullInput, authorID int64, pin func(prID int64) error) (int64, error) {
	if in.BaseRef == in.HeadRef {
		return 0, ErrSameRef
	}
	pull, err := db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.PullRequest, error) {
		pull := &models.PullRequest{
			BaseRef:  in.BaseRef,
			HeadRef:  in.HeadRef,
			Title:    in.Title,
			Body:     in.Body,
			Status:   models.PullStatusOpen,
			AuthorID: nullableID(authorID),
			BaseSHA:  nullableText(in.BaseSHA),
			HeadSHA:  nullableText(in.HeadSHA),
		}
		if err := model.Create(ctx, pull); err != nil {
			if db.IsUniqueViolation(err) {
				return nil, ErrDuplicatePR
			}
			return nil, err
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindNew, Target: pull.ID}); err != nil {
			return nil, err
		}
		return pull, nil
	})
	if err != nil {
		return 0, err
	}
	if pin != nil {
		if err := pin(pull.ID); err != nil {
			return pull.ID, errors.Join(ErrPinFailed, err)
		}
	}
	return pull.ID, nil
}

// UpdatePull replaces title/body with legacy optimistic-concurrency
// semantics and records the detail invalidation hint atomically.
func UpdatePull(ctx context.Context, id int64, in PullInput) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := model.Query[models.PullRequest]().Where("id", "=", id)
		if in.ExpectedVersion > 0 {
			query = query.Where("version", "=", in.ExpectedVersion)
		}
		affected, err := query.Update(ctx, db.Values{
			"title":      in.Title,
			"body":       in.Body,
			"version":    db.Raw("version + 1"),
			"updated_at": time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			exists, err := model.Query[models.PullRequest]().Where("id", "=", id).Count(ctx)
			if err != nil {
				return err
			}
			if exists == 0 {
				return sql.ErrNoRows
			}
			if in.ExpectedVersion > 0 {
				return ErrVersionConflict
			}
			return sql.ErrNoRows
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindEdit, Target: id})
	})
}

// DeletePull removes a pull row only while no merge reservation is active,
// recording detail/list invalidation hints atomically.
func DeletePull(ctx context.Context, id int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		now := time.Now().UTC()
		affected, err := model.Query[models.PullRequest]().
			Where("id", "=", id).
			WhereGroup(func(q *model.Builder[models.PullRequest]) *model.Builder[models.PullRequest] {
				return q.WhereNull("merge_expires_at").OrWhere("merge_expires_at", "<=", now)
			}).
			Delete(ctx)
		if err != nil {
			return err
		}
		if affected == 0 {
			pull, err := model.Find[models.PullRequest](ctx, id)
			if db.IsNotFound(err) {
				return sql.ErrNoRows
			}
			if err != nil {
				return err
			}
			if pull.MergeExpiresAt != nil && pull.MergeExpiresAt.After(time.Now().UTC()) {
				return ErrMergeInProgress
			}
			return ErrInvalidPRTransition
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindDelete, Target: id}); err != nil {
			return err
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindDelete, Target: id})
	})
}

var ErrPinUnrepairable = errors.New("pull pin is not repairable")

func ClosePull(ctx context.Context, repo gitrepo.PullOperations, pr *models.PullRequest) error {
	headSHA, err := repo.RevParse(ctx, pr.HeadRef)
	if err != nil {
		headSHA = ""
	}
	if headSHA != "" {
		if err := repo.UpdatePin(ctx, pr.ID, headSHA); err != nil {
			return err
		}
	}
	mergeBase, _ := repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef)
	return ClosePullRecord(ctx, pr.ID, headSHA, mergeBase)
}

// ClosePullRecord records a close transition after the caller resolved the final head/merge-base.
func ClosePullRecord(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		now := time.Now().UTC()
		affected, err := model.Query[models.PullRequest]().
			Where("id", "=", id).
			Where("status", "=", models.PullStatusOpen).
			WhereGroup(func(q *model.Builder[models.PullRequest]) *model.Builder[models.PullRequest] {
				return q.WhereNull("merge_expires_at").OrWhere("merge_expires_at", "<=", now)
			}).
			Update(ctx, db.Values{
				"status":         models.PullStatusClosed,
				"head_sha":       nullableText(headSHA),
				"merge_base_sha": nullableText(mergeBaseSHA),
				"updated_at":     now,
				"closed_at":      now,
			})
		if err != nil {
			return err
		}
		if affected == 0 {
			pull, err := model.Find[models.PullRequest](ctx, id)
			if db.IsNotFound(err) {
				return sql.ErrNoRows
			}
			if err != nil {
				return err
			}
			if pull.Status == models.PullStatusOpen && pull.MergeExpiresAt != nil && pull.MergeExpiresAt.After(time.Now().UTC()) {
				return ErrMergeInProgress
			}
			return ErrInvalidPRTransition
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindStatus, Target: id}); err != nil {
			return err
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindStatus, Target: id})
	})
}

// ReopenPull moves closed back to open, preserving the partial unique index's
// duplicate-open-pair contract.
func ReopenPull(ctx context.Context, id int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		affected, err := model.Query[models.PullRequest]().
			Where("id", "=", id).
			Where("status", "=", models.PullStatusClosed).
			Update(ctx, db.Values{
				"status":     models.PullStatusOpen,
				"updated_at": time.Now().UTC(),
				"closed_at":  nil,
			})
		if db.IsUniqueViolation(err) {
			return ErrDuplicatePR
		}
		if err != nil {
			return err
		}
		if affected == 0 {
			if _, err := model.Find[models.PullRequest](ctx, id); db.IsNotFound(err) {
				return sql.ErrNoRows
			} else if err != nil {
				return err
			}
			return ErrInvalidPRTransition
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindStatus, Target: id}); err != nil {
			return err
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindStatus, Target: id})
	})
}

func RepairPullPin(ctx context.Context, repo gitrepo.PullOperations, pr *models.PullRequest) (bool, error) {
	expected := ""
	if !pr.Open() {
		expected = pr.HeadSHAValue()
	}
	needs, current, err := repo.PinRepairState(ctx, pr.ID, expected)
	if err != nil {
		return false, err
	}
	if !needs {
		return false, nil
	}

	target := pr.HeadSHAValue()
	if pr.Open() {
		target, err = repo.RevParse(ctx, pr.HeadRef)
		if err != nil {
			return false, ErrPinUnrepairable
		}
	}
	if target == "" {
		return false, ErrPinUnrepairable
	}
	if err := repo.RepairPin(ctx, pr.ID, target, current); err != nil {
		return false, err
	}
	return true, nil
}

// mergeLease bounds a merge reservation. The git operation uses the shorter
// MergeGitTimeout, so expiry is only crash recovery for a lost owner.
const (
	mergeLease      = 5 * time.Minute
	MergeGitTimeout = 2 * time.Minute
)

// PullMergeInfo records the git-side merge result the caller already
// performed.
type PullMergeInfo struct {
	MergeSHA     string
	MergeMethod  string
	HeadSHA      string
	MergeBaseSHA string
}

func reserveMerge(ctx context.Context, id int64) (int64, error) {
	now := time.Now().UTC()
	tokenN, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return 0, err
	}
	token := tokenN.Int64() + 1
	affected, err := model.Query[models.PullRequest]().
		Where("id", "=", id).
		Where("status", "=", models.PullStatusOpen).
		WhereGroup(func(q *model.Builder[models.PullRequest]) *model.Builder[models.PullRequest] {
			return q.WhereNull("merge_expires_at").OrWhere("merge_expires_at", "<=", now)
		}).
		Update(ctx, db.Values{"merge_token": token, "merge_expires_at": now.Add(mergeLease), "updated_at": db.Raw("updated_at")})
	if err != nil {
		return 0, err
	}
	if affected > 0 {
		return token, nil
	}
	pull, err := model.Find[models.PullRequest](ctx, id)
	if db.IsNotFound(err) {
		return 0, sql.ErrNoRows
	}
	if err != nil {
		return 0, err
	}
	if pull.Status != models.PullStatusOpen {
		return 0, ErrInvalidPRTransition
	}
	return 0, ErrMergeInProgress
}

func releaseMerge(ctx context.Context, id int64, token int64) error {
	_, err := model.Query[models.PullRequest]().
		Where("id", "=", id).
		Where("merge_token", "=", token).
		Update(ctx, db.Values{"merge_token": nil, "merge_expires_at": nil, "updated_at": db.Raw("updated_at")})
	return err
}

func markMergedWithReservation(ctx context.Context, id int64, info PullMergeInfo, token int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		now := time.Now().UTC()
		query := model.Query[models.PullRequest]().Where("id", "=", id).Where("status", "=", models.PullStatusOpen)
		if token > 0 {
			query = query.Where("merge_token", "=", token)
		} else {
			query = query.WhereGroup(func(q *model.Builder[models.PullRequest]) *model.Builder[models.PullRequest] {
				return q.WhereNull("merge_expires_at").OrWhere("merge_expires_at", "<=", now)
			})
		}
		affected, err := query.Update(ctx, db.Values{
			"status":           models.PullStatusMerged,
			"merge_sha":        nullableText(info.MergeSHA),
			"merge_method":     nullableText(info.MergeMethod),
			"head_sha":         nullableText(info.HeadSHA),
			"merge_base_sha":   nullableText(info.MergeBaseSHA),
			"merge_token":      nil,
			"merge_expires_at": nil,
			"updated_at":       now,
			"closed_at":        now,
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			pull, err := model.Find[models.PullRequest](ctx, id)
			if db.IsNotFound(err) {
				return sql.ErrNoRows
			}
			if err != nil {
				return err
			}
			if pull.Status != models.PullStatusOpen {
				return ErrInvalidPRTransition
			}
			if (token > 0 && (pull.MergeToken == nil || *pull.MergeToken != token)) ||
				(token == 0 && pull.MergeExpiresAt != nil && pull.MergeExpiresAt.After(time.Now().UTC())) {
				return ErrMergeInProgress
			}
			return ErrInvalidPRTransition
		}
		if err := RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindStatus, Target: id}); err != nil {
			return err
		}
		return RecordChange(ctx, liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindStatus, Target: id})
	})
}

// ReservePullMerge takes the short-lived merge reservation for a pull.
func ReservePullMerge(ctx context.Context, id int64) (int64, error) {
	return reserveMerge(ctx, id)
}

// ReleasePullMerge releases a reservation owned by token.
func ReleasePullMerge(ctx context.Context, id int64, token int64) error {
	return releaseMerge(ctx, id, token)
}

// MarkPullMergedWithReservation records a merge performed by the caller while
// proving ownership of token.
func MarkPullMergedWithReservation(ctx context.Context, id int64, info PullMergeInfo, token int64) error {
	return markMergedWithReservation(ctx, id, info, token)
}

// MarkMerged records a merge performed by the caller without an active
// reservation token. CLI local mode owns the git merge itself and uses this
// compatibility boundary.
func MarkMerged(ctx context.Context, id int64, info PullMergeInfo) error {
	return markMergedWithReservation(ctx, id, info, 0)
}

func MergePull(ctx context.Context, repo gitrepo.PullOperations, pr *models.PullRequest, method gitrepo.MergeMethod, message string) (*gitrepo.MergeResult, error) {
	token, err := reserveMerge(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	defer func() {
		conn := db.From(ctx)
		releaseCtx, cancel := context.WithTimeout(conn.Context(context.Background()), 5*time.Second)
		defer cancel()
		if err := releaseMerge(releaseCtx, pr.ID, token); err != nil {
			log.Printf("actions: pulls: release merge reservation #%d: %v", pr.ID, err)
		}
	}()

	mergeCtx, stopMerge := context.WithTimeout(ctx, MergeGitTimeout)
	res, err := repo.Merge(mergeCtx, pr.BaseRef, pr.HeadRef, method, message)
	stopMerge()
	if err != nil {
		return nil, err
	}

	if err := repo.UpdatePin(ctx, pr.ID, res.HeadSHA); err != nil {
		log.Printf("actions: pulls: pin #%d on merge: %v", pr.ID, err)
	}
	if err := markMergedWithReservation(ctx, pr.ID, PullMergeInfo{
		MergeSHA:     res.MergeSHA,
		MergeMethod:  string(res.Method),
		HeadSHA:      res.HeadSHA,
		MergeBaseSHA: res.MergeBaseSHA,
	}, token); err != nil {
		return nil, err
	}
	return res, nil
}
