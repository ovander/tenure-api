package listing

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/audit"
	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/portfolio"
	"github.com/ovander/tenure-api/internal/problem"
)

// Problem types of the listing.
const (
	// TypeNotDraft refuses a change to a listing already issued.
	TypeNotDraft = "listing/not-draft"
	// TypePhotoUnknown refuses a photo that is neither the asset's nor its
	// last exit inventory's.
	TypePhotoUnknown = "listing/photo-unknown"
)

func init() {
	problem.Register(map[string]problem.Message{
		TypeNotDraft: problem.M(409, "Cette annonce est émise : elle ne change plus. Créez-en un nouveau brouillon.",
			"This listing is issued and no longer changes. Create a new draft."),
		TypePhotoUnknown: problem.M(422, "Une photo choisie n’est ni dans la galerie du bien ni dans son dernier état des lieux de sortie.",
			"A chosen photo is neither in the asset's gallery nor in its last exit inventory."),
	})
}

// Product limits of a listing (listings.title and listings.body).
const (
	maxTitle  = 120
	maxBody   = 4000
	maxPhotos = 30
)

// ChosenPhoto is a photo a listing shows: from the asset's gallery
// (source "asset") or from its last exit inventory ("inventory").
type ChosenPhoto struct {
	Source  string    `json:"source" enums:"asset,inventory"`
	PhotoID uuid.UUID `json:"photo_id"`
}

// DraftInput is what the owner writes on a draft (PUT /listings/{id}).
// The surface, the rooms and the DPE come from the asset, never from here.
type DraftInput struct {
	Title        string        `json:"title"`
	Body         string        `json:"body"`
	AvailableOn  *period.Date  `json:"available_on" swaggertype:"string" format:"date"`
	Furnished    bool          `json:"furnished"`
	RentCents    money.Cents   `json:"rent_cents"`
	ChargesCents money.Cents   `json:"charges_cents"`
	ChargesMode  ChargesMode   `json:"charges_mode" enums:"provision,flat"`
	DepositCents money.Cents   `json:"deposit_cents"`
	Photos       []ChosenPhoto `json:"photos"`
}

// View is a listing with its checks as of today: what it lacks
// before it can be issued.
type View struct {
	ID      uuid.UUID `json:"id"`
	AssetID uuid.UUID `json:"asset_id"`
	State   string    `json:"state" enums:"draft,issued,closed"`
	DraftInput
	Number     string     `json:"number,omitempty"`
	DocumentID *uuid.UUID `json:"document_id,omitempty"`
	IssuedAt   *time.Time `json:"issued_at,omitempty"`
	Checks     *Checks    `json:"checks,omitempty"`
	Version    int        `json:"version"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func listingView(r listingRow, photos []listingPhotoRow) View {
	v := View{ID: r.ID, AssetID: r.AssetID, State: r.State, Number: r.Number, DocumentID: r.DocumentID, IssuedAt: r.IssuedAt,
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		DraftInput: DraftInput{Title: r.Title, Body: r.Body, Furnished: r.Furnished, RentCents: money.Cents(r.RentCents),
			ChargesCents: money.Cents(r.ChargesCents), ChargesMode: ChargesMode(r.ChargesMode), DepositCents: money.Cents(r.DepositCents),
			Photos: []ChosenPhoto{}}}
	if r.AvailableOn != nil {
		d := period.FromTime(*r.AvailableOn)
		v.AvailableOn = &d
	}
	for _, p := range photos {
		v.Photos = append(v.Photos, ChosenPhoto{Source: p.Source, PhotoID: p.PhotoID})
	}
	return v
}

func (in *DraftInput) validate() invariant.Fields {
	var f invariant.Fields
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(in.Title) > maxTitle {
		f.Add("title", "Le titre tient en 120 caractères.")
	}
	if utf8.RuneCountInString(in.Body) > maxBody {
		f.Add("body", "Le texte tient en 4 000 caractères.")
	}
	for _, a := range []struct {
		field string
		v     money.Cents
	}{{"rent_cents", in.RentCents}, {"charges_cents", in.ChargesCents}, {"deposit_cents", in.DepositCents}} {
		if a.v < 0 || a.v > MaxAmountCents {
			f.Add(a.field, "Le montant est positif ou nul et raisonnable.")
		}
	}
	if in.ChargesMode != ChargesProvision && in.ChargesMode != ChargesFlat {
		f.Add("charges_mode", "Mode attendu : provision ou flat.")
	}
	if len(in.Photos) > maxPhotos {
		f.Add("photos", "Une annonce montre 30 photos au plus.")
	}
	seen := map[ChosenPhoto]bool{}
	for _, p := range in.Photos {
		if (p.Source != "asset" && p.Source != "inventory") || seen[p] {
			f.Add("photos", "Chaque photo vient de la galerie (asset) ou de l’état des lieux de sortie (inventory), une seule fois.")
			break
		}
		seen[p] = true
	}
	return f
}

// facts gathers what the checks read of a listing's asset: the asset, its
// DPE with its validity, and the day of the check.
func (s Service) facts(ctx context.Context, r listingRow, today period.Date) (Facts, error) {
	a, err := s.Portfolio.AssetInTx(ctx, r.AssetID)
	if err != nil {
		return Facts{}, err
	}
	diags, err := s.Portfolio.DiagnosticsInTx(ctx, []uuid.UUID{r.AssetID})
	if err != nil {
		return Facts{}, err
	}
	v := listingView(r, nil)
	f := Facts{Asset: a.Domain(), MainRooms: a.MainRooms, AsOf: today,
		Terms: Terms{Title: v.Title, Body: v.Body, AvailableOn: v.AvailableOn, Furnished: v.Furnished, RentCents: v.RentCents,
			ChargesCents: v.ChargesCents, ChargesMode: v.ChargesMode, DepositCents: v.DepositCents}}
	f.DPE = latestDPE(diags)
	if f.Asset.Tense() {
		start := today
		if v.AvailableOn != nil && today.Before(*v.AvailableOn) {
			start = *v.AvailableOn
		}
		rel, err := s.Lease.RelocationInTx(ctx, []uuid.UUID{r.AssetID}, start)
		if err != nil {
			return Facts{}, err
		}
		f.Relocation = &rel
	}
	return f, nil
}

// latestDPE is the most recent DPE carried out, or nil.
func latestDPE(diags []portfolio.DiagnosticView) *DPE {
	var best *portfolio.DiagnosticView
	for i, d := range diags {
		if d.Kind != portfolio.DiagnosticDPE || d.DoneOn == nil {
			continue
		}
		if best == nil || best.DoneOn.Before(*d.DoneOn) {
			best = &diags[i]
		}
	}
	if best == nil {
		return nil
	}
	out := &DPE{EnergyClass: best.Result, ExpiresOn: best.ExpiresOn, CostYear: best.EnergyCostYear, CostYearFrom: best.EnergyCostYearFrom}
	if best.GESClass != nil {
		out.GESClass = *best.GESClass
	}
	if best.EnergyCostLowCents != nil {
		c := money.Cents(*best.EnergyCostLowCents)
		out.CostLowCents = &c
	}
	if best.EnergyCostHighCents != nil {
		c := money.Cents(*best.EnergyCostHighCents)
		out.CostHighCents = &c
	}
	return out
}

func (s Service) today() period.Date { return period.FromTime(s.Now().In(paris())) }

// withChecks adds a draft's checks as of today; an issued listing was
// checked when it was issued.
func (s Service) withChecks(ctx context.Context, r listingRow, v *View) error {
	if r.State != "draft" {
		return nil
	}
	ps, err := s.Params.Load(ctx)
	if err != nil {
		return err
	}
	f, err := s.facts(ctx, r, s.today())
	if err != nil {
		return err
	}
	c, err := Check(f, ps)
	if err != nil {
		return err
	}
	v.Checks = &c
	return nil
}

// Listing returns an asset's draft, or else its last issued listing, with
// its checks; 404 when the asset has none yet.
func (s Service) Listing(ctx context.Context, p *auth.Principal, requestID string, asset uuid.UUID) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		if ok, err := s.Repo.AssetExists(ctx, asset); err != nil || !ok {
			if err == nil {
				err = invariant.ErrNotFound
			}
			return err
		}
		r, ok, err := s.Repo.CurrentListing(ctx, asset)
		if err != nil {
			return err
		}
		if !ok {
			return invariant.ErrNotFound
		}
		photos, err := s.Repo.ListingPhotos(ctx, r.ID)
		if err != nil {
			return err
		}
		out = listingView(r, photos)
		return s.withChecks(ctx, r, &out)
	})
	return out, err
}

// CreateDraft opens a draft listing on an asset, prefilled from the asset
// (furnished), its latest lease out of draft (rent, provision, deposit) and
// its gallery (the cover first, then the order). An asset that already has a
// draft gets it back (200 rather than 201).
func (s Service) CreateDraft(ctx context.Context, p *auth.Principal, requestID string, asset uuid.UUID) (View, bool, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, false, err
	}
	var out View
	created := false
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		a, err := s.Portfolio.AssetInTx(ctx, asset)
		if err != nil {
			return err
		}
		if err := s.Repo.LockListings(ctx, asset); err != nil {
			return err
		}
		cur, ok, err := s.Repo.CurrentListing(ctx, asset)
		if err != nil {
			return err
		}
		if ok && cur.State == "draft" {
			photos, err := s.Repo.ListingPhotos(ctx, cur.ID)
			if err != nil {
				return err
			}
			out = listingView(cur, photos)
			return s.withChecks(ctx, cur, &out)
		}
		now := s.now()
		r := listingRow{ID: s.NewID(), OwnerID: sc.OwnerID, AssetID: asset, State: "draft", Furnished: a.Furnished,
			ChargesMode: string(ChargesProvision), Version: 1, CreatedAt: now, CreatedBy: p.Sub, UpdatedAt: now, UpdatedBy: p.Sub}
		if prev, ok, err := s.Repo.LastLeaseTerms(ctx, asset); err != nil {
			return err
		} else if ok {
			r.RentCents, r.ChargesCents, r.DepositCents = prev.RentCents, prev.ProvisionCents, prev.DepositCents
		}
		if err := s.Repo.InsertListing(ctx, r); err != nil {
			return err
		}
		gallery, err := s.Repo.Photos(ctx, asset)
		if err != nil {
			return err
		}
		var photos []listingPhotoRow
		for _, g := range coverFirst(gallery) {
			if len(photos) == maxPhotos {
				break
			}
			photos = append(photos, listingPhotoRow{OwnerID: sc.OwnerID, ListingID: r.ID, Source: "asset", PhotoID: g.ID, Position: len(photos)})
		}
		if err := s.Repo.ReplaceListingPhotos(ctx, r.ID, photos); err != nil {
			return err
		}
		created = true
		out = listingView(r, photos)
		if err := audit.Record(ctx, "listing.create", audit.Entity{Type: "asset", ID: asset.String()}, nil, out); err != nil {
			return err
		}
		return s.withChecks(ctx, r, &out)
	})
	return out, created, err
}

// coverFirst orders a gallery for a listing: its cover, then the others in
// order.
func coverFirst(gallery []photoRow) []photoRow {
	out := make([]photoRow, 0, len(gallery))
	for _, g := range gallery {
		if g.Cover {
			out = append(out, g)
		}
	}
	for _, g := range gallery {
		if !g.Cover {
			out = append(out, g)
		}
	}
	return out
}

// UpdateDraft replaces a draft's terms and photos when its version matches.
// The photos come from the asset's gallery or its last exit inventory; an
// issued listing no longer changes.
func (s Service) UpdateDraft(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID, version int, in DraftInput) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	if f := in.validate(); len(f) > 0 {
		return View{}, f
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		cur, ok, err := s.Repo.Listing(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return invariant.ErrNotFound
		}
		if err := s.Repo.LockListings(ctx, cur.AssetID); err != nil {
			return err
		}
		if cur, _, err = s.Repo.Listing(ctx, id); err != nil {
			return err
		}
		if cur.State != "draft" {
			return invariant.New(TypeNotDraft, cur.State)
		}
		if cur.Version != version {
			return invariant.ErrStale
		}
		prevPhotos, err := s.Repo.ListingPhotos(ctx, id)
		if err != nil {
			return err
		}
		photos, err := s.choosePhotos(ctx, sc.OwnerID, cur, in.Photos)
		if err != nil {
			return err
		}
		before := listingView(cur, prevPhotos)
		next := cur
		next.Title, next.Body, next.Furnished = in.Title, in.Body, in.Furnished
		next.RentCents, next.ChargesCents, next.DepositCents = int64(in.RentCents), int64(in.ChargesCents), int64(in.DepositCents)
		next.ChargesMode, next.AvailableOn = string(in.ChargesMode), nil
		if in.AvailableOn != nil {
			t := in.AvailableOn.Time()
			next.AvailableOn = &t
		}
		next.UpdatedAt, next.UpdatedBy = s.now(), p.Sub
		if err := s.Repo.UpdateDraft(ctx, next, version); err != nil {
			return err
		}
		if err := s.Repo.ReplaceListingPhotos(ctx, id, photos); err != nil {
			return err
		}
		next.Version = version + 1
		out = listingView(next, photos)
		if err := audit.Record(ctx, "listing.update", audit.Entity{Type: "asset", ID: cur.AssetID.String()}, before, out); err != nil {
			return err
		}
		return s.withChecks(ctx, next, &out)
	})
	return out, err
}

// choosePhotos checks that each chosen photo is the asset's (not removed) or
// of its last exit inventory, and numbers them in the order given.
func (s Service) choosePhotos(ctx context.Context, owner uuid.UUID, l listingRow, chosen []ChosenPhoto) ([]listingPhotoRow, error) {
	gallery, err := s.Repo.Photos(ctx, l.AssetID)
	if err != nil {
		return nil, err
	}
	exit, err := s.Repo.ExitPhotos(ctx, l.AssetID)
	if err != nil {
		return nil, err
	}
	allowed := map[ChosenPhoto]bool{}
	for _, g := range gallery {
		allowed[ChosenPhoto{Source: "asset", PhotoID: g.ID}] = true
	}
	for _, id := range exit {
		allowed[ChosenPhoto{Source: "inventory", PhotoID: id}] = true
	}
	rows := make([]listingPhotoRow, 0, len(chosen))
	for i, c := range chosen {
		if !allowed[c] {
			return nil, invariant.New(TypePhotoUnknown, c.PhotoID.String())
		}
		rows = append(rows, listingPhotoRow{OwnerID: owner, ListingID: l.ID, Source: c.Source, PhotoID: c.PhotoID, Position: i})
	}
	return rows, nil
}

// Reletting is how far an asset is on the way back to the market, as its
// reletting steps read it (RENT-SPEC-023, Q-144).
type Reletting struct {
	// Photos counts the gallery's photos.
	Photos int
	// RentChecked: a listing whose rent is set and within the ceiling.
	RentChecked bool
	// ListingIssued: a listing issued and not closed by a lease.
	ListingIssued bool
	// ListingID is the current draft or issued listing, if any.
	ListingID string
}

// RelettingInTx returns an asset's reletting facts inside the current
// transaction (the overview's next steps).
func (s Service) RelettingInTx(ctx context.Context, asset uuid.UUID, today period.Date) (Reletting, error) {
	var out Reletting
	gallery, err := s.Repo.Photos(ctx, asset)
	if err != nil {
		return out, err
	}
	out.Photos = len(gallery)
	if out.ListingIssued, err = s.Repo.HasOpenIssued(ctx, asset); err != nil {
		return out, err
	}
	cur, ok, err := s.Repo.CurrentListing(ctx, asset)
	if err != nil || !ok || cur.State == "closed" {
		return out, err
	}
	out.ListingID = cur.ID.String()
	if cur.State != "draft" {
		// No draft: the issued listing's rent was checked when it was issued.
		out.RentChecked = true
		return out, nil
	}
	ps, err := s.Params.Load(ctx)
	if err != nil {
		return out, err
	}
	f, err := s.facts(ctx, cur, today)
	if err != nil {
		return out, err
	}
	c, err := Check(f, ps)
	if err != nil {
		return out, err
	}
	out.RentChecked = c.RentChecked()
	return out, nil
}
