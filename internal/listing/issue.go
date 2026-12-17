package listing

import (
	"context"
	"html/template"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/audit"
	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/problem"
)

// Problem types of the issue.
const (
	// TypeMentionsMissing refuses to issue a listing that lacks a mandatory
	// mention or contradicts its asset; the detail names each one.
	TypeMentionsMissing = "listing/mentions-missing"
	// TypeDPEForbidden refuses to issue a listing of a dwelling that may not
	// be let on its available-from date (its DPE class).
	TypeDPEForbidden = "listing/dpe-forbidden"
	// TypeNotIssued refuses to export a listing that is not issued.
	TypeNotIssued = "listing/not-issued"
)

func init() {
	problem.Register(map[string]problem.Message{
		TypeMentionsMissing: problem.M(409, "Des mentions obligatoires manquent à l’annonce ou contredisent la fiche du bien.",
			"Mandatory mentions are missing from the listing or contradict the asset."),
		TypeDPEForbidden: problem.M(409, "Ce logement ne peut pas être loué à cette date : sa classe énergétique est interdite à la location.",
			"This dwelling may not be let on this date: its energy class is barred from letting."),
		TypeNotIssued: problem.M(409, "Seule une annonce émise s’exporte.", "Only an issued listing is exported."),
	})
}

// DocumentTemplate is the version of the listing's templates (the PDF and
// the text of the export).
const DocumentTemplate = "v2"

// DocPhoto is a photo printed on the listing.
type DocPhoto struct {
	Image   template.URL
	Caption string
}

// Doc is the data of the listing's templates: the PDF (document.html) and
// the text of its export (export.txt).
type Doc struct {
	Number                string
	IssuedOn              period.Date
	Title                 string
	Body                  string
	Dwelling              bool
	Furnished             bool
	SurfaceHundredthsM2   int64
	MainRooms             int
	Commune               string
	AvailableOn           period.Date
	RentCents             money.Cents
	ChargesCents          money.Cents
	ChargesMode           string
	TotalCents            money.Cents
	DepositCents          money.Cents
	RentControlled        bool
	ReferenceRentPerM2    money.Cents
	ReferenceRentMaxPerM2 money.Cents
	ReferenceRentMaxCents money.Cents
	EnergyClass           string
	GESClass              string
	EnergyCostLowCents    money.Cents
	EnergyCostHighCents   money.Cents
	EnergyCostYear        int
	EnergyCostYearFrom    int
	ExcessiveWording      string
	Photos                []DocPhoto
}

// Commune is the last part of an address after its last comma (« 7 rue A,
// 69003 Lyon » → « 69003 Lyon »): a listing shows the commune, never the
// street; an address without a comma shows none.
func Commune(address string) string {
	i := strings.LastIndex(address, ",")
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(address[i+1:])
}

func deref(c *money.Cents) money.Cents {
	if c == nil {
		return 0
	}
	return *c
}

// doc builds the templates' data from a checked listing.
func doc(f Facts, address string, c Checks) Doc {
	t, m := f.Terms, c.Mentions
	d := Doc{Title: t.Title, Body: t.Body, Dwelling: f.Asset.Dwelling(), Furnished: t.Furnished,
		SurfaceHundredthsM2: f.Asset.SurfaceHundredthsM2, Commune: Commune(address), RentCents: t.RentCents,
		ChargesCents: t.ChargesCents, ChargesMode: string(t.ChargesMode), TotalCents: m.TotalCents, DepositCents: t.DepositCents,
		RentControlled: m.RentControlled, ReferenceRentMaxCents: deref(m.ReferenceRentMaxCents), EnergyClass: m.EnergyClass,
		GESClass: m.GESClass, EnergyCostLowCents: deref(m.EnergyCostLowCents), EnergyCostHighCents: deref(m.EnergyCostHighCents),
		ExcessiveWording: m.ExcessiveWording}
	if f.MainRooms != nil {
		d.MainRooms = *f.MainRooms
	}
	if t.AvailableOn != nil {
		d.AvailableOn = *t.AvailableOn
	}
	if m.ReferenceRentPerM2 != nil {
		d.ReferenceRentPerM2 = money.Cents(*m.ReferenceRentPerM2)
	}
	if m.ReferenceRentMaxPerM2 != nil {
		d.ReferenceRentMaxPerM2 = money.Cents(*m.ReferenceRentMaxPerM2)
	}
	if m.EnergyCostYear != nil {
		d.EnergyCostYear = *m.EnergyCostYear
	}
	if m.EnergyCostYearFrom != nil {
		d.EnergyCostYearFrom = *m.EnergyCostYearFrom
	}
	return d
}

// IssueInput is the body of POST /listings/{id}/issue.
type IssueInput struct {
	// DryRun checks the listing and issues nothing.
	DryRun bool `json:"dry_run"`
}

// Issue issues a draft listing whose version matches into its PDF (class
// listing, AN), with its photos, once every mandatory mention is present and
// consistent with the asset as of today: 409 listing/mentions-missing names
// each one missing, 409 listing/dpe-forbidden a dwelling that may not be
// let. The listing then no longer changes; the text of its export is written
// with it. With DryRun nothing is written: the checks come back.
func (s Service) Issue(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID, version int, in IssueInput) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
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
		ps, err := s.Params.Load(ctx)
		if err != nil {
			return err
		}
		f, err := s.facts(ctx, cur, s.today())
		if err != nil {
			return err
		}
		c, err := Check(f, ps)
		if err != nil {
			return err
		}
		photos, err := s.Repo.ListingPhotos(ctx, id)
		if err != nil {
			return err
		}
		out = listingView(cur, photos)
		out.Checks = &c
		if c.Forbidden != nil {
			return invariant.New(TypeDPEForbidden, c.Forbidden.Detail)
		}
		if len(c.Missing) > 0 {
			codes := make([]string, 0, len(c.Missing))
			for _, m := range c.Missing {
				codes = append(codes, m.Code)
			}
			return invariant.New(TypeMentionsMissing, strings.Join(codes, ", "))
		}
		// The photos chosen are still the asset's or its last exit's.
		chosen := make([]ChosenPhoto, 0, len(photos))
		for _, ph := range photos {
			chosen = append(chosen, ChosenPhoto{Source: ph.Source, PhotoID: ph.PhotoID})
		}
		if _, err := s.choosePhotos(ctx, sc.OwnerID, cur, chosen); err != nil {
			return err
		}
		if in.DryRun {
			return nil
		}
		a, err := s.Portfolio.AssetInTx(ctx, cur.AssetID)
		if err != nil {
			return err
		}
		data := doc(f, a.Address, c)
		text, err := s.Issuer.Renderer.RenderText(document.ClassListing, DocumentTemplate, "export.txt", data)
		if err != nil {
			return err
		}
		objects, err := s.Repo.PhotoObjects(ctx, id)
		if err != nil {
			return err
		}
		snapPhotos := make([]map[string]any, 0, len(objects))
		for _, o := range objects {
			img, err := s.Photos.Thumbnail(ctx, o.ObjectKey, o.ObjectVersion)
			if err != nil {
				return err
			}
			data.Photos = append(data.Photos, DocPhoto{Image: img, Caption: o.Caption})
			snapPhotos = append(snapPhotos, map[string]any{"source": o.Source, "photo_id": o.PhotoID, "sha256": o.SHA256, "caption": o.Caption})
		}
		snap := map[string]any{"template": "listing/" + DocumentTemplate, "listing": out.DraftInput, "mentions": c.Mentions,
			"asset_id": cur.AssetID, "commune": data.Commune, "photos": snapPhotos, "text": text}
		iss, err := s.Issuer.Issue(ctx, document.Request{Class: document.ClassListing, TemplateVersion: DocumentTemplate,
			AssetID: cur.AssetID, Snapshot: snap, Data: func(number string, issued period.Date) any {
				data.Number, data.IssuedOn = number, issued
				return data
			}}, ps)
		if err != nil {
			return err
		}
		now := s.now()
		next := cur
		next.State, next.DocumentID, next.Number, next.IssuedAt, next.ExportText = "issued", &iss.DocumentID, iss.Number, &iss.IssuedAt, text
		next.UpdatedAt, next.UpdatedBy = now, p.Sub
		if err := s.Repo.MarkIssued(ctx, next, version); err != nil {
			return err
		}
		next.Version = version + 1
		before := out
		before.Checks = nil
		out = listingView(next, photos)
		return audit.Record(ctx, "listing.issue", audit.Entity{Type: "asset", ID: cur.AssetID.String()}, before, out)
	})
	return out, err
}

// ExportPhoto is a photo of an exported listing: a short-lived link to it.
type ExportPhoto struct {
	Source  string    `json:"source" enums:"asset,inventory"`
	PhotoID uuid.UUID `json:"photo_id"`
	Caption string    `json:"caption"`
	URL     string    `json:"url"`
}

// Export is an issued listing ready to post: the text written at issue,
// with every mention, and links to its photos.
type Export struct {
	Number    string        `json:"number"`
	Title     string        `json:"title"`
	Text      string        `json:"text"`
	Photos    []ExportPhoto `json:"photos"`
	ExpiresAt time.Time     `json:"expires_at"`
}

// Export returns an issued listing's text and short-lived links to its
// photos, for the owner to post it by hand (Tenure publishes nowhere); the
// export is audited. A draft is not exported (409 listing/not-issued).
func (s Service) Export(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) (Export, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return Export{}, err
	}
	var out Export
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		cur, ok, err := s.Repo.Listing(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return invariant.ErrNotFound
		}
		if cur.State == "draft" {
			return invariant.New(TypeNotIssued, cur.State)
		}
		objects, err := s.Repo.PhotoObjects(ctx, id)
		if err != nil {
			return err
		}
		out = Export{Number: cur.Number, Title: cur.Title, Text: cur.ExportText, Photos: []ExportPhoto{},
			ExpiresAt: s.Now().UTC().Add(document.SignedURLTTL).Truncate(time.Second)}
		for _, o := range objects {
			u, err := s.Photos.Store.PresignGet(ctx, o.ObjectKey, o.ObjectVersion, document.SignedURLTTL, url.Values{
				"response-content-disposition": {"inline"},
				"response-content-type":        {"image/jpeg"},
				"x-tenure-sub":                 {p.Sub},
				"x-tenure-photo":               {o.PhotoID.String()},
			})
			if err != nil {
				return err
			}
			out.Photos = append(out.Photos, ExportPhoto{Source: o.Source, PhotoID: o.PhotoID, Caption: o.Caption, URL: u.String()})
		}
		return audit.Record(ctx, "listing.export", audit.Entity{Type: "asset", ID: cur.AssetID.String()}, nil,
			map[string]any{"listing_id": id, "number": cur.Number, "photos": len(out.Photos), "expires_at": out.ExpiresAt})
	})
	return out, err
}

// CloseFor closes the issued listings of the assets of a lease being
// activated, inside its transaction, and links them to the lease, whose end
// starts the retention clock of their PDF (Q-68, Q-144). A draft stays.
func (s Service) CloseFor(ctx context.Context, lease uuid.UUID, assets []uuid.UUID, by string) error {
	if len(assets) == 0 {
		return nil
	}
	// The same lock as an issue: a listing being issued is closed once it
	// commits, never left issued beside the lease (Graphify, #309). Sorted,
	// so two activations take the locks in one order.
	sorted := slices.Clone(assets)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	for _, a := range slices.Compact(sorted) {
		if err := s.Repo.LockListings(ctx, a); err != nil {
			return err
		}
	}
	rows, err := s.Repo.CloseIssued(ctx, lease, assets, s.now(), by)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := audit.Record(ctx, "listing.close", audit.Entity{Type: "asset", ID: r.AssetID.String()},
			map[string]any{"listing_id": r.ID, "state": "issued"},
			map[string]any{"listing_id": r.ID, "state": "closed", "closing_lease_id": lease}); err != nil {
			return err
		}
	}
	return nil
}
