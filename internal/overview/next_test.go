package overview

import "testing"

func actionKinds(v NextView) []string {
	out := []string{}
	for _, a := range v.Actions {
		out = append(out, a.Kind)
	}
	return out
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestNextLease(t *testing.T) {
	today := d("2026-11-15")
	end := d("2026-12-31")
	deadline := d("2027-01-31")
	mine := Anomaly{Kind: KindPaymentOverdue, Severity: SeverityToAct, LeaseID: "L1", Since: d("2026-11-05")}
	other := Anomaly{Kind: KindPaymentOverdue, Severity: SeverityToAct, LeaseID: "L9", Since: d("2026-11-05")}
	blocked := Anomaly{Kind: KindLeaseBlocked, Severity: SeverityToAct, LeaseID: "L1", Since: today}
	dep := Anomaly{Kind: KindDepositDeadline, Severity: SeverityToWatch, LeaseID: "L1", Since: deadline}
	for _, c := range []struct {
		name string
		l    NextLease
		an   []Anomaly
		want []string
	}{
		{"a draft blocked, its contract to generate", NextLease{ID: "L1", State: "draft",
			Generation: []BlockerOf{{Type: "lease/deposit-above-cap"}},
			Activation: []BlockerOf{{Type: typeContractMissing}, {Type: typeEntryMissing}}},
			[]Anomaly{blocked, other}, []string{ActBlocker, ActContractGenerate, ActBlocker, ActActivate}},
		{"a draft whose contract is to upload signed", NextLease{ID: "L1", State: "draft", Activation: []BlockerOf{{Type: typeContractNotSigned}}},
			nil, []string{ActContractUpload, ActActivate}},
		{"a draft ready", NextLease{ID: "L1", State: "draft"}, nil, []string{ActActivate}},
		{"an active lease: its anomalies only", NextLease{ID: "L1", State: "active"}, []Anomaly{mine, other}, []string{KindPaymentOverdue}},
		{"an active lease with nothing", NextLease{ID: "L1", State: "active"}, []Anomaly{other}, []string{}},
		{"under notice, the exit to plan", NextLease{ID: "L1", State: "notice", EndOn: &end}, []Anomaly{mine}, []string{ActExitInventory, KindPaymentOverdue}},
		{"under notice, the exit issued", NextLease{ID: "L1", State: "notice", EndOn: &end, ExitIssued: true}, nil, []string{}},
		{"ended, the deposit to settle", NextLease{ID: "L1", State: "ended", ExitIssued: true, DepositDeadline: &deadline}, []Anomaly{dep, mine},
			[]string{ActDepositSettle, KindPaymentOverdue}},
		{"ended without its exit", NextLease{ID: "L1", State: "ended"}, nil, []string{ActExitInventory}},
		{"ended, settled, nothing left", NextLease{ID: "L1", State: "ended", ExitIssued: true}, nil, []string{ActClose}},
		{"closed", NextLease{ID: "L1", State: "closed"}, []Anomaly{other}, []string{}},
	} {
		l := c.l
		v := Next(NextFacts{Today: today, Lease: &l, Anomalies: c.an})
		if got := actionKinds(v); !same(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	v := Next(NextFacts{Today: today, Lease: &NextLease{ID: "L1", State: "notice", EndOn: &end}})
	if v.Actions[0].Since != end || v.Actions[0].Days >= 0 || v.Actions[0].Severity != SeverityToAct {
		t.Errorf("the exit before the end of the notice %+v", v.Actions[0])
	}
	if a := Next(NextFacts{Today: today, Lease: &NextLease{ID: "L1", State: "draft"}}).Actions[0]; a.Since != today || a.Days != 0 || a.Severity != SeverityToAct {
		t.Errorf("an undated step is today's, the activation to act once nothing blocks %+v", a)
	}
	blockedDraft := Next(NextFacts{Today: today, Lease: &NextLease{ID: "L1", State: "draft",
		Generation: []BlockerOf{{Type: "lease/diagnostic-missing", AssetID: "A1", Ref: "erp"}}}})
	if b, a := blockedDraft.Actions[0], blockedDraft.Actions[1]; b.Diagnostic != "erp" || b.AssetID != "A1" || a.Kind != ActActivate || a.Severity != SeverityToWatch {
		t.Errorf("a diagnostic blocker names its kind, the activation waits %+v", blockedDraft.Actions)
	}
}

func TestNextAsset(t *testing.T) {
	today := d("2026-11-15")
	reg := Anomaly{Kind: KindRegularisationDue, Severity: SeverityToAct, AssetID: "A1", Ref: "2025", Since: d("2025-12-31")}
	exp := Anomaly{Kind: KindDiagnosticExpiring, Severity: SeverityToWatch, AssetID: "A1", Ref: "erp", Since: d("2026-12-01")}
	dup := Anomaly{Kind: KindDiagnosticExpiring, Severity: SeverityToWatch, AssetID: "A1", Ref: "dpe", Since: d("2026-12-01")}
	leaseOf := Anomaly{Kind: KindPaymentOverdue, Severity: SeverityToAct, AssetID: "A1", LeaseID: "L1", Since: d("2026-11-05")}
	leaseIRL := Anomaly{Kind: KindIRLRevisionDue, Severity: SeverityToAct, AssetID: "A1", LeaseID: "L1", Since: d("2026-10-20")}
	for _, c := range []struct {
		name string
		a    NextAsset
		an   []Anomaly
		want []string
	}{
		{"vacant, a DPE missing", NextAsset{ID: "A1", Diagnostics: []BlockerOf{{Ref: "dpe"}}}, nil, []string{ActDiagnosticMissing, ActLeaseCreate}},
		// Its lease's arrears, as one item (Q-142); its lease's other anomalies stay on the lease.
		{"let, its regularisation, an expiry and its lease's arrears", NextAsset{ID: "A1", Let: true},
			[]Anomaly{reg, exp, leaseOf, leaseIRL}, []string{KindRegularisationDue, KindDiagnosticExpiring, KindPaymentOverdue}},
		{"an expiry already a missing diagnostic", NextAsset{ID: "A1", Let: true, Diagnostics: []BlockerOf{{Ref: "dpe"}}}, []Anomaly{dup},
			[]string{ActDiagnosticMissing}},
		{"a draft without a layout", NextAsset{ID: "A1", Draft: true, DraftWithoutLayout: "L2"}, nil, []string{ActLayout}},
		// A draft in preparation: its own steps, not another lease.
		{"a draft with its layout", NextAsset{ID: "A1", Draft: true}, nil, nil},
		// A lease filed under its apartment A1 also covers its box A2: the
		// box shows the lease's arrears too (Graphify, #295).
		{"a box of a lease in arrears filed under its apartment", NextAsset{ID: "A2", Let: true, Leases: []string{"L1"}},
			[]Anomaly{leaseOf, leaseIRL}, []string{KindPaymentOverdue}},
		{"let, nothing to do", NextAsset{ID: "A1", Let: true}, nil, []string{}},
		// The reletting steps of a vacant asset, in order (RENT-SPEC-023, Q-144).
		{"vacant, nothing done yet", NextAsset{ID: "A1", Diagnostics: []BlockerOf{{Ref: "dpe"}}, Reletting: &RelettingFacts{}}, nil,
			[]string{ActDiagnosticMissing, ActLayout, ActRentCheck, ActPhotos, ActListing, ActLeaseCreate}},
		{"vacant, layout and rent done", NextAsset{ID: "A1", Reletting: &RelettingFacts{Layout: true, RentChecked: true}}, nil,
			[]string{ActPhotos, ActListing, ActLeaseCreate}},
		{"vacant, listing issued", NextAsset{ID: "A1", Reletting: &RelettingFacts{Layout: true, RentChecked: true, Photos: 3, ListingIssued: true}}, nil,
			[]string{ActLeaseCreate}},
		{"let, no reletting even with its facts", NextAsset{ID: "A1", Let: true, Reletting: &RelettingFacts{}}, nil, []string{}},
	} {
		a := c.a
		if got := actionKinds(Next(NextFacts{Today: today, Asset: &a, Anomalies: c.an})); !same(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	nd := &DateItem{On: d("2027-01-15"), Kind: "insurance_certificate"}
	if v := Next(NextFacts{Today: today, Asset: &NextAsset{ID: "A1", Let: true}, NextDate: nd}); v.NextDate != nd || len(v.Actions) != 0 {
		t.Errorf("the next date %+v", v)
	}
}
