package candidate

import (
	"context"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/audit"
	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/db"
	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/lease"
	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/portfolio"
	"github.com/ovander/tenure-api/internal/problem"
)

// States of a file.
const (
	StateOpen     = "open"
	StateRejected = "rejected"
	StateChosen   = "chosen"
	StateDeleted  = "deleted"
)

// Problem types of the candidate files.
const (
	// TypeNotOpen refuses a change to a file already decided or erased.
	TypeNotOpen = "candidate/not-open"
	// TypeListingInvalid refuses a listing that is not an issued listing of
	// the file's asset.
	TypeListingInvalid = "candidate/listing-invalid"
	// TypeCategoryUnknown refuses a document under a category décret
	// 2015-1437 does not allow, or none at all.
	TypeCategoryUnknown = "candidate/category-unknown"
	// TypeDocumentType refuses a document that is not a PDF, JPEG or PNG.
	TypeDocumentType = "candidate/type-not-allowed"
	// TypeTooManyPeople refuses a person beyond a file's limit.
	TypeTooManyPeople = "candidate/too-many-people"
)

func init() {
	problem.Register(map[string]problem.Message{
		TypeNotOpen: problem.M(409, "Ce dossier est décidé ou effacé : il ne change plus.",
			"This file is decided or erased and no longer changes."),
		TypeListingInvalid: problem.M(422, "L’annonce indiquée n’est pas une annonce émise de ce bien.",
			"The listing given is not an issued listing of this asset."),
		TypeCategoryUnknown: problem.M(422, "Cette catégorie de pièce ne peut pas être demandée à un candidat.",
			"This category of document cannot be asked of a candidate."),
		TypeDocumentType: problem.M(415, "Pièce refusée : PDF, JPEG ou PNG uniquement.",
			"Document refused: PDF, JPEG or PNG only."),
		TypeTooManyPeople: problem.M(422, "Un dossier compte 10 personnes au plus.",
			"A file holds at most 10 people."),
	})
}

// Product limits of a file.
const (
	maxLabel       = 120
	maxName        = 100
	maxEmail       = 254
	maxPhone       = 30
	maxPeople      = 10
	maxAmountCents = money.Cents(1<<31 - 1)
)

// Service serves the candidate files with the API role.
type Service struct {
	DB      *db.DB
	Repo    Repository
	Params  params.Repository
	Store   document.Store
	Scanner document.Scanner
	// Portfolio and Lease create a chosen file's tenants and draft lease.
	Portfolio portfolio.Service
	Lease     lease.Service
	Now       func() time.Time
	NewID     func() uuid.UUID
}

func (s Service) now() time.Time { return s.Now().UTC().Truncate(time.Microsecond) }

func paris() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return time.UTC
	}
	return loc
}

func (s Service) today() period.Date { return period.FromTime(s.Now().In(paris())) }

// scoped is the caller's scope; an accountant has no access to a candidate
// (RENT-BE-001 §3, Q-145).
func scoped(p *auth.Principal, requestID string) (db.Scope, error) {
	if p.Active == nil || p.Active.Role == auth.RoleAccountant {
		return db.Scope{}, invariant.ErrForbidden
	}
	return p.DBScope(requestID), nil
}

// FileInput is what the owner writes on a file: its label, the listing it
// answers (optional) and, without a listing, the rent and charges its ratio
// is computed on.
type FileInput struct {
	Label        string       `json:"label"`
	ListingID    *uuid.UUID   `json:"listing_id"`
	RentCents    *money.Cents `json:"rent_cents"`
	ChargesCents *money.Cents `json:"charges_cents"`
}

// PersonInput is a person of a file and their declared monthly income,
// entered by the owner from the documents, never read from them.
type PersonInput struct {
	Role               string       `json:"role" enums:"applicant,guarantor"`
	FirstName          string       `json:"first_name"`
	LastName           string       `json:"last_name"`
	Email              string       `json:"email"`
	Phone              string       `json:"phone"`
	MonthlyIncomeCents *money.Cents `json:"monthly_income_cents"`
}

// DocumentView is a document filed for a person. Its content is GET
// /candidate-documents/{id}/content.
type DocumentView struct {
	ID          uuid.UUID `json:"id"`
	PersonID    uuid.UUID `json:"person_id"`
	Category    string    `json:"category"`
	ContentType string    `json:"content_type" enums:"application/pdf,image/jpeg"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

// PersonView is a person of a file and their documents.
type PersonView struct {
	ID uuid.UUID `json:"id"`
	PersonInput
	Documents []DocumentView `json:"documents"`
	Version   int            `json:"version"`
}

// View is a candidate file: its people, their documents, its completeness
// and ratios. An erased file keeps only its trace: its id, asset, listing,
// state and dates.
type View struct {
	ID      uuid.UUID `json:"id"`
	AssetID uuid.UUID `json:"asset_id"`
	State   string    `json:"state" enums:"open,rejected,chosen,deleted"`
	FileInput
	DecidedOn  *period.Date `json:"decided_on,omitempty" swaggertype:"string" format:"date"`
	LeaseID    *uuid.UUID   `json:"lease_id,omitempty"`
	PurgeAfter *period.Date `json:"purge_after,omitempty" swaggertype:"string" format:"date"`
	PurgedAt   *time.Time   `json:"purged_at,omitempty"`
	People     []PersonView `json:"people"`
	Assessment Assessment   `json:"assessment"`
	Version    int          `json:"version"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

func dateOf(t *time.Time) *period.Date {
	if t == nil {
		return nil
	}
	d := period.FromTime(*t)
	return &d
}

func centsOf(v *int64) *money.Cents {
	if v == nil {
		return nil
	}
	c := money.Cents(*v)
	return &c
}

func int64Of(c *money.Cents) *int64 {
	if c == nil {
		return nil
	}
	v := int64(*c)
	return &v
}

func (in *FileInput) validate() invariant.Fields {
	var f invariant.Fields
	in.Label = strings.TrimSpace(in.Label)
	if in.Label == "" {
		f.Add("label", "Nommez le dossier.")
	}
	if utf8.RuneCountInString(in.Label) > maxLabel {
		f.Add("label", "Le nom tient en 120 caractères.")
	}
	for _, a := range []struct {
		field string
		v     *money.Cents
	}{{"rent_cents", in.RentCents}, {"charges_cents", in.ChargesCents}} {
		if a.v != nil && (*a.v < 0 || *a.v > maxAmountCents) {
			f.Add(a.field, "Le montant est positif ou nul et raisonnable.")
		}
	}
	if in.ListingID != nil && (in.RentCents != nil || in.ChargesCents != nil) {
		f.Add("rent_cents", "Avec une annonce, le loyer est celui de l’annonce.")
	}
	return f
}

func (in *PersonInput) validate() invariant.Fields {
	var f invariant.Fields
	in.FirstName, in.LastName = strings.TrimSpace(in.FirstName), strings.TrimSpace(in.LastName)
	in.Email, in.Phone = strings.TrimSpace(in.Email), strings.TrimSpace(in.Phone)
	if in.Role != RoleApplicant && in.Role != RoleGuarantor {
		f.Add("role", "Rôle attendu : applicant ou guarantor.")
	}
	if in.LastName == "" {
		f.Add("last_name", "Le nom est obligatoire.")
	}
	if utf8.RuneCountInString(in.FirstName) > maxName {
		f.Add("first_name", "Un prénom tient en 100 caractères.")
	}
	if utf8.RuneCountInString(in.LastName) > maxName {
		f.Add("last_name", "Un nom tient en 100 caractères.")
	}
	if in.Email != "" {
		if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email || len(in.Email) > maxEmail {
			f.Add("email", "Adresse e-mail invalide.")
		}
	}
	if utf8.RuneCountInString(in.Phone) > maxPhone {
		f.Add("phone", "Le téléphone tient en 30 caractères.")
	}
	if in.MonthlyIncomeCents != nil && (*in.MonthlyIncomeCents < 0 || *in.MonthlyIncomeCents > maxAmountCents) {
		f.Add("monthly_income_cents", "Le montant est positif ou nul et raisonnable.")
	}
	return f
}

// checkListing refuses a listing that is not an issued (or closed) listing
// of the asset: a draft cannot receive candidates (Q-145).
func (s Service) checkListing(ctx context.Context, asset uuid.UUID, listing *uuid.UUID) error {
	if listing == nil {
		return nil
	}
	l, ok, err := s.Repo.Listing(ctx, *listing)
	if err != nil {
		return err
	}
	if !ok || l.AssetID != asset || l.State == "draft" {
		return invariant.New(TypeListingInvalid, listing.String())
	}
	return nil
}

// files builds the views of rows, with their people, documents and
// assessment as of today.
func (s Service) files(ctx context.Context, rows []fileRow) ([]View, error) {
	out := make([]View, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	var listingIDs []uuid.UUID
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.ListingID != nil {
			listingIDs = append(listingIDs, *r.ListingID)
		}
	}
	people, err := s.Repo.People(ctx, ids)
	if err != nil {
		return nil, err
	}
	docs, err := s.Repo.Documents(ctx, ids)
	if err != nil {
		return nil, err
	}
	listings, err := s.Repo.Listings(ctx, listingIDs)
	if err != nil {
		return nil, err
	}
	ps, err := s.Params.Load(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := ps.CandidateDocuments(s.today())
	if err != nil {
		return nil, err
	}
	byFile := map[uuid.UUID][]personRow{}
	for _, p := range people {
		byFile[p.CandidateID] = append(byFile[p.CandidateID], p)
	}
	byPerson := map[uuid.UUID][]documentRow{}
	for _, d := range docs {
		byPerson[d.PersonID] = append(byPerson[d.PersonID], d)
	}
	for _, r := range rows {
		v := View{ID: r.ID, AssetID: r.AssetID, State: r.State, DecidedOn: dateOf(r.DecidedOn), LeaseID: r.LeaseID,
			PurgeAfter: dateOf(r.PurgeAfter), PurgedAt: r.PurgedAt, People: []PersonView{}, Version: r.Version,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			FileInput: FileInput{Label: r.Label, ListingID: r.ListingID, RentCents: centsOf(r.RentCents), ChargesCents: centsOf(r.ChargesCents)}}
		facts := []PersonFacts{}
		for _, p := range byFile[r.ID] {
			pv := PersonView{ID: p.ID, Version: p.Version, Documents: []DocumentView{}, PersonInput: PersonInput{Role: p.Role,
				FirstName: p.FirstName, LastName: p.LastName, Email: p.Email, Phone: p.Phone, MonthlyIncomeCents: centsOf(p.MonthlyIncomeCents)}}
			pf := PersonFacts{ID: p.ID, Role: p.Role, MonthlyIncomeCents: pv.MonthlyIncomeCents, Categories: []string{}}
			for _, d := range byPerson[p.ID] {
				pv.Documents = append(pv.Documents, documentView(d))
				pf.Categories = append(pf.Categories, d.Category)
			}
			v.People = append(v.People, pv)
			facts = append(facts, pf)
		}
		var rent *money.Cents
		if r.ListingID != nil {
			if l, ok := listings[*r.ListingID]; ok {
				c := money.Cents(l.RentCents + l.ChargesCents)
				rent = &c
			}
		} else if r.RentCents != nil {
			c := money.Cents(*r.RentCents)
			if r.ChargesCents != nil {
				c += money.Cents(*r.ChargesCents)
			}
			rent = &c
		}
		if v.Assessment, err = Assess(facts, rules, rent); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func documentView(d documentRow) DocumentView {
	return DocumentView{ID: d.ID, PersonID: d.PersonID, Category: d.Category, ContentType: d.ContentType,
		SizeBytes: d.SizeBytes, CreatedAt: d.CreatedAt}
}

func (s Service) file(ctx context.Context, id uuid.UUID) (View, error) {
	r, err := s.Repo.File(ctx, id, false)
	if err != nil {
		return View{}, err
	}
	vs, err := s.files(ctx, []fileRow{r})
	if err != nil {
		return View{}, err
	}
	return vs[0], nil
}

// trace is what a file's audit event holds: ids, state and dates, never a
// label, name, contact, income or document (Q-145, RENT-BE-001 §8b).
func trace(r fileRow) map[string]any {
	return map[string]any{"asset_id": r.AssetID, "listing_id": r.ListingID, "state": r.State, "version": r.Version}
}

// List returns an asset's files, the newest first.
func (s Service) List(ctx context.Context, p *auth.Principal, requestID string, asset uuid.UUID) ([]View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return nil, err
	}
	var out []View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		ok, err := s.Repo.AssetExists(ctx, asset)
		if err != nil {
			return err
		}
		if !ok {
			return invariant.ErrNotFound
		}
		rows, err := s.Repo.Files(ctx, asset)
		if err != nil {
			return err
		}
		out, err = s.files(ctx, rows)
		return err
	})
	return out, err
}

// Get returns one file.
func (s Service) Get(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		out, err = s.file(ctx, id)
		return err
	})
	return out, err
}

// Create opens a file on an asset, answering one of its issued listings or
// none (Q-145).
func (s Service) Create(ctx context.Context, p *auth.Principal, requestID string, asset uuid.UUID, in FileInput) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	if f := in.validate(); len(f) > 0 {
		return View{}, f
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		ok, err := s.Repo.AssetExists(ctx, asset)
		if err != nil {
			return err
		}
		if !ok {
			return invariant.ErrNotFound
		}
		if err := s.checkListing(ctx, asset, in.ListingID); err != nil {
			return err
		}
		now := s.now()
		r := fileRow{ID: s.NewID(), OwnerID: sc.OwnerID, AssetID: asset, ListingID: in.ListingID, Label: in.Label,
			RentCents: int64Of(in.RentCents), ChargesCents: int64Of(in.ChargesCents), State: StateOpen, Version: 1,
			CreatedAt: now, CreatedBy: p.Sub, UpdatedAt: now, UpdatedBy: p.Sub}
		if err := s.Repo.InsertFile(ctx, r); err != nil {
			return err
		}
		if out, err = s.file(ctx, r.ID); err != nil {
			return err
		}
		return audit.Record(ctx, "candidate.create", audit.Entity{Type: "candidate", ID: r.ID.String()}, nil, trace(r))
	})
	return out, err
}

// openFile returns a file locked for the change, refusing one that is not
// open.
func (s Service) openFile(ctx context.Context, id uuid.UUID) (fileRow, error) {
	r, err := s.Repo.File(ctx, id, true)
	if err != nil {
		return fileRow{}, err
	}
	if r.State != StateOpen {
		return fileRow{}, invariant.New(TypeNotOpen, r.State)
	}
	return r, nil
}

// Update changes an open file's label, listing, rent and charges when its
// version matches.
func (s Service) Update(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID, version int, in FileInput) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	if f := in.validate(); len(f) > 0 {
		return View{}, f
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		before, err := s.openFile(ctx, id)
		if err != nil {
			return err
		}
		if before.Version != version {
			return invariant.ErrStale
		}
		if err := s.checkListing(ctx, before.AssetID, in.ListingID); err != nil {
			return err
		}
		after := before
		after.Label, after.ListingID = in.Label, in.ListingID
		after.RentCents, after.ChargesCents = int64Of(in.RentCents), int64Of(in.ChargesCents)
		after.UpdatedAt, after.UpdatedBy, after.Version = s.now(), p.Sub, version+1
		if err := s.Repo.UpdateFile(ctx, after, version); err != nil {
			return err
		}
		if out, err = s.file(ctx, id); err != nil {
			return err
		}
		return audit.Record(ctx, "candidate.update", audit.Entity{Type: "candidate", ID: id.String()}, trace(before), trace(after))
	})
	return out, err
}

// AddPerson adds a person to an open file.
func (s Service) AddPerson(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID, in PersonInput) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	if f := in.validate(); len(f) > 0 {
		return View{}, f
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		f, err := s.openFile(ctx, id)
		if err != nil {
			return err
		}
		n, err := s.Repo.CountPeople(ctx, id)
		if err != nil {
			return err
		}
		if n >= maxPeople {
			return invariant.New(TypeTooManyPeople, "")
		}
		now := s.now()
		r := personRow{ID: s.NewID(), OwnerID: sc.OwnerID, CandidateID: id, Role: in.Role, FirstName: in.FirstName,
			LastName: in.LastName, Email: in.Email, Phone: in.Phone, MonthlyIncomeCents: int64Of(in.MonthlyIncomeCents),
			Version: 1, CreatedAt: now, CreatedBy: p.Sub, UpdatedAt: now, UpdatedBy: p.Sub}
		if err := s.Repo.InsertPerson(ctx, r); err != nil {
			return err
		}
		if err := s.Repo.Touch(ctx, id, now, p.Sub); err != nil {
			return err
		}
		if out, err = s.file(ctx, id); err != nil {
			return err
		}
		return audit.Record(ctx, "candidate.person.add", audit.Entity{Type: "candidate", ID: f.ID.String()}, nil,
			map[string]any{"person_id": r.ID, "role": r.Role})
	})
	return out, err
}

// UpdatePerson changes a person of an open file when its version matches.
func (s Service) UpdatePerson(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID, version int, in PersonInput) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	if f := in.validate(); len(f) > 0 {
		return View{}, f
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		before, err := s.Repo.Person(ctx, id)
		if err != nil {
			return err
		}
		if _, err := s.openFile(ctx, before.CandidateID); err != nil {
			return err
		}
		now := s.now()
		after := before
		after.Role, after.FirstName, after.LastName, after.Email, after.Phone = in.Role, in.FirstName, in.LastName, in.Email, in.Phone
		after.MonthlyIncomeCents, after.UpdatedAt, after.UpdatedBy = int64Of(in.MonthlyIncomeCents), now, p.Sub
		if err := s.Repo.UpdatePerson(ctx, after, version); err != nil {
			return err
		}
		if err := s.Repo.Touch(ctx, before.CandidateID, now, p.Sub); err != nil {
			return err
		}
		if out, err = s.file(ctx, before.CandidateID); err != nil {
			return err
		}
		return audit.Record(ctx, "candidate.person.update", audit.Entity{Type: "candidate", ID: before.CandidateID.String()},
			map[string]any{"person_id": id, "role": before.Role, "version": version},
			map[string]any{"person_id": id, "role": after.Role, "version": version + 1})
	})
	return out, err
}
