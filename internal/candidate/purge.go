package candidate

import (
	"context"

	"github.com/ovander/tenure-api/internal/db"
	"github.com/ovander/tenure-api/internal/jobs"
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
			by := actorOf(ctx)
			erased := 0
			for _, id := range ids {
				done, err := s.eraseInTx(ctx, id, by, "candidate.purge")
				if err != nil {
					return nil, err
				}
				if done {
					erased++
				}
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
