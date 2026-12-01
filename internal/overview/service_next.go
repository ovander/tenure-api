package overview

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/calendar"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/lease"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/portfolio"
)

// nextHorizonDays bounds the calendar read for a hub's next date: a product
// limit, the calendar's own range (not a legal delay).
const nextHorizonDays = 1100

func blockersOf(bs []lease.Blocker) []BlockerOf {
	out := make([]BlockerOf, 0, len(bs))
	for _, b := range bs {
		out = append(out, BlockerOf{Type: b.Type, AssetID: b.AssetID, Ref: b.Diagnostic})
	}
	return out
}

// diagnosticBlockers are the diagnostic blockers of the given assets today,
// the lease rules' (missing, expired, DPE class). Each asset is checked as
// a lease of it would be: a box with the dwelling it is attached to only when
// a lease in preparation or in force holds both, as the dwelling's ERP then
// covers it (#360); otherwise alone, needing its own.
func (s Service) diagnosticBlockers(ctx context.Context, ids []uuid.UUID, today period.Date) ([]BlockerOf, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ps, err := s.Params.Load(ctx)
	if err != nil {
		return nil, err
	}
	as, err := s.Portfolio.AssetsInTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	letWith, err := s.letWithParent(ctx, as)
	if err != nil {
		return nil, err
	}
	all := append([]uuid.UUID{}, ids...)
	for _, p := range letWith {
		if !slices.Contains(all, p) {
			all = append(all, p)
		}
	}
	parents := map[uuid.UUID]portfolio.AssetView{}
	if len(all) > len(ids) {
		extra, err := s.Portfolio.AssetsInTx(ctx, all[len(ids):])
		if err != nil {
			return nil, err
		}
		for _, p := range extra {
			parents[p.ID] = p
		}
	}
	for _, a := range as {
		parents[a.ID] = a
	}
	ds, err := s.Portfolio.DiagnosticsInTx(ctx, all)
	if err != nil {
		return nil, err
	}
	var out []BlockerOf
	for _, a := range as {
		set := []portfolio.AssetView{a}
		if p, ok := letWith[a.ID]; ok {
			if pv, ok := parents[p]; ok {
				set = append(set, pv)
			}
		}
		errs, err := lease.CheckDiagnostics(set, ds, today, ps)
		if err != nil {
			return nil, err
		}
		for _, e := range errs {
			if e.Subject.AssetID == a.ID.String() {
				out = append(out, BlockerOf{Type: e.Type, AssetID: e.Subject.AssetID, Ref: e.Subject.Diagnostic})
			}
		}
	}
	return out, nil
}

// letWithParent maps each box among assets to the dwelling it is attached
// to, when a draft, active or noticed lease holds both.
func (s Service) letWithParent(ctx context.Context, assets []portfolio.AssetView) (map[uuid.UUID]uuid.UUID, error) {
	out := map[uuid.UUID]uuid.UUID{}
	boxes := false
	for _, a := range assets {
		boxes = boxes || a.ParentAssetID != nil
	}
	if !boxes {
		return out, nil
	}
	byLease, err := s.Repo.LeaseAssetIDs(ctx)
	if err != nil {
		return nil, err
	}
	ls, err := s.Repo.Leases(ctx, "draft", "active", "notice")
	if err != nil {
		return nil, err
	}
	for _, a := range assets {
		if a.ParentAssetID == nil {
			continue
		}
		for _, l := range ls {
			if in := byLease[l.ID]; containsID(in, a.ID) && containsID(in, *a.ParentAssetID) {
				out[a.ID] = *a.ParentAssetID
				break
			}
		}
	}
	return out, nil
}

// Setup returns the getting-started checklist of the active scope, for its
// owner only (a manager of an SCI counts as its owner); 403 for a co-owner
// or an accountant (RENT-FE-001 §4c, Q-140).
func (s Service) Setup(ctx context.Context, p *auth.Principal, requestID string) (SetupView, error) {
	if p.Active == nil || p.Active.Role != auth.RoleOwner {
		return SetupView{}, invariant.ErrForbidden
	}
	today := period.FromTime(s.Now().In(paris()))
	owner := p.Active.OwnerID
	sc := p.DBScope(requestID)
	var f SetupFacts
	err := s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		c, err := s.Repo.Setup(ctx, owner)
		if err != nil {
			return err
		}
		f.ProfileComplete = strings.TrimSpace(c.LegalName) != "" && strings.TrimSpace(c.Address) != ""
		f.Leases, f.Activated, f.RentCall, f.Bank = c.Leases, c.Activated > 0, c.RentCalls > 0, c.BankAccounts > 0
		assets, err := s.Portfolio.AllAssetsInTx(ctx)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(assets))
		for _, a := range assets {
			ids = append(ids, a.ID)
			f.Assets = append(f.Assets, a.ID.String())
		}
		if f.MissingDiagnostics, err = s.diagnosticBlockers(ctx, ids, today); err != nil {
			return err
		}
		main, err := s.Repo.LeaseAssets(ctx)
		if err != nil {
			return err
		}
		drafts, err := s.Repo.Leases(ctx, "draft")
		if err != nil {
			return err
		}
		for _, d := range drafts {
			b, err := s.Lease.BlockersInTx(ctx, sc, d.ID)
			if err != nil {
				return err
			}
			f.Drafts = append(f.Drafts, Draft{ID: d.ID.String(), AssetID: str(main[d.ID]), Generation: blockersOf(b.Generation), Activation: blockersOf(b.Activation)})
		}
		if p.Active.IsSCI() {
			f.SCI = true
			if f.Associates, _, err = s.SCI.RegisterCompleteInTx(ctx, owner, today); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return SetupView{}, err
	}
	return Setup(f), nil
}

// NextFor returns the next steps on one lease (leaseID) or one asset
// (assetID), for every role of the scope; an id outside the scope is
// invariant.ErrNotFound (RENT-FE-001 §4c, Q-140).
func (s Service) NextFor(ctx context.Context, p *auth.Principal, requestID string, leaseID, assetID *uuid.UUID) (NextView, error) {
	if p.Active == nil {
		return NextView{}, invariant.ErrForbidden
	}
	now := s.Now()
	today := period.FromTime(now.In(paris()))
	owner := p.Active.OwnerID
	sc := p.DBScope(requestID)
	var v NextView
	err := s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		nf := NextFacts{Today: today}
		mf := Facts{Period: today.Period(), Today: today, Now: now}
		if err := s.facts(ctx, sc, &mf, owner); err != nil {
			return err
		}
		nf.Anomalies = Anomalies(mf)
		ps, err := s.Params.Load(ctx)
		if err != nil {
			return err
		}
		cf, err := s.Calendar.Facts(ctx)
		if err != nil {
			return err
		}
		items, err := calendar.Build(cf, today, today.AddDays(nextHorizonDays), today, ps)
		if err != nil {
			return err
		}
		pick := func(keep func(calendar.Item) bool) *calendar.Item {
			for i := range items {
				if keep(items[i]) && !items[i].On.Before(today) {
					return &items[i]
				}
			}
			return nil
		}
		switch {
		case leaseID != nil:
			ls, err := s.Repo.Leases(ctx, "draft", "active", "notice", "ended", "closed")
			if err != nil {
				return err
			}
			var row *LeaseState
			for i := range ls {
				if ls[i].ID == *leaseID {
					row = &ls[i]
				}
			}
			if row == nil {
				return invariant.ErrNotFound
			}
			main, err := s.Repo.LeaseAssets(ctx)
			if err != nil {
				return err
			}
			nl := &NextLease{ID: row.ID.String(), AssetID: str(main[row.ID]), State: row.State}
			if row.EndOn != nil {
				d := period.FromTime(*row.EndOn)
				nl.EndOn = &d
			}
			if row.State == "draft" {
				b, err := s.Lease.BlockersInTx(ctx, sc, row.ID)
				if err != nil {
					return err
				}
				nl.Generation, nl.Activation = blockersOf(b.Generation), blockersOf(b.Activation)
			}
			for _, x := range cf.Exits {
				if x.LeaseID == nl.ID {
					nl.ExitIssued = true
				}
			}
			for _, it := range items {
				if it.Kind == calendar.KindDepositDeadline && it.LeaseID == nl.ID {
					d := it.On
					nl.DepositDeadline = &d
				}
			}
			nf.Lease = nl
			if it := pick(func(it calendar.Item) bool { return it.LeaseID == nl.ID }); it != nil {
				nf.NextDate = &DateItem{On: it.On, Kind: it.Kind, Ref: it.Ref}
			}
		case assetID != nil:
			as, err := s.Portfolio.AssetsInTx(ctx, []uuid.UUID{*assetID})
			if err != nil {
				return err
			}
			if len(as) == 0 {
				return invariant.ErrNotFound
			}
			na := &NextAsset{ID: assetID.String()}
			all, err := s.diagnosticBlockers(ctx, []uuid.UUID{*assetID}, today)
			if err != nil {
				return err
			}
			byLease, err := s.Repo.LeaseAssetIDs(ctx)
			if err != nil {
				return err
			}
			for l, as := range byLease {
				if containsID(as, *assetID) {
					na.Leases = append(na.Leases, l.String())
				}
			}
			slices.Sort(na.Leases)
			ls, err := s.Repo.Leases(ctx, "draft", "active", "notice")
			if err != nil {
				return err
			}
			noLayout, err := s.Repo.AssetsWithoutLayout(ctx, []uuid.UUID{*assetID})
			if err != nil {
				return err
			}
			draft := false
			for _, l := range ls {
				if !containsID(byLease[l.ID], *assetID) {
					continue
				}
				if l.State == "draft" {
					draft = true
					na.Draft = true
					if noLayout[*assetID] && na.DraftWithoutLayout == "" {
						na.DraftWithoutLayout = l.ID.String()
					}
					continue
				}
				na.Let = true
			}
			for _, b := range all {
				// An expired diagnostic of a let asset is the cockpit's
				// diagnostic_expiring; otherwise the missing, expired and
				// DPE class blockers are the asset's own steps.
				if !na.Let || b.Type != lease.TypeDiagnosticExpired {
					na.Diagnostics = append(na.Diagnostics, b)
				}
			}
			// A vacant asset with no lease in preparation: its reletting steps,
			// for those who may see its listing (not an accountant).
			if !na.Let && !draft && p.Active.Role != auth.RoleAccountant {
				r, err := s.Listing.RelettingInTx(ctx, *assetID, today)
				if err != nil {
					return err
				}
				na.Reletting = &RelettingFacts{Layout: !noLayout[*assetID], RentChecked: r.RentChecked, Photos: r.Photos,
					ListingIssued: r.ListingIssued, ListingID: r.ListingID}
			}
			nf.Asset = na
			if it := pick(func(it calendar.Item) bool { return it.AssetID == na.ID }); it != nil {
				nf.NextDate = &DateItem{On: it.On, Kind: it.Kind, Ref: it.Ref}
			}
		default:
			return invariant.Fields{{Field: "lease_id", Message: "Indiquez un bail (lease_id) ou un bien (asset_id)."}}
		}
		v = Next(nf)
		return nil
	})
	return v, err
}

func containsID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}
