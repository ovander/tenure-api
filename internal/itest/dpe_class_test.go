//go:build integration

package itest

import "testing"

const subDPE = "9102" // owner of the DPE class scenario (#381)

// TestAssetDPEClassFromDiagnostic: an asset's dpe_class is its DPE's class,
// never a class sent with the asset (owner decision, #381).
func TestAssetDPEClassFromDiagnostic(t *testing.T) {
	tok := token(t, subDPE)
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur DPE", "address": "4 rue de la Loge, Montpellier"}})
	type view struct {
		ID       string  `json:"id"`
		Version  int     `json:"version"`
		DPEClass *string `json:"dpe_class"`
	}
	class := func(v view) string {
		if v.DPEClass == nil {
			return ""
		}
		return *v.DPEClass
	}
	var a view
	r := call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "4 rue de la Loge, Montpellier",
		"surface_hundredths_m2": 3000, "dpe_class": "E"}})
	if r.Status != 201 {
		t.Fatalf("asset: %d %s", r.Status, r.Body)
	}
	r.json(t, &a)
	if class(a) != "" {
		t.Errorf("a class sent with the asset is returned: %q", class(a))
	}
	if n := superCount(t, `SELECT count(*) FROM assets WHERE id = $1 AND dpe_class IS NOT NULL`, a.ID); n != 0 {
		t.Error("a class sent with the asset is stored")
	}

	done := today().AddDays(-30).String()
	if r := call(t, "POST", "/assets/"+a.ID+"/diagnostics", req{tok: tok, body: map[string]any{"kind": "dpe", "done_on": done, "result": "C"}}); r.Status != 201 {
		t.Fatalf("DPE: %d %s", r.Status, r.Body)
	}
	call(t, "GET", "/assets/"+a.ID, req{tok: tok}).json(t, &a)
	if class(a) != "C" {
		t.Errorf("asset read: dpe_class %q, want the DPE's C", class(a))
	}
	var list struct{ Items []view }
	call(t, "GET", "/assets", req{tok: tok}).json(t, &list)
	if len(list.Items) != 1 || class(list.Items[0]) != "C" {
		t.Errorf("asset list: %+v, want the DPE's C", list.Items)
	}

	// An update sending another class neither stores nor returns it.
	r = call(t, "PUT", "/assets/"+a.ID, req{tok: tok, ifMatch: etag(a.Version), body: map[string]any{"kind": "apartment",
		"address": "4 rue de la Loge, Montpellier", "surface_hundredths_m2": 3000, "dpe_class": "G"}})
	if r.Status != 200 {
		t.Fatalf("update: %d %s", r.Status, r.Body)
	}
	r.json(t, &a)
	if class(a) != "C" {
		t.Errorf("update answer: dpe_class %q, want the DPE's C", class(a))
	}
	if n := superCount(t, `SELECT count(*) FROM assets WHERE id = $1 AND dpe_class IS NOT NULL`, a.ID); n != 0 {
		t.Error("a class sent on update is stored")
	}
}
