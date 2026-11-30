//go:build integration

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/candidate"
	"github.com/ovander/tenure-api/internal/db"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
)

const (
	subDecide  = "9907" // owner of the candidate decision scenario (RENT-SPEC-023 slice 2c, Q-145)
	subDecideX = "9908" // another owner, who decides nothing of it
)

// TestCandidateDecision covers the decision on candidate files and their
// purge (RENT-SPEC-023 slice 2c, Q-145): a file without applicant cannot be
// chosen and changes nothing; rejecting dates the file and sets its purge
// day candidate.retention_months later; choosing rejects the asset's other
// open files and creates the applicants as tenants of a draft lease
// prefilled from the listing; activating that lease moves the chosen file's
// purge day later; candidates.purge erases a file whose day has come,
// objects first, and keeps its dated trace.
func TestCandidateDecision(t *testing.T) {
	tok, tokX := token(t, subDecide), token(t, subDecideX)
	var owner, asset idv
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur Décision", "address": "5 rue D, Lyon"}}).json(t, &owner)
	call(t, "PUT", "/me", req{tok: tokX, body: map[string]any{"legal_name": "Bailleur Z", "address": "1 rue Z"}})
	call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "5 rue D, Lyon",
		"surface_hundredths_m2": 4500, "main_rooms": 2}}).json(t, &asset)
	listing, an := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	superExec(t, `INSERT INTO documents (id, owner_id, class, object_key, sha256, size_bytes, created_at, created_by)
		VALUES ($1, $2, 'other', 'itest-an-decision', repeat('a', 64), 1, now(), 'itest')`, an, owner.ID)
	superExec(t, `INSERT INTO listings (id, owner_id, asset_id, state, rent_cents, charges_cents, deposit_cents, furnished, available_on,
		document_id, number, issued_at, created_at, created_by, updated_at, updated_by)
		VALUES ($1, $2, $3, 'issued', 80000, 7000, 80000, false, '2025-05-01', $4, 'AN-itest-d', now(), now(), 'itest', now(), 'itest')`,
		listing, owner.ID, asset.ID, an)

	path := "/assets/" + asset.ID + "/candidates"
	open := func(label string, people ...map[string]any) candidateView {
		t.Helper()
		var v candidateView
		call(t, "POST", path, req{tok: tok, body: map[string]any{"label": label, "listing_id": listing}}).json(t, &v)
		for _, p := range people {
			if r := call(t, "POST", "/candidates/"+v.ID+"/people", req{tok: tok, body: p}); r.Status != 201 {
				t.Fatalf("person: %d %s", r.Status, r.Body)
			}
		}
		id := v.ID
		v = candidateView{}
		call(t, "GET", "/candidates/"+id, req{tok: tok}).json(t, &v)
		return v
	}
	chosen := open("Retenu", map[string]any{"role": "applicant", "first_name": "Test", "last_name": "Retenu",
		"email": "retenu@example.invalid", "monthly_income_cents": 250000},
		map[string]any{"role": "guarantor", "last_name": "Garant"})
	other := open("Autre", map[string]any{"role": "applicant", "last_name": "Autre"})
	refused := open("Refusé", map[string]any{"role": "applicant", "last_name": "Refusé"})
	if r := postCandidateDocument(t, tok, refused.People[0].ID, "identity", "id.pdf", []byte("%PDF-1.4\n%%EOF\n")); r.Status != 201 {
		t.Fatalf("document: %d %s", r.Status, r.Body)
	}
	terms := map[string]any{"term_months": 36, "due_day": 5, "irl_ref_quarter": "2025-Q4", "irl_ref_value": 14610, "revision_month": 5}
	// The purge day the database computes: the decision plus the parameter's
	// months, as the service does.
	purgeDue := `SELECT count(*) FROM candidates WHERE id = $1 AND purge_after = (decided_on + ((SELECT value::text::int FROM legal_params
		WHERE key = 'candidate.retention_months' ORDER BY effective_from DESC LIMIT 1) * interval '1 month'))::date`

	t.Run("a file without applicant cannot be chosen, and nothing changes", func(t *testing.T) {
		guarantorOnly := open("Garant seul", map[string]any{"role": "guarantor", "last_name": "Seul"})
		leases := superCount(t, `SELECT count(*) FROM leases WHERE owner_id = $1`, owner.ID)
		r := call(t, "POST", "/candidates/"+guarantorOnly.ID+"/decision", req{tok: tok, body: map[string]any{"decision": "choose", "lease": terms}})
		if r.problemType(t) != "candidate/no-applicant" {
			t.Fatalf("choose without applicant: %d %s", r.Status, r.Body)
		}
		if superCount(t, `SELECT count(*) FROM leases WHERE owner_id = $1`, owner.ID) != leases ||
			superCount(t, `SELECT count(*) FROM candidates WHERE asset_id = $1 AND state <> 'open'`, asset.ID) != 0 {
			t.Error("a refused choice left a lease or a decision behind")
		}
		// Erased so that it is not rejected with the others below.
		call(t, "DELETE", "/candidates/"+guarantorOnly.ID, req{tok: tok})
	})

	t.Run("reject dates the file and sets its purge day", func(t *testing.T) {
		if r := call(t, "POST", "/candidates/"+refused.ID+"/decision", req{tok: tok, body: map[string]any{"decision": "choose"}}); r.Status != 422 {
			t.Errorf("choose without terms: %d", r.Status)
		}
		if r := call(t, "POST", "/candidates/"+refused.ID+"/decision", req{tok: tokX, body: map[string]any{"decision": "reject"}}); r.Status != 404 {
			t.Errorf("another owner decides: %d", r.Status)
		}
		var d struct {
			Candidate candidateView `json:"candidate"`
		}
		audited(t, seen, "POST /candidates/{id}/decision", 200, func() resp {
			return call(t, "POST", "/candidates/"+refused.ID+"/decision", req{tok: tok, body: map[string]any{"decision": "reject"}})
		}).json(t, &d)
		if d.Candidate.State != "rejected" || superCount(t, purgeDue, refused.ID) != 1 {
			t.Errorf("rejected: %+v", d.Candidate)
		}
		// The event's after-state is the version stored (Graphify on #333,
		// decision.go:174).
		if superCount(t, `SELECT count(*) FROM audit_events e JOIN candidates c ON c.id::text = e.entity_id
			WHERE e.action = 'candidate.reject' AND c.id = $1 AND (e.after->>'version')::int = c.version`, refused.ID) != 1 {
			t.Error("the reject event does not hold the version stored")
		}
		if r := call(t, "POST", "/candidates/"+refused.ID+"/decision", req{tok: tok, body: map[string]any{"decision": "reject"}}); r.problemType(t) != "candidate/not-open" {
			t.Errorf("decided twice: %d %s", r.Status, r.Body)
		}
	})

	var leaseID string
	t.Run("choose rejects the others and drafts the lease from the listing", func(t *testing.T) {
		var d struct {
			Candidate candidateView `json:"candidate"`
			LeaseID   string        `json:"lease_id"`
			Rejected  []string      `json:"rejected"`
		}
		audited(t, seen, "POST /candidates/{id}/decision", 200, func() resp {
			return call(t, "POST", "/candidates/"+chosen.ID+"/decision", req{tok: tok, body: map[string]any{"decision": "choose", "lease": terms}})
		}).json(t, &d)
		leaseID = d.LeaseID
		if d.Candidate.State != "chosen" || leaseID == "" || len(d.Rejected) != 1 || d.Rejected[0] != other.ID {
			t.Fatalf("decision: %+v", d)
		}
		if superCount(t, purgeDue, other.ID) != 1 {
			t.Error("the rejected file's purge day is not set")
		}
		for _, c := range []struct{ action, id string }{{"candidate.choose", chosen.ID}, {"candidate.reject", other.ID}} {
			if superCount(t, `SELECT count(*) FROM audit_events e JOIN candidates c ON c.id::text = e.entity_id
				WHERE e.action = $1 AND c.id = $2 AND (e.after->>'version')::int = c.version`, c.action, c.id) != 1 {
				t.Errorf("the %s event does not hold the version stored", c.action)
			}
		}
		var l struct {
			State          string   `json:"state"`
			Kind           string   `json:"kind"`
			AssetIDs       []string `json:"asset_ids"`
			StartOn        string   `json:"start_on"`
			RentCents      int64    `json:"rent_cents"`
			ProvisionCents int64    `json:"provision_cents"`
			DepositCents   int64    `json:"deposit_cents"`
			Tenants        []struct {
				TenantID string `json:"tenant_id"`
			} `json:"tenants"`
		}
		call(t, "GET", "/leases/"+leaseID, req{tok: tok}).json(t, &l)
		if l.State != "draft" || l.Kind != "unfurnished" || len(l.AssetIDs) != 1 || l.AssetIDs[0] != asset.ID || l.StartOn != "2025-05-01" ||
			l.RentCents != 80000 || l.ProvisionCents != 7000 || l.DepositCents != 80000 || len(l.Tenants) != 1 {
			t.Fatalf("draft lease: %+v", l)
		}
		var ten struct {
			Names []string `json:"names"`
			Email string   `json:"email"`
		}
		call(t, "GET", "/tenants/"+l.Tenants[0].TenantID, req{tok: tok}).json(t, &ten)
		if len(ten.Names) != 1 || ten.Names[0] != "Test Retenu" || ten.Email != "retenu@example.invalid" {
			t.Errorf("tenant: %+v", ten)
		}
		if n := superCount(t, `SELECT count(*) FROM guarantees WHERE lease_id = $1`, leaseID); n != 0 {
			t.Errorf("%d guarantees created from the file's guarantor", n)
		}
		var raw string
		if err := env.super.QueryRow(`SELECT coalesce(string_agg(coalesce(before::text, '') || coalesce(after::text, ''), ' '), '')
			FROM audit_events WHERE owner_id = $1 AND action IN ('candidate.choose', 'candidate.reject')`, owner.ID).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"Retenu", "Autre", "Garant", "example.invalid"} {
			if strings.Contains(raw, s) {
				t.Errorf("a decision event holds %q", s)
			}
		}
	})

	t.Run("a chosen file is kept while its lease is a draft", func(t *testing.T) {
		// Decided long ago, its lease still a draft: the owner's decision of
		// 2026-11-30 keeps it until its lease's activation (Graphify on #333,
		// decision.go:161). Whatever purge day the choice gave it moves back
		// with the decision.
		superExec(t, `UPDATE candidates SET decided_on = decided_on - 400, purge_after = purge_after - 400 WHERE id = $1`, chosen.ID)
		// The job's own path (its due list, then PurgeInTx) in the jobs
		// scope; the day's run itself is triggered below.
		svc := candidate.Service{DB: env.apiDB, Params: params.Repository{}, Store: env.store, Now: time.Now,
			NewID: func() uuid.UUID { return uuid.Must(uuid.NewV7()) }}
		if err := env.jobsDB.InScope(context.Background(), db.Scope{OwnerID: uuid.MustParse(owner.ID), Role: "job"}, func(ctx context.Context) error {
			ids, err := svc.Repo.Due(ctx, time.Now())
			if err != nil {
				return err
			}
			_, err = svc.PurgeInTx(ctx, ids, period.FromTime(time.Now()), "system:job")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if superCount(t, `SELECT count(*) FROM candidates WHERE id = $1 AND purged_at IS NULL AND purge_after IS NULL`, chosen.ID) != 1 {
			t.Error("a chosen file whose lease is a draft was given a purge day or erased")
		}
	})

	t.Run("activating the chosen lease sets the purge day", func(t *testing.T) {
		readyToActivate(t, tok, leaseID)
		if r := call(t, "POST", "/leases/"+leaseID+"/transitions", req{tok: tok, body: map[string]any{"action": "activate"}}); r.Status != 200 {
			t.Fatalf("activate: %d %s", r.Status, r.Body)
		}
		later := `SELECT count(*) FROM candidates WHERE id = $1 AND purge_after = (current_date + ((SELECT value::text::int FROM legal_params
			WHERE key = 'candidate.retention_months' ORDER BY effective_from DESC LIMIT 1) * interval '1 month'))::date`
		if superCount(t, later, chosen.ID) != 1 {
			t.Error("the chosen file's purge day did not move to the activation plus the retention")
		}
		if superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'candidate.purge.schedule'`, owner.ID) != 1 {
			t.Error("no candidate.purge.schedule event")
		}
	})

	t.Run("a purge list gone stale erases no file whose day was moved", func(t *testing.T) {
		// The chosen file was due when the job listed it, then its lease's
		// activation moved its day later before the job reached it
		// (Graphify on #333, purge.go:29): the job must erase nothing.
		svc := candidate.Service{DB: env.apiDB, Params: params.Repository{}, Store: env.store, Now: time.Now,
			NewID: func() uuid.UUID { return uuid.Must(uuid.NewV7()) }}
		var erased int
		err := env.jobsDB.InScope(context.Background(), db.Scope{OwnerID: uuid.MustParse(owner.ID), Role: "job"}, func(ctx context.Context) error {
			var err error
			erased, err = svc.PurgeInTx(ctx, []uuid.UUID{uuid.MustParse(chosen.ID)}, period.FromTime(time.Now()), "system:job")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if erased != 0 || superCount(t, `SELECT count(*) FROM candidates WHERE id = $1 AND purged_at IS NULL AND label <> ''`, chosen.ID) != 1 {
			t.Errorf("a file not due was erased (%d)", erased)
		}
	})

	t.Run("candidates.purge erases a file whose day has come, objects first", func(t *testing.T) {
		prefix := owner.ID + "/candidates/" + refused.ID + "/"
		if n := objectVersions(t, prefix); n != 1 {
			t.Fatalf("%d objects before the purge", n)
		}
		superExec(t, `UPDATE candidates SET purge_after = current_date - 1 WHERE id = $1`, refused.ID)
		if status, body := runJob(t, tok, "candidates.purge", map[string]any{}); status != "succeeded" {
			t.Fatalf("purge: %s %s", status, body)
		}
		if n := objectVersions(t, prefix); n != 0 {
			t.Errorf("%d versions left after the purge", n)
		}
		var v candidateView
		call(t, "GET", "/candidates/"+refused.ID, req{tok: tok}).json(t, &v)
		if v.State != "rejected" || v.Label != "" || v.PurgedAt == nil || len(v.People) != 0 {
			t.Errorf("trace: %+v", v)
		}
		// The others' day has not come: untouched.
		for _, id := range []string{chosen.ID, other.ID} {
			if superCount(t, `SELECT count(*) FROM candidates WHERE id = $1 AND purged_at IS NULL AND label <> ''`, id) != 1 {
				t.Errorf("%s purged before its day", id)
			}
		}
		if superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'candidate.purge'`, owner.ID) != 1 {
			t.Error("no candidate.purge event")
		}
	})

	t.Run("two decisions on one asset at once never deadlock", func(t *testing.T) {
		// Another decision on the asset's second file holds what Decide takes
		// (the asset's decision lock, then its own file) and, as OpenFiles
		// does, reaches the first file, while the API chooses the first file
		// (Graphify on #333, decision.go:115). Locked in no common order, the
		// two would deadlock and one decision fail with a 500.
		var a2 idv
		call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "7 rue D, Lyon"}}).json(t, &a2)
		mk := func(label string) string {
			var v candidateView
			call(t, "POST", "/assets/"+a2.ID+"/candidates", req{tok: tok, body: map[string]any{"label": label, "rent_cents": 60000}}).json(t, &v)
			call(t, "POST", "/candidates/"+v.ID+"/people", req{tok: tok, body: map[string]any{"role": "applicant", "last_name": label}})
			return v.ID
		}
		first, second := mk("Premier"), mk("Second")
		tx, err := env.super.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "candidate-decision:"+a2.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`SELECT 1 FROM candidates WHERE id = $1 FOR UPDATE`, second); err != nil {
			t.Fatal(err)
		}
		done := make(chan resp, 1)
		go func() {
			lt := map[string]any{"start_on": "2025-05-01"}
			for k, v := range terms {
				lt[k] = v
			}
			done <- call(t, "POST", "/candidates/"+first+"/decision", req{tok: tok, body: map[string]any{"decision": "choose", "lease": lt}})
		}()
		time.Sleep(300 * time.Millisecond)
		_, errOther := tx.Exec(`SELECT 1 FROM candidates WHERE id = $1 FOR UPDATE`, first)
		_ = tx.Rollback()
		r := <-done
		if errOther != nil || r.Status != 200 {
			t.Fatalf("concurrent decisions: the other failed with %v, the API answered %d %s", errOther, r.Status, r.Body)
		}
	})
}
