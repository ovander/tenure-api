//go:build integration

package itest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	subLatest  = "9781" // owner of the latest-run-per-job scenario (#421)
	subLatestX = "9782" // another owner, who reads none of its runs
)

// TestJobRunsLatest: GET /jobs/runs?latest=job lists the latest run of each
// job, so that an hourly job does not push a daily one out of the home page's
// last runs (#421). A dry run records nothing and is not the job's latest
// run; another owner reads none of these runs.
func TestJobRunsLatest(t *testing.T) {
	tok, tokX := token(t, subLatest), token(t, subLatestX)
	var owner, other idv
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur Derniers", "address": "8 rue D, Lyon"}}).json(t, &owner)
	call(t, "PUT", "/me", req{tok: tokX, body: map[string]any{"legal_name": "Bailleur Autre", "address": "9 rue E, Lyon"}}).json(t, &other)

	now := time.Now().UTC().Truncate(time.Second)
	insert := func(job, period string, at time.Time, status string, dry bool) {
		superExec(t, `INSERT INTO job_runs (id, job, period, owner_id, dry_run, started_at, finished_at, status, summary)
			VALUES ($1, $2, $3, $4, $5, $6, $6, $7, '{}')`, uuid.Must(uuid.NewV7()), job, period, owner.ID, dry, at, status)
	}
	// Twelve hourly runs, the latest an hour ago; a daily run that failed
	// twenty hours ago; a later dry run of the same daily job.
	for h := 1; h <= 12; h++ {
		insert("itest.latest.hourly", fmt.Sprintf("latest-%02d", h), now.Add(-time.Duration(h)*time.Hour), "succeeded", false)
	}
	insert("itest.latest.daily", "latest-day", now.Add(-20*time.Hour), "failed", false)
	insert("itest.latest.daily", "latest-day-dry", now.Add(-30*time.Minute), "succeeded", true)

	type run struct {
		Job       string    `json:"job"`
		Period    string    `json:"period"`
		Status    string    `json:"status"`
		DryRun    bool      `json:"dry_run"`
		StartedAt time.Time `json:"started_at"`
	}
	mine := func(tok string) []run {
		t.Helper()
		r := call(t, "GET", "/jobs/runs?latest=job&size=100", req{tok: tok})
		if r.Status != 200 {
			t.Fatalf("latest runs: %d %s", r.Status, r.Body)
		}
		var page struct {
			Items []run `json:"items"`
			Total int   `json:"total"`
		}
		r.json(t, &page)
		if page.Total != len(page.Items) {
			t.Errorf("total %d for %d items on one page", page.Total, len(page.Items))
		}
		seen := map[string]bool{}
		var out []run
		for i, x := range page.Items {
			if seen[x.Job] {
				t.Errorf("job %s listed twice", x.Job)
			}
			seen[x.Job] = true
			if i > 0 && x.StartedAt.After(page.Items[i-1].StartedAt) {
				t.Errorf("not latest first at %d: %v after %v", i, x.StartedAt, page.Items[i-1].StartedAt)
			}
			if strings.HasPrefix(x.Job, "itest.latest.") {
				out = append(out, x)
			}
		}
		return out
	}

	got := mine(tok)
	if len(got) != 2 {
		t.Fatalf("latest runs of the scenario's jobs: %+v", got)
	}
	if got[0].Job != "itest.latest.hourly" || got[0].Period != "latest-01" || !got[0].StartedAt.Equal(now.Add(-time.Hour)) {
		t.Errorf("hourly: %+v", got[0])
	}
	if got[1].Job != "itest.latest.daily" || got[1].Period != "latest-day" || got[1].Status != "failed" || got[1].DryRun {
		t.Errorf("daily: %+v, want the failed run, not the later dry run", got[1])
	}
	if x := mine(tokX); len(x) != 0 {
		t.Errorf("another owner reads %+v", x)
	}

	// Only latest=job is understood; the plain list is unchanged.
	if r := call(t, "GET", "/jobs/runs?latest=owner", req{tok: tok}); r.Status != 400 {
		t.Errorf("latest=owner: %d %s", r.Status, r.Body)
	}
	r := call(t, "GET", "/jobs/runs?size=100", req{tok: tok})
	var page struct {
		Items []run `json:"items"`
	}
	r.json(t, &page)
	n := 0
	for _, x := range page.Items {
		if strings.HasPrefix(x.Job, "itest.latest.") {
			n++
		}
	}
	if n != 14 {
		t.Errorf("plain list: %d runs of the scenario, want 14", n)
	}
}
