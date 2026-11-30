package candidate

import (
	"context"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/db"
	"github.com/ovander/tenure-api/internal/jobs"
	"github.com/ovander/tenure-api/internal/period"
)

// PurgeJob is candidates.purge (RENT-BE-001 §5, Q-145): daily at 03:30, per
// owner, it erases the files whose purge day has come, as an erasure at the
// owner's request does (objects first, every version, then documents,
// people, label and rent), recording candidate.purge; each keeps its dated
// trace. A dry run lists them without erasing.
func PurgeJob(s Service) jobs.Job {
	return jobs.Job{
		Name:     "candidates.purge",
		Schedule: "30 3 * * *",
		Period:   jobs.DayKey,
		PerOwner: func(ctx context.Context, o jobs.Owner) (any, error) {
			ids, err := s.Repo.Due(ctx, o.Today.Time())
			if err != nil {
				return nil, err
			}
			if o.DryRun {
				return map[string]any{"due": ids}, nil
			}
			erased, err := s.PurgeInTx(ctx, ids, o.Today, actorOf(ctx))
			if err != nil {
				return nil, err
			}
			return map[string]any{"erased": erased}, nil
		},
	}
}

// actorOf names who erases in a job: the caller who triggered the run, or
// the jobs role.
func actorOf(ctx context.Context) string {
	sc, _ := db.ScopeFrom(ctx)
	if sc.ActorSub != "" {
		return sc.ActorSub
	}
	return "system:" + sc.Role
}

// PurgeInTx erases, inside the caller's transaction, the files ids whose
// purge day has come by today, recording candidate.purge, and returns how
// many it erased. Each file's day is read again under its row lock: the list
// may have gone stale since it was read, when a lease's activation moved a
// day later in between, and such a file is left as it is.
func (s Service) PurgeInTx(ctx context.Context, ids []uuid.UUID, today period.Date, by string) (int, error) {
	erased := 0
	for _, id := range ids {
		f, err := s.Repo.File(ctx, id, true)
		if err != nil {
			return erased, err
		}
		if f.PurgeAfter == nil || today.Before(period.FromTime(*f.PurgeAfter)) {
			continue
		}
		done, err := s.eraseInTx(ctx, id, by, "candidate.purge")
		if err != nil {
			return erased, err
		}
		if done {
			erased++
		}
	}
	return erased, nil
}
