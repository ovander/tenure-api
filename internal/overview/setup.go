package overview

// Setup item keys, in the checklist's order (RENT-FE-001 §4c, Q-140).
const (
	ItemProfile        = "profile"
	ItemAsset          = "asset"
	ItemDiagnostics    = "diagnostics"
	ItemLease          = "lease"
	ItemReady          = "ready"
	ItemContract       = "contract"
	ItemEntryInventory = "entry_inventory"
	ItemActivation     = "activation"
	ItemRentCall       = "rent_call"
	ItemAssociates     = "associates"
	ItemBank           = "bank"
)

// Blocker types the checklist reads from a draft's activation blockers
// (lease.TypeContractMissing, TypeContractNotSigned, TypeEntryInventoryMissing).
const (
	typeContractMissing   = "lease/contract-missing"
	typeContractNotSigned = "lease/contract-not-signed"
	typeEntryMissing      = "lease/entry-inventory-missing"
)

// Draft is a draft lease and the types of what blocks it, in the blockers'
// order.
type Draft struct {
	ID         string      `json:"id"`
	AssetID    string      `json:"asset_id,omitempty"`
	Generation []BlockerOf `json:"generation,omitempty"`
	Activation []BlockerOf `json:"activation,omitempty"`
}

// BlockerOf is a blocker's type and the asset it is about, if any.
type BlockerOf struct {
	Type    string `json:"type"`
	AssetID string `json:"asset_id,omitempty"`
	Ref     string `json:"ref,omitempty"`
}

// SetupFacts is what Setup reads.
type SetupFacts struct {
	ProfileComplete bool     `json:"profile_complete,omitempty"`
	Assets          []string `json:"assets,omitempty"`
	// MissingDiagnostics are the assets' diagnostic blockers (missing,
	// expired, DPE class), in the assets' order.
	MissingDiagnostics []BlockerOf `json:"missing_diagnostics,omitempty"`
	// Leases counts the leases with a tenant, any state.
	Leases    int     `json:"leases"`
	Drafts    []Draft `json:"drafts,omitempty"`
	Activated bool    `json:"activated,omitempty"`
	RentCall  bool    `json:"rent_call,omitempty"`
	Bank      bool    `json:"bank,omitempty"`
	// SCI says the scope is an SCI's; Associates that its register makes
	// up its capital.
	SCI        bool `json:"sci,omitempty"`
	Associates bool `json:"associates,omitempty"`
}

// Item is one item of the checklist: whether it is done, and the first
// asset or lease concerned with what is missing (Ref) while it is not.
type Item struct {
	Key      string `json:"key" enums:"profile,asset,diagnostics,lease,ready,contract,entry_inventory,activation,rent_call,associates,bank"`
	Done     bool   `json:"done"`
	Optional bool   `json:"optional,omitempty"`
	LeaseID  string `json:"lease_id,omitempty"`
	AssetID  string `json:"asset_id,omitempty"`
	// Ref is the type of what is missing (a blocker's type); Diagnostic
	// the diagnostic kind it is about, for the diagnostics item.
	Ref        string `json:"ref,omitempty"`
	Diagnostic string `json:"diagnostic,omitempty" enums:"dpe,erp,electricity,gas,lead,asbestos"`
}

// SetupView is the getting-started checklist and its progress: the
// required items done, their number, and whether all are.
type SetupView struct {
	Items    []Item `json:"items"`
	Done     int    `json:"done"`
	Required int    `json:"required"`
	Complete bool   `json:"complete"`
}

// firstDraft returns the first draft (by start) with a blocker kept by
// keep, and that blocker.
func firstDraft(ds []Draft, activation bool, keep func(string) bool) (Draft, BlockerOf, bool) {
	for _, d := range ds {
		bs := d.Generation
		if activation {
			bs = d.Activation
		}
		for _, b := range bs {
			if keep(b.Type) {
				return d, b, true
			}
		}
	}
	return Draft{}, BlockerOf{}, false
}

// Setup returns the checklist (RENT-FE-001 §4c): nine required items in the
// order a lease is set up, the associates for an SCI, the bank optional.
// An item about leases is done only once a lease exists and no draft has
// what it checks.
func Setup(f SetupFacts) SetupView {
	// Room for every item, so a pointer item returns stays valid.
	items := make([]Item, 0, 11)
	item := func(key string, done bool) *Item {
		items = append(items, Item{Key: key, Done: done})
		return &items[len(items)-1]
	}
	// The checklist is the first set-up: once a lease is activated and
	// billed, a later asset or draft is the cockpit's (lease_blocked) and its
	// hub's next steps, and the lease items stay done (Q-140).
	started := f.Activated && f.RentCall
	item(ItemProfile, f.ProfileComplete)
	item(ItemAsset, len(f.Assets) > 0)
	it := item(ItemDiagnostics, started || (len(f.Assets) > 0 && len(f.MissingDiagnostics) == 0))
	if !it.Done && len(f.MissingDiagnostics) > 0 {
		b := f.MissingDiagnostics[0]
		it.AssetID, it.Ref, it.Diagnostic = b.AssetID, b.Type, b.Ref
	}
	item(ItemLease, f.Leases > 0)
	draftItem := func(key string, activation bool, keep func(string) bool) {
		d, b, found := firstDraft(f.Drafts, activation, keep)
		it := item(key, started || (f.Leases > 0 && !found))
		if !it.Done && found {
			it.LeaseID, it.AssetID, it.Ref = d.ID, d.AssetID, b.Type
		}
	}
	draftItem(ItemReady, false, func(string) bool { return true })
	draftItem(ItemContract, true, func(t string) bool { return t == typeContractMissing || t == typeContractNotSigned })
	draftItem(ItemEntryInventory, true, func(t string) bool { return t == typeEntryMissing })
	it = item(ItemActivation, f.Activated)
	if !it.Done && len(f.Drafts) > 0 {
		it.LeaseID, it.AssetID = f.Drafts[0].ID, f.Drafts[0].AssetID
	}
	item(ItemRentCall, f.RentCall)
	if f.SCI {
		item(ItemAssociates, f.Associates)
	}
	bank := item(ItemBank, f.Bank)
	bank.Optional = true
	v := SetupView{Items: items}
	for _, i := range items {
		if i.Optional {
			continue
		}
		v.Required++
		if i.Done {
			v.Done++
		}
	}
	v.Complete = v.Done == v.Required
	return v
}
