package candidate

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/audit"
	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/lease"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/portfolio"
	"github.com/ovander/tenure-api/internal/problem"
)

// Decisions on a file.
const (
	DecisionReject = "reject"
	DecisionChoose = "choose"
)

// TypeNoApplicant refuses to choose a file without an applicant: nobody
// would be the lease's tenant.
const TypeNoApplicant = "candidate/no-applicant"

func init() {
	problem.Register(map[string]problem.Message{
		TypeNoApplicant: problem.M(422, "Ce dossier n’a aucun candidat locataire : il ne peut pas être retenu.",
			"This file has no applicant and cannot be chosen."),
	})
}

// PurgeAfter is the day a file's personal data is purged: months after on,
// clamped to the month's last day (Q-145: candidate.retention_months after
// the decision, or after the chosen lease's activation). It is pure.
func PurgeAfter(on period.Date, months int) period.Date { return on.AddMonthsClamped(months) }

// LaterOf is the later of two purge days: a purge day only ever moves later
// once set, so the documents of a chosen candidate are kept until
// retention_months after the lease's activation, never cut short.
func LaterOf(a, b period.Date) period.Date {
	if a.Before(b) {
		return b
	}
	return a
}

// LeaseTerms are the terms of the draft lease a chosen file creates that
// neither the listing nor the file holds. Rent, provision, deposit, kind
// and start default to the listing's (or, without a listing, to the file's
// rent and charges) and may be given to override them.
type LeaseTerms struct {
	Kind           *lease.Kind  `json:"kind" enums:"unfurnished,furnished,mobility,box"`
	StartOn        *period.Date `json:"start_on" swaggertype:"string" format:"date"`
	TermMonths     int          `json:"term_months"`
	DueDay         int          `json:"due_day"`
	IRLRefQuarter  string       `json:"irl_ref_quarter" example:"2025-Q2"`
	IRLRefValue    int64        `json:"irl_ref_value" example:"14668"`
	RevisionMonth  int          `json:"revision_month"`
	RentCents      *int64       `json:"rent_cents"`
	ProvisionCents *int64       `json:"provision_cents"`
	DepositCents   *int64       `json:"deposit_cents"`
}

// DecisionInput is the owner's decision on an open file: reject, or choose
// with the terms of the draft lease.
type DecisionInput struct {
	Decision string      `json:"decision" enums:"reject,choose"`
	Lease    *LeaseTerms `json:"lease"`
}

// DecisionView is a decided file and, when chosen, the draft lease and the
// asset's other files rejected with it.
type DecisionView struct {
	Candidate View        `json:"candidate"`
	LeaseID   *uuid.UUID  `json:"lease_id,omitempty"`
	Rejected  []uuid.UUID `json:"rejected"`
}

// Decide records the owner's decision on an open file (Q-145). Reject dates
// it and sets its purge day, candidate.retention_months later. Choose also
// rejects the asset's other open files, creates the applicants as tenants
// and a draft lease of the asset with them, prefilled from the listing (or
// the file's rent), and links the file to it; it gets no purge day while
// the lease is a draft, and candidate.retention_months after the lease's
// activation. The guarantors stay on
// the file: a surety needs an address a file does not hold, so the owner
// adds it on the lease.
func (s Service) Decide(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID, in DecisionInput) (DecisionView, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return DecisionView{}, err
	}
	var f invariant.Fields
	switch in.Decision {
	case DecisionReject:
		if in.Lease != nil {
			f.Add("lease", "Un refus ne crée pas de bail.")
		}
	case DecisionChoose:
		if in.Lease == nil {
			f.Add("lease", "Indiquez les termes du bail à créer.")
		}
	default:
		f.Add("decision", "Décision attendue : reject ou choose.")
	}
	if len(f) > 0 {
		return DecisionView{}, f
	}
	out := DecisionView{Rejected: []uuid.UUID{}}
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		// The asset's decisions go one at a time, before any file is locked:
		// a choice locks its file then the asset's other open files, and two
		// at once would otherwise lock them in opposite orders.
		cur, err := s.Repo.File(ctx, id, false)
		if err != nil {
			return err
		}
		if err := s.Repo.LockDecisions(ctx, cur.AssetID); err != nil {
			return err
		}
		file, err := s.openFile(ctx, id)
		if err != nil {
			return err
		}
		ps, err := s.Params.Load(ctx)
		if err != nil {
			return err
		}
		today := s.today()
		months, err := ps.Int64(params.KeyCandidateRetention, today)
		if err != nil {
			return err
		}
		purge := PurgeAfter(today, int(months)).Time()
		decided := today.Time()
		now := s.now()
		if in.Decision == DecisionReject {
			if err := s.reject(ctx, file, decided, purge, now, p.Sub); err != nil {
				return err
			}
			out.Candidate, err = s.file(ctx, id)
			return err
		}
		leaseID, err := s.choose(ctx, sc.OwnerID, p.Sub, file, *in.Lease)
		if err != nil {
			return err
		}
		others, err := s.Repo.OpenFiles(ctx, file.AssetID, file.ID)
		if err != nil {
			return err
		}
		for _, o := range others {
			if err := s.reject(ctx, o, decided, purge, now, p.Sub); err != nil {
				return err
			}
			out.Rejected = append(out.Rejected, o.ID)
		}
		before := file
		// A chosen file has no purge day until its lease is activated: it
		// is kept while the lease is a draft (owner, 2026-11-30), and gets
		// candidate.retention_months after the activation (LeaseActivated).
		file.State, file.DecidedOn, file.LeaseID, file.PurgeAfter = StateChosen, &decided, &leaseID, nil
		file.UpdatedAt, file.UpdatedBy = now, p.Sub
		if err := s.Repo.Decide(ctx, file); err != nil {
			return err
		}
		file.Version++ // Decide bumped the stored version.
		out.LeaseID = &leaseID
		if out.Candidate, err = s.file(ctx, id); err != nil {
			return err
		}
		after := trace(file)
		after["lease_id"], after["decided_on"], after["rejected"] = leaseID, today, out.Rejected
		return audit.Record(ctx, "candidate.choose", audit.Entity{Type: "candidate", ID: id.String()}, trace(before), after)
	})
	return out, err
}

func (s Service) reject(ctx context.Context, file fileRow, decided, purge, now time.Time, by string) error {
	before := file
	file.State, file.DecidedOn, file.PurgeAfter, file.UpdatedAt, file.UpdatedBy = StateRejected, &decided, &purge, now, by
	if err := s.Repo.Decide(ctx, file); err != nil {
		return err
	}
	file.Version++ // Decide bumped the stored version.
	after := trace(file)
	after["decided_on"], after["purge_after"] = period.FromTime(decided), period.FromTime(purge)
	return audit.Record(ctx, "candidate.reject", audit.Entity{Type: "candidate", ID: file.ID.String()}, trace(before), after)
}

// choose creates the file's applicants as tenants and the draft lease of
// its asset, and returns the lease.
func (s Service) choose(ctx context.Context, owner uuid.UUID, by string, file fileRow, t LeaseTerms) (uuid.UUID, error) {
	people, err := s.Repo.People(ctx, []uuid.UUID{file.ID})
	if err != nil {
		return uuid.Nil, err
	}
	in := lease.Input{Kind: lease.KindUnfurnished, AssetIDs: []uuid.UUID{file.AssetID}, TermMonths: t.TermMonths, DueDay: t.DueDay,
		IRLRefQuarter: t.IRLRefQuarter, IRLRefValue: t.IRLRefValue, RevisionMonth: t.RevisionMonth}
	if file.ListingID != nil {
		l, ok, err := s.Repo.Listing(ctx, *file.ListingID)
		if err != nil {
			return uuid.Nil, err
		}
		if ok {
			in.RentCents, in.ProvisionCents, in.DepositCents = l.RentCents, l.ChargesCents, l.DepositCents
			if l.Furnished {
				in.Kind = lease.KindFurnished
			}
			if l.AvailableOn != nil {
				in.StartOn = period.FromTime(*l.AvailableOn)
			}
		}
	} else {
		if file.RentCents != nil {
			in.RentCents = *file.RentCents
		}
		if file.ChargesCents != nil {
			in.ProvisionCents = *file.ChargesCents
		}
	}
	if t.Kind != nil {
		in.Kind = *t.Kind
	}
	if t.StartOn != nil {
		in.StartOn = *t.StartOn
	}
	if t.RentCents != nil {
		in.RentCents = *t.RentCents
	}
	if t.ProvisionCents != nil {
		in.ProvisionCents = *t.ProvisionCents
	}
	if t.DepositCents != nil {
		in.DepositCents = *t.DepositCents
	}
	for _, p := range people {
		if p.Role != RoleApplicant {
			continue
		}
		name := strings.TrimSpace(p.FirstName + " " + p.LastName)
		tv, err := s.Portfolio.CreateTenantInTx(ctx, owner, by, portfolio.TenantInput{Names: []string{name}, Email: p.Email, Phone: p.Phone})
		if err != nil {
			return uuid.Nil, err
		}
		in.Tenants = append(in.Tenants, lease.TenantLink{TenantID: tv.ID})
	}
	if len(in.Tenants) == 0 {
		return uuid.Nil, invariant.New(TypeNoApplicant, file.ID.String())
	}
	v, err := s.Lease.CreateInTx(ctx, owner, by, in)
	if err != nil {
		return uuid.Nil, err
	}
	return v.ID, nil
}

// LeaseActivated sets the purge day of the file chosen into a lease being
// activated to candidate.retention_months after the activation, or keeps a
// later one (lease.ActivationHook, Q-145). It runs in the activation's
// transaction.
func (s Service) LeaseActivated(ctx context.Context, leaseID uuid.UUID, on period.Date, by string) error {
	files, err := s.Repo.ChosenFor(ctx, leaseID)
	if err != nil || len(files) == 0 {
		return err
	}
	ps, err := s.Params.Load(ctx)
	if err != nil {
		return err
	}
	months, err := ps.Int64(params.KeyCandidateRetention, on)
	if err != nil {
		return err
	}
	for _, f := range files {
		next := PurgeAfter(on, int(months))
		if f.PurgeAfter != nil {
			next = LaterOf(period.FromTime(*f.PurgeAfter), next)
		}
		if f.PurgeAfter != nil && period.FromTime(*f.PurgeAfter) == next {
			continue
		}
		if err := s.Repo.SetPurgeAfter(ctx, f.ID, next.Time(), s.now(), by); err != nil {
			return err
		}
		if err := audit.Record(ctx, "candidate.purge.schedule", audit.Entity{Type: "candidate", ID: f.ID.String()},
			map[string]any{"purge_after": dateOf(f.PurgeAfter)},
			map[string]any{"purge_after": next, "lease_id": leaseID, "activated_on": on}); err != nil {
			return err
		}
	}
	return nil
}
