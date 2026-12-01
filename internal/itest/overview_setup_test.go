//go:build integration

package itest

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	subSetup   = "9994" // a new owner going through getting started (RENT-FE-001 §4c, Q-140)
	subSetupCo = "9995" // their co-owner
)

type setupView struct {
	Items []struct {
		Key      string `json:"key"`
		Done     bool   `json:"done"`
		Optional bool   `json:"optional"`
		LeaseID  string `json:"lease_id"`
		AssetID  string `json:"asset_id"`
		Ref      string `json:"ref"`
	} `json:"items"`
	Done     int  `json:"done"`
	Required int  `json:"required"`
	Complete bool `json:"complete"`
}

func (v setupView) done(key string) bool {
	for _, i := range v.Items {
		if i.Key == key {
			return i.Done
		}
	}
	return false
}

type nextView struct {
	Actions []struct {
		Kind    string `json:"kind"`
		LeaseID string `json:"lease_id"`
		AssetID string `json:"asset_id"`
		Ref     string `json:"ref"`
	} `json:"actions"`
	NextDate *struct {
		On   string `json:"on"`
		Kind string `json:"kind"`
	} `json:"next_date"`
}

func (v nextView) has(kind string) bool {
	for _, a := range v.Actions {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

// TestOverviewSetupNext walks a new owner through getting started and the
// next steps of their asset and lease (RENT-FE-001 §4c, Q-140): the profile,
// then an asset without its diagnostics (the asset's next steps), a draft
// starting soon that its blockers stop (in the month cockpit too), the
// diagnostics recorded, the lease activated without its entry inventory; a
// payment not applied reaches the cockpit; a co-owner reads the next steps
// but not the checklist; a bad query is refused and an unknown id is 404.
func TestOverviewSetupNext(t *testing.T) {
	tok := token(t, subSetup)
	getSetup := func() setupView {
		t.Helper()
		r := call(t, "GET", "/overview/setup", req{tok: tok})
		if r.Status != 200 {
			t.Fatalf("setup: %d %s", r.Status, r.Body)
		}
		var v setupView
		r.json(t, &v)
		return v
	}
	getNext := func(q string) nextView {
		t.Helper()
		r := call(t, "GET", "/overview/next?"+q, req{tok: tok})
		if r.Status != 200 {
			t.Fatalf("next %s: %d %s", q, r.Status, r.Body)
		}
		var v nextView
		r.json(t, &v)
		return v
	}
	if r := call(t, "GET", "/overview/setup", req{tok: tok}); r.Status != 403 {
		t.Errorf("no scope yet: %d", r.Status)
	}
	var owner, ten, a1, l1 idv
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur Débutant", "address": "8 rue D, Lyon"}}).json(t, &owner)
	v := getSetup()
	if !v.done("profile") || v.done("asset") || v.Required != 9 || v.Done != 1 || v.Complete {
		t.Fatalf("a profile only %+v", v)
	}
	for _, i := range v.Items {
		if i.Key == "bank" && (!i.Optional || i.Done) {
			t.Errorf("bank %+v", i)
		}
	}

	call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "8 rue D, Lyon"}}).json(t, &a1)
	v = getSetup()
	if !v.done("asset") || v.done("diagnostics") {
		t.Errorf("an asset without diagnostics %+v", v)
	}
	for _, i := range v.Items {
		if i.Key == "diagnostics" && (i.AssetID != a1.ID || i.Ref == "") {
			t.Errorf("diagnostics names the asset %+v", i)
		}
	}
	if n := getNext("asset_id=" + a1.ID); !n.has("diagnostic_missing") || !n.has("lease_create") {
		t.Errorf("a vacant asset without diagnostics %+v", n)
	}

	call(t, "POST", "/tenants", req{tok: tok, body: map[string]any{"names": []string{"Noé Exemple"}, "email": "noe@example.test"}}).json(t, &ten)
	start := today().AddDays(10)
	r := call(t, "POST", "/leases", req{tok: tok, body: map[string]any{"kind": "unfurnished", "asset_ids": []string{a1.ID},
		"tenants": []map[string]any{{"tenant_id": ten.ID}}, "start_on": start.String(), "term_months": 36, "rent_cents": 70000,
		"provision_cents": 5000, "due_day": 5, "irl_ref_quarter": "2025-Q2", "irl_ref_value": 14500, "revision_month": int(start.Month)}})
	if r.Status != 201 {
		t.Fatalf("lease: %d %s", r.Status, r.Body)
	}
	r.json(t, &l1)
	v = getSetup()
	if !v.done("lease") || v.done("ready") || v.done("contract") || v.done("activation") {
		t.Errorf("a draft blocked %+v", v)
	}
	n := getNext("lease_id=" + l1.ID)
	if len(n.Actions) == 0 || n.Actions[0].Kind != "blocker" || !n.has("contract_generate") || n.has("lease_blocked") {
		t.Errorf("the draft's next steps %+v", n)
	}
	if n := getNext("asset_id=" + a1.ID); !n.has("layout") || n.has("lease_create") {
		t.Errorf("a draft of an asset without a layout, no other lease to create (#356) %+v", n)
	}
	var m overviewView
	call(t, "GET", "/overview/month", req{tok: tok}).json(t, &m)
	if !m.has("lease_blocked", l1.ID, "") {
		t.Errorf("a draft starting in ten days, blocked, reaches the cockpit %+v", m.Anomalies)
	}

	recordDiagnostics(t, tok, a1.ID)
	if v = getSetup(); !v.done("diagnostics") {
		t.Errorf("diagnostics recorded %+v", v)
	}

	// Activated without its entry inventory: the next step is the cockpit's.
	superExec(t, `UPDATE leases SET state = 'active', start_on = current_date - 5 WHERE id = $1`, l1.ID)
	v = getSetup()
	if !v.done("activation") || !v.done("ready") || !v.done("contract") || v.done("rent_call") {
		t.Errorf("activated %+v", v)
	}
	if n := getNext("lease_id=" + l1.ID); !n.has("inventory_missing") || n.has("activate") {
		t.Errorf("an active lease without its entry %+v", n)
	}
	if n := getNext("asset_id=" + a1.ID); n.has("lease_create") || n.has("diagnostic_missing") {
		t.Errorf("a let asset with its diagnostics %+v", n)
	}
	// A box attached to that flat at its address: the flat's ERP covers it
	// once it is let with the flat, on the box's next steps and on the
	// checklist too; before, it still needs its own (#360, Graphify on #361).
	var bx idv
	call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "box", "address": "8 Rue D,  Lyon", "lot": "b1",
		"parent_asset_id": a1.ID}}).json(t, &bx)
	if n := getNext("asset_id=" + bx.ID); !n.has("diagnostic_missing") {
		t.Errorf("an attached box not let with its flat needs its ERP %+v", n)
	}
	if v = getSetup(); v.done("diagnostics") {
		t.Errorf("the checklist of an attached box not let with its flat %+v", v)
	}
	superExec(t, `INSERT INTO lease_assets (lease_id, asset_id, owner_id) VALUES ($1, $2, $3)`, l1.ID, bx.ID, owner.ID)
	if n := getNext("asset_id=" + bx.ID); n.has("diagnostic_missing") {
		t.Errorf("an attached box let with its flat, which has its ERP %+v", n)
	}
	if v = getSetup(); !v.done("diagnostics") {
		t.Errorf("the checklist of an attached box let with its flat %+v", v)
	}

	// A payment not applied to any rent call.
	if r := call(t, "POST", "/payments", req{tok: tok, body: map[string]any{"lease_id": l1.ID, "paid_on": today().String(),
		"amount_cents": 12000, "method": "transfer"}}); r.Status != 201 {
		t.Fatalf("payment: %d %s", r.Status, r.Body)
	}
	m = overviewView{}
	call(t, "GET", "/overview/month", req{tok: tok}).json(t, &m)
	found := false
	for _, a := range m.Anomalies {
		if a.Kind == "payment_unmatched" && a.LeaseID == l1.ID && a.AmountCents == 12000 {
			found = true
		}
	}
	if !found || m.has("lease_blocked", l1.ID, "") {
		t.Errorf("a payment not applied %+v", m.Anomalies)
	}
	if n := getNext("lease_id=" + l1.ID); !n.has("payment_unmatched") {
		t.Errorf("the lease's next steps list it %+v", n)
	}

	// A co-owner reads the next steps, not the checklist.
	superExec(t, `INSERT INTO owner_grants (id, owner_id, grantee_sub, role, granted_at, created_by, updated_at, updated_by)
		VALUES ($1, $2, $3, 'co_owner', $4, 'itest', $4, 'itest')`, uuid.Must(uuid.NewV7()), owner.ID, subSetupCo, time.Now().UTC())
	co := token(t, subSetupCo)
	if r := call(t, "GET", "/overview/setup", req{tok: co, scope: owner.ID}); r.Status != 403 {
		t.Errorf("a co-owner's checklist: %d", r.Status)
	}
	if r := call(t, "GET", "/overview/next?lease_id="+l1.ID, req{tok: co, scope: owner.ID}); r.Status != 200 {
		t.Errorf("a co-owner's next steps: %d %s", r.Status, r.Body)
	}

	for q, want := range map[string]int{
		"": 400,
		"lease_id=" + l1.ID + "&asset_id=" + a1.ID: 400,
		"lease_id=nope":                400,
		"lease_id=" + uuid.NewString(): 404,
		"asset_id=" + uuid.NewString(): 404,
	} {
		if r := call(t, "GET", "/overview/next?"+q, req{tok: tok}); r.Status != want {
			t.Errorf("next?%s: %d, want %d", q, r.Status, want)
		}
	}
	// Another owner's lease is not found.
	if r := call(t, "GET", "/overview/next?lease_id="+l1.ID, req{tok: token(t, subOverviewX)}); r.Status != 404 && r.Status != 403 {
		t.Errorf("another owner: %d", r.Status)
	}
}
