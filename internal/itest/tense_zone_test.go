//go:build integration

package itest

import (
	"strings"
	"testing"
)

const (
	subZ = "9101" // owner of the zone tendue scenario (Q-102)
)

// TestTenseZone: a dwelling in a zone tendue without a rent ceiling (a
// Baillargues flat) is accepted without a ceiling zone, and a new lease on it
// may not exceed the previous rent revised by IRL; a rent-ceiling asset is
// always returned as tense.
func TestTenseZone(t *testing.T) {
	tok := token(t, subZ)
	var flat, controlled, tenant, first idv
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur Z", "address": "1 place de la Comédie, Montpellier"}})

	var asset struct {
		TenseZone      bool `json:"tense_zone"`
		ControlledZone bool `json:"controlled_zone"`
	}
	r := call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "3 rue du Fort, Baillargues",
		"surface_hundredths_m2": 4000, "tense_zone": true}})
	if r.Status != 201 {
		t.Fatalf("tense asset: %d %s", r.Status, r.Body)
	}
	r.json(t, &flat)
	r.json(t, &asset)
	if !asset.TenseZone || asset.ControlledZone {
		t.Errorf("tense asset read back as %+v", asset)
	}

	r = call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "2 rue Foch, Montpellier",
		"surface_hundredths_m2": 4000, "controlled_zone": true, "rent_control_zone": "Z1", "rent_control_category": "T2"}})
	if r.Status != 201 {
		t.Fatalf("controlled asset: %d %s", r.Status, r.Body)
	}
	r.json(t, &controlled)
	call(t, "GET", "/assets/"+controlled.ID, req{tok: tok}).json(t, &asset)
	if !asset.TenseZone || !asset.ControlledZone {
		t.Errorf("a rent-ceiling asset must read as tense: %+v", asset)
	}

	call(t, "POST", "/tenants", req{tok: tok, body: map[string]any{"names": []string{"Lucie Fabre"}, "email": "lucie.fabre@example.test"}}).json(t, &tenant)
	lease := func(start string, rent int) resp {
		return call(t, "POST", "/leases", req{tok: tok, body: map[string]any{"kind": "unfurnished", "asset_ids": []string{flat.ID},
			"tenants": []map[string]any{{"tenant_id": tenant.ID}}, "start_on": start, "term_months": 36, "rent_cents": rent,
			"provision_cents": 5000, "deposit_cents": rent, "due_day": 5, "irl_ref_quarter": "2024-Q4", "irl_ref_value": 14464, "revision_month": 3}})
	}
	r = call(t, "POST", "/leases", req{tok: tok, body: map[string]any{"kind": "unfurnished", "asset_ids": []string{flat.ID},
		"tenants": []map[string]any{{"tenant_id": tenant.ID}}, "start_on": "2025-03-01", "term_months": 36, "rent_cents": 60000,
		"provision_cents": 5000, "deposit_cents": 60000, "due_day": 5, "irl_ref_quarter": "2024-Q4", "irl_ref_value": 14464, "revision_month": 3,
		"no_recent_tenant": true}})
	if r.Status != 201 {
		t.Fatalf("first lease: %d %s", r.Status, r.Body)
	}
	r.json(t, &first)
	readyToActivate(t, tok, first.ID)
	if r := call(t, "POST", "/leases/"+first.ID+"/transitions", req{tok: tok, body: map[string]any{"action": "activate"}}); r.Status != 200 {
		t.Fatalf("activate: %d %s", r.Status, r.Body)
	}

	// The relocation check needs the latest IRL of the previous lease's
	// quarter. irl.fetch fills that cache in the billing scenario; triggering
	// it here would issue that scenario's revision notices, so the test INSEE
	// value is cached directly (the job inserts with ON CONFLICT DO NOTHING).
	if _, err := env.super.Exec(`INSERT INTO irl_index (quarter, value, published_on) VALUES ('2024-Q4', 14464, '2025-01-15') ON CONFLICT (quarter) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if r := lease("2026-09-01", 90000); r.Status != 422 || !strings.Contains(string(r.Body), "lease/relocation-rule-exceeded") {
		t.Errorf("a new lease above the previous rent revised by IRL: %d %s", r.Status, r.Body)
	}
	if r := lease("2026-09-01", 60000); r.Status != 201 {
		t.Errorf("a new lease at the previous rent: %d %s", r.Status, r.Body)
	}
	t.Run("previous tenant managed elsewhere", func(t *testing.T) { previousRentDeclared(t, tok, tenant.ID) })
}

// previousRentDeclared: a first lease in Tenure of a dwelling in a zone
// tendue cannot be generated until the owner gives the previous tenant's
// rent or declares no tenant in the last 18 months (owner decision, #364);
// a declared rent caps the new one, unless an exemption is recorded.
func previousRentDeclared(t *testing.T, tok, tenantID string) {
	var flat, draft idv
	call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "5 rue du Fort, Baillargues",
		"surface_hundredths_m2": 3500, "tense_zone": true}}).json(t, &flat)
	body := map[string]any{"kind": "unfurnished", "asset_ids": []string{flat.ID},
		"tenants": []map[string]any{{"tenant_id": tenantID}}, "start_on": today().AddDays(10).String(), "term_months": 36, "rent_cents": 70000,
		"provision_cents": 5000, "deposit_cents": 70000, "due_day": 5, "irl_ref_quarter": "2025-Q2", "irl_ref_value": 14668, "revision_month": 3}
	r := call(t, "POST", "/leases", req{tok: tok, body: body})
	if r.Status != 201 {
		t.Fatalf("a draft without the previous rent: %d %s", r.Status, r.Body)
	}
	r.json(t, &draft)
	recordDiagnostics(t, tok, flat.ID)
	blocked := func() bool {
		t.Helper()
		var b struct {
			Generation []struct{ Type string } `json:"generation"`
		}
		call(t, "GET", "/leases/"+draft.ID+"/blockers", req{tok: tok}).json(t, &b)
		for _, g := range b.Generation {
			if g.Type == "lease/relocation-previous-rent-unknown" {
				return true
			}
		}
		return false
	}
	if !blocked() {
		t.Error("a first lease in a zone tendue, previous rent unknown, is not blocked")
	}
	if r := call(t, "POST", "/leases/"+draft.ID+"/contract", req{tok: tok}); r.Status != 422 {
		t.Errorf("contract generated without the previous rent: %d %s", r.Status, r.Body)
	}
	put := func(extra map[string]any) resp {
		t.Helper()
		var cur struct {
			Version int `json:"version"`
		}
		call(t, "GET", "/leases/"+draft.ID, req{tok: tok}).json(t, &cur)
		b := map[string]any{}
		for k, v := range body {
			b[k] = v
		}
		for k, v := range extra {
			b[k] = v
		}
		return call(t, "PUT", "/leases/"+draft.ID, req{tok: tok, ifMatch: etag(cur.Version), body: b})
	}
	if r := put(map[string]any{"previous_rent_cents": 65000}); r.Status != 422 || !strings.Contains(string(r.Body), "lease/relocation-rule-exceeded") {
		t.Errorf("a rent above the declared previous rent: %d %s", r.Status, r.Body)
	}
	if r := put(map[string]any{"previous_rent_cents": 65000, "no_recent_tenant": true}); r.Status != 422 {
		t.Errorf("a previous rent and no recent tenant together: %d %s", r.Status, r.Body)
	}
	if r := put(map[string]any{"previous_rent_cents": 70000}); r.Status != 200 {
		t.Fatalf("the previous rent declared: %d %s", r.Status, r.Body)
	}
	var got struct {
		PreviousRentCents *int64 `json:"previous_rent_cents"`
	}
	call(t, "GET", "/leases/"+draft.ID, req{tok: tok}).json(t, &got)
	if got.PreviousRentCents == nil || *got.PreviousRentCents != 70000 || blocked() {
		t.Errorf("the previous rent declared, read back %+v, blocked %v", got, blocked())
	}
	if r := put(map[string]any{"no_recent_tenant": true}); r.Status != 200 || blocked() {
		t.Errorf("no tenant in the last 18 months: %d %s", r.Status, r.Body)
	}

	// A previous lease in Tenure decides by its own dates, whatever is
	// declared: ended longer ago than the vacancy of rent_control.previous_rent,
	// it caps nothing; ended more recently, it caps the new rent even with
	// no_recent_tenant (Graphify, #365).
	var old, other idv
	call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "7 rue du Fort, Baillargues",
		"surface_hundredths_m2": 3500, "tense_zone": true}}).json(t, &old)
	prev := map[string]any{"kind": "unfurnished", "asset_ids": []string{old.ID}, "tenants": []map[string]any{{"tenant_id": tenantID}},
		"start_on": "2024-01-01", "term_months": 36, "rent_cents": 50000, "provision_cents": 5000, "deposit_cents": 50000, "due_day": 5,
		"irl_ref_quarter": "2024-Q4", "irl_ref_value": 14464, "revision_month": 3, "no_recent_tenant": true}
	if r := call(t, "POST", "/leases", req{tok: tok, body: prev}); r.Status != 201 {
		t.Fatalf("an old lease: %d %s", r.Status, r.Body)
	} else {
		r.json(t, &other)
	}
	superExec(t, `UPDATE leases SET state = 'ended', end_on = current_date - 800 WHERE id = $1`, other.ID)
	next := map[string]any{"kind": "unfurnished", "asset_ids": []string{old.ID}, "tenants": []map[string]any{{"tenant_id": tenantID}},
		"start_on": today().AddDays(10).String(), "term_months": 36, "rent_cents": 90000, "provision_cents": 5000, "deposit_cents": 90000,
		"due_day": 5, "irl_ref_quarter": "2024-Q4", "irl_ref_value": 14464, "revision_month": 3}
	var nl idv
	if r := call(t, "POST", "/leases", req{tok: tok, body: next}); r.Status != 201 {
		t.Errorf("a new lease after a vacancy longer than the decree's: %d %s", r.Status, r.Body)
	} else {
		r.json(t, &nl)
		superExec(t, `DELETE FROM lease_tenants WHERE lease_id = $1`, nl.ID)
		superExec(t, `DELETE FROM lease_assets WHERE lease_id = $1`, nl.ID)
		superExec(t, `DELETE FROM leases WHERE id = $1`, nl.ID)
	}
	superExec(t, `UPDATE leases SET end_on = current_date - 60 WHERE id = $1`, other.ID)
	next["no_recent_tenant"] = true
	if r := call(t, "POST", "/leases", req{tok: tok, body: next}); r.Status != 422 || !strings.Contains(string(r.Body), "lease/relocation-rule-exceeded") {
		t.Errorf("a previous lease ended recently caps the rent whatever is declared: %d %s", r.Status, r.Body)
	}
}
