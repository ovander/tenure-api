package overview

import (
	"slices"

	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/period"
)

// Next-step action kinds besides the cockpit's anomaly kinds (RENT-FE-001
// §4c, Q-140).
const (
	ActBlocker           = "blocker"
	ActContractGenerate  = "contract_generate"
	ActContractUpload    = "contract_upload"
	ActActivate          = "activate"
	ActExitInventory     = "exit_inventory"
	ActDepositSettle     = "deposit_settle"
	ActClose             = "close"
	ActLeaseCreate       = "lease_create"
	ActDiagnosticMissing = "diagnostic_missing"
	ActLayout            = "layout"
	// The reletting steps of a vacant asset (RENT-SPEC-023, Q-144).
	ActRentCheck = "rent_check"
	ActPhotos    = "photos"
	ActListing   = "listing"
)

// NextLease is a lease as its next steps read it.
type NextLease struct {
	ID      string       `json:"id"`
	AssetID string       `json:"asset_id,omitempty"`
	State   string       `json:"state"`
	EndOn   *period.Date `json:"end_on,omitempty"`
	// Generation and Activation are a draft's blockers, in order.
	Generation []BlockerOf `json:"generation,omitempty"`
	Activation []BlockerOf `json:"activation,omitempty"`
	ExitIssued bool        `json:"exit_issued,omitempty"`
	// DepositDeadline is the legal day to return the deposit, once the
	// exit is issued and while it is not settled.
	DepositDeadline *period.Date `json:"deposit_deadline,omitempty"`
}

// NextAsset is an asset as its next steps read it.
type NextAsset struct {
	ID string `json:"id"`
	// Let says a running lease covers it.
	Let bool `json:"let,omitempty"`
	// Draft says a draft lease of it is in preparation: its steps are the
	// draft's, not a new lease (#356).
	Draft bool `json:"draft,omitempty"`
	// Diagnostics are its diagnostic blockers: missing, expired, DPE class.
	Diagnostics []BlockerOf `json:"diagnostics,omitempty"`
	// DraftWithoutLayout is a draft lease of the asset while the asset has
	// no layout to inventory from.
	DraftWithoutLayout string `json:"draft_without_layout,omitempty"`
	// Leases are the leases covering the asset, any state: a lease's arrears
	// show on each of its assets, not only on the one it is filed under.
	Leases []string `json:"leases,omitempty"`
	// Reletting is set on a vacant asset with no draft lease: its reletting
	// steps (RENT-SPEC-023, Q-144).
	Reletting *RelettingFacts `json:"reletting,omitempty"`
}

// RelettingFacts are what the reletting steps of a vacant asset read: its
// layout, its listing's rent checked, its photos, its listing issued.
type RelettingFacts struct {
	Layout        bool   `json:"layout"`
	RentChecked   bool   `json:"rent_checked"`
	Photos        int    `json:"photos"`
	ListingIssued bool   `json:"listing_issued"`
	ListingID     string `json:"listing_id,omitempty"`
}

// DateItem is the next calendar date of a lease or an asset.
type DateItem struct {
	On   period.Date `json:"on" swaggertype:"string" format:"date"`
	Kind string      `json:"kind"`
	Ref  string      `json:"ref,omitempty"`
}

// NextFacts is what Next reads: one lease or one asset, the scope's
// anomalies as of today, the next calendar date.
type NextFacts struct {
	Today     period.Date `json:"today"`
	Lease     *NextLease  `json:"lease,omitempty"`
	Asset     *NextAsset  `json:"asset,omitempty"`
	Anomalies []Anomaly   `json:"anomalies,omitempty"`
	NextDate  *DateItem   `json:"next_date,omitempty"`
}

// Action is one next step: an anomaly of the cockpit about the lease or the
// asset, or a step of its set-up (a blocker, the contract, the activation,
// the exit, the deposit, the closing, a lease to create, a diagnostic, the
// layout). Days counts from Since to today, as for an anomaly.
type Action struct {
	Kind       string `json:"kind" enums:"blocker,contract_generate,contract_upload,activate,exit_inventory,deposit_settle,close,lease_create,diagnostic_missing,layout,rent_check,photos,listing,rent_call_missing,payment_overdue,receipt_missing,irl_revision_due,regularisation_due,inventory_missing,diagnostic_expiring,deposit_deadline,lease_blocked,payment_unmatched,lease_warning,deposit_not_received"`
	Severity   string `json:"severity" enums:"blocking,to_act,to_watch"`
	LeaseID    string `json:"lease_id,omitempty"`
	AssetID    string `json:"asset_id,omitempty"`
	DocumentID string `json:"document_id,omitempty"`
	Ref        string `json:"ref,omitempty"`
	// Diagnostic is the diagnostic kind a blocker is about.
	Diagnostic  string      `json:"diagnostic,omitempty" enums:"dpe,erp,electricity,gas,lead,asbestos"`
	AmountCents money.Cents `json:"amount_cents,omitempty"`
	// Count is the number of overdue rent calls a payment_overdue groups.
	Count int         `json:"count,omitempty"`
	Since period.Date `json:"since" swaggertype:"string" format:"date"`
	Days  int         `json:"days"`
}

// NextView is the next steps of a lease or an asset, the first one first,
// and its next date.
type NextView struct {
	Actions  []Action  `json:"actions"`
	NextDate *DateItem `json:"next_date,omitempty"`
}

// Next returns the actions on one lease or asset in the order of RENT-FE-001
// §4c: for a draft its blockers, the contract, then the activation; for a
// running lease the cockpit's anomalies about it, the exit inventory under
// notice; for an ended lease the deposit, then its closing; for an asset its
// diagnostics, its regularisations, the arrears of the leases covering it
// (Q-142), on a vacant asset with no draft its reletting steps (layout, rent
// checked, a photo, the listing issued, Q-144), a lease to create, and the
// layout a draft lease waits for.
func Next(f NextFacts) NextView {
	v := NextView{Actions: []Action{}, NextDate: f.NextDate}
	add := func(a Anomaly) {
		if a.Since.IsZero() {
			a.Since = f.Today
		}
		a.Days = signedDays(a.Since, f.Today)
		v.Actions = append(v.Actions, Action(a))
	}
	about := func(keep func(Anomaly) bool) {
		for _, a := range f.Anomalies {
			if keep(a) {
				add(a)
			}
		}
	}
	if l := f.Lease; l != nil {
		mine := func(skip ...string) func(Anomaly) bool {
			return func(a Anomaly) bool {
				for _, k := range skip {
					if a.Kind == k {
						return false
					}
				}
				return a.LeaseID == l.ID
			}
		}
		blocker := func(b BlockerOf) Anomaly {
			asset := b.AssetID
			if asset == "" {
				asset = l.AssetID
			}
			kind := ActBlocker
			switch b.Type {
			case typeContractMissing:
				kind = ActContractGenerate
			case typeContractNotSigned:
				kind = ActContractUpload
			}
			return Anomaly{Kind: kind, Severity: SeverityToAct, LeaseID: l.ID, AssetID: asset, Ref: b.Type, Diagnostic: b.Ref}
		}
		switch l.State {
		case "draft":
			for _, b := range l.Generation {
				add(blocker(b))
			}
			for _, b := range l.Activation {
				add(blocker(b))
			}
			// The activation closes the list (RENT-FE-001 §4c): to act once
			// nothing blocks it, to watch until then.
			act := Anomaly{Kind: ActActivate, Severity: SeverityToAct, LeaseID: l.ID, AssetID: l.AssetID}
			if len(l.Generation)+len(l.Activation) > 0 {
				act.Severity = SeverityToWatch
			}
			add(act)
			// lease_blocked says the same as the blockers above.
			about(mine(KindLeaseBlocked))
		case "active":
			about(mine())
		case "notice":
			if !l.ExitIssued {
				a := Anomaly{Kind: ActExitInventory, Severity: SeverityToAct, LeaseID: l.ID, AssetID: l.AssetID}
				if l.EndOn != nil {
					a.Since = *l.EndOn
				}
				add(a)
			}
			about(mine())
		case "ended":
			switch {
			case !l.ExitIssued:
				add(Anomaly{Kind: ActExitInventory, Severity: SeverityToAct, LeaseID: l.ID, AssetID: l.AssetID})
			case l.DepositDeadline != nil:
				add(Anomaly{Kind: ActDepositSettle, Severity: SeverityToAct, LeaseID: l.ID, AssetID: l.AssetID, Since: *l.DepositDeadline})
			}
			// deposit_settle says what deposit_deadline would.
			about(mine(KindDepositDeadline))
			if len(v.Actions) == 0 {
				add(Anomaly{Kind: ActClose, Severity: SeverityToWatch, LeaseID: l.ID, AssetID: l.AssetID})
			}
		}
		return v
	}
	if a := f.Asset; a != nil {
		seen := map[string]bool{}
		for _, b := range a.Diagnostics {
			seen[b.Ref] = true
			add(Anomaly{Kind: ActDiagnosticMissing, Severity: SeverityToAct, AssetID: a.ID, Ref: b.Ref, Diagnostic: b.Ref})
		}
		about(func(x Anomaly) bool {
			// Its leases' arrears show on the asset too, one item per lease as
			// in the cockpit (Q-142).
			if x.Kind == KindPaymentOverdue {
				return x.AssetID == a.ID || slices.Contains(a.Leases, x.LeaseID)
			}
			return x.AssetID == a.ID && x.LeaseID == "" && (x.Kind == KindRegularisationDue ||
				(x.Kind == KindDiagnosticExpiring && !seen[x.Ref]))
		})
		// The reletting steps, in order: layout, rent, a photo, the listing,
		// then the lease to create (RENT-SPEC-023, Q-144).
		if r := a.Reletting; r != nil && !a.Let {
			if !r.Layout {
				add(Anomaly{Kind: ActLayout, Severity: SeverityToAct, AssetID: a.ID})
			}
			if !r.RentChecked {
				add(Anomaly{Kind: ActRentCheck, Severity: SeverityToAct, AssetID: a.ID, Ref: r.ListingID})
			}
			if r.Photos == 0 {
				add(Anomaly{Kind: ActPhotos, Severity: SeverityToAct, AssetID: a.ID})
			}
			if !r.ListingIssued {
				add(Anomaly{Kind: ActListing, Severity: SeverityToAct, AssetID: a.ID, Ref: r.ListingID})
			}
		}
		if !a.Let && !a.Draft {
			add(Anomaly{Kind: ActLeaseCreate, Severity: SeverityToAct, AssetID: a.ID})
		}
		if a.DraftWithoutLayout != "" {
			add(Anomaly{Kind: ActLayout, Severity: SeverityToAct, AssetID: a.ID, LeaseID: a.DraftWithoutLayout})
		}
	}
	return v
}
