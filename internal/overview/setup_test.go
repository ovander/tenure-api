package overview

import "testing"

func keys(v SetupView) map[string]Item {
	out := map[string]Item{}
	for _, i := range v.Items {
		out[i.Key] = i
	}
	return out
}

func TestSetupEmptyScope(t *testing.T) {
	v := Setup(SetupFacts{})
	want := []string{ItemProfile, ItemAsset, ItemDiagnostics, ItemLease, ItemReady, ItemContract, ItemEntryInventory, ItemActivation, ItemRentCall, ItemBank}
	if len(v.Items) != len(want) {
		t.Fatalf("%+v", v.Items)
	}
	for i, k := range want {
		if v.Items[i].Key != k || v.Items[i].Done {
			t.Errorf("%d: %+v, want %s to do", i, v.Items[i], k)
		}
	}
	if v.Required != 9 || v.Done != 0 || v.Complete || !v.Items[9].Optional {
		t.Errorf("progress %+v", v)
	}
}

func TestSetupItems(t *testing.T) {
	// ready is a scope set up but for its first activation and rent call, so
	// that the lease items still read the drafts.
	ready := SetupFacts{ProfileComplete: true, Assets: []string{"A1"}, Leases: 1}
	for _, c := range []struct {
		name string
		mod  func(*SetupFacts)
		key  string
		done bool
		ref  string
	}{
		{"profile", func(f *SetupFacts) { f.ProfileComplete = false }, ItemProfile, false, ""},
		{"a diagnostic missing", func(f *SetupFacts) {
			f.MissingDiagnostics = []BlockerOf{{Type: "lease/diagnostic-missing", AssetID: "A1", Ref: "dpe"}}
		}, ItemDiagnostics, false, "lease/diagnostic-missing"},
		{"diagnostics without an asset", func(f *SetupFacts) { f.Assets = nil }, ItemDiagnostics, false, ""},
		{"a draft with a generation blocker", func(f *SetupFacts) {
			f.Drafts = []Draft{{ID: "L2", Generation: []BlockerOf{{Type: "lease/deposit-above-cap"}}}}
		}, ItemReady, false, "lease/deposit-above-cap"},
		{"a draft without its contract", func(f *SetupFacts) {
			f.Drafts = []Draft{{ID: "L2", Activation: []BlockerOf{{Type: typeContractMissing}, {Type: typeEntryMissing}}}}
		}, ItemContract, false, typeContractMissing},
		{"a draft without its entry inventory", func(f *SetupFacts) {
			f.Drafts = []Draft{{ID: "L2", Activation: []BlockerOf{{Type: typeEntryMissing}}}}
		}, ItemEntryInventory, false, typeEntryMissing},
		{"a draft with only its entry missing is ready and has its contract", func(f *SetupFacts) {
			f.Drafts = []Draft{{ID: "L2", Activation: []BlockerOf{{Type: typeEntryMissing}}}}
		}, ItemContract, true, ""},
		{"no lease: the lease items are not done", func(f *SetupFacts) { f.Leases = 0 }, ItemReady, false, ""},
		{"not activated", func(f *SetupFacts) { f.Drafts = []Draft{{ID: "L2"}} }, ItemActivation, false, ""},
		{"no rent call", func(f *SetupFacts) {}, ItemRentCall, false, ""},
		{"once started, a later draft leaves the lease items done", func(f *SetupFacts) {
			f.Activated, f.RentCall = true, true
			f.Drafts = []Draft{{ID: "L2", Generation: []BlockerOf{{Type: "lease/deposit-above-cap"}}, Activation: []BlockerOf{{Type: typeContractMissing}}}}
		}, ItemReady, true, ""},
		{"once started, a later asset's diagnostics leave the item done", func(f *SetupFacts) {
			f.Activated, f.RentCall = true, true
			f.MissingDiagnostics = []BlockerOf{{Type: "lease/diagnostic-missing", AssetID: "A2", Ref: "erp"}}
		}, ItemDiagnostics, true, ""},
		{"an SCI's register incomplete", func(f *SetupFacts) { f.SCI = true }, ItemAssociates, false, ""},
		{"an SCI's register complete", func(f *SetupFacts) { f.SCI, f.Associates = true, true }, ItemAssociates, true, ""},
	} {
		f := ready
		c.mod(&f)
		it, ok := keys(Setup(f))[c.key]
		if !ok || it.Done != c.done || it.Ref != c.ref {
			t.Errorf("%s: %+v (present %v), want done %v ref %q", c.name, it, ok, c.done, c.ref)
		}
	}
	d := ready
	d.MissingDiagnostics = []BlockerOf{{Type: "lease/diagnostic-expired", AssetID: "A1", Ref: "erp"}}
	if it := keys(Setup(d))[ItemDiagnostics]; it.Ref != "lease/diagnostic-expired" || it.Diagnostic != "erp" || it.AssetID != "A1" {
		t.Errorf("ref is the blocker's type, diagnostic its kind, as for the lease items: %+v", it)
	}
	started := ready
	started.Activated, started.RentCall = true, true
	started.MissingDiagnostics = []BlockerOf{{Type: "lease/diagnostic-missing", AssetID: "A2", Ref: "erp"}}
	started.Drafts = []Draft{{ID: "L2", Activation: []BlockerOf{{Type: typeEntryMissing}}}}
	v := Setup(started)
	if !v.Complete || v.Done != 9 || keys(v)[ItemBank].Done {
		t.Errorf("complete without the optional bank: %+v", v)
	}
	sci := started
	sci.SCI = true
	if v := Setup(sci); v.Complete || v.Required != 10 {
		t.Errorf("an SCI needs its register: %+v", v)
	}
}

func TestSetupNamesTheFirstConcerned(t *testing.T) {
	f := SetupFacts{Leases: 2, Drafts: []Draft{{ID: "L1", AssetID: "A1"}, {ID: "L2", AssetID: "A2", Generation: []BlockerOf{{Type: "lease/owner-profile-incomplete"}}}}}
	it := keys(Setup(f))[ItemReady]
	if it.LeaseID != "L2" || it.AssetID != "A2" {
		t.Errorf("ready names the first draft blocked: %+v", it)
	}
	if a := keys(Setup(f))[ItemActivation]; a.LeaseID != "L1" {
		t.Errorf("activation names the first draft: %+v", a)
	}
}
