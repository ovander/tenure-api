//go:build integration

package itest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	subListing  = "9988" // owner of the listing scenario (RENT-SPEC-023 slice 1, Q-144)
	subListingX = "9989" // another owner, who sees none of it
	subListingA = "9900" // the owner's accountant, refused the exit photos (#320)
)

type listingProblem struct {
	Code string `json:"code"`
}

type listingView struct {
	ID           string `json:"id"`
	AssetID      string `json:"asset_id"`
	State        string `json:"state"`
	Title        string `json:"title"`
	AvailableOn  string `json:"available_on"`
	Furnished    bool   `json:"furnished"`
	RentCents    int64  `json:"rent_cents"`
	ChargesCents int64  `json:"charges_cents"`
	ChargesMode  string `json:"charges_mode"`
	DepositCents int64  `json:"deposit_cents"`
	Photos       []struct {
		Source  string `json:"source"`
		PhotoID string `json:"photo_id"`
	} `json:"photos"`
	Checks *struct {
		Ready     bool             `json:"ready"`
		Missing   []listingProblem `json:"missing"`
		Forbidden *listingProblem  `json:"forbidden"`
		Mentions  struct {
			EnergyClass      string `json:"energy_class"`
			GESClass         string `json:"ges_class"`
			ExcessiveWording string `json:"excessive_wording"`
			TotalCents       int64  `json:"total_cents"`
			MainRooms        *int   `json:"main_rooms"`
		} `json:"mentions"`
	} `json:"checks"`
	Version int `json:"version"`
}

func (v listingView) missing() map[string]bool {
	out := map[string]bool{}
	if v.Checks != nil {
		for _, m := range v.Checks.Missing {
			out[m.Code] = true
		}
	}
	return out
}

// TestListing covers an asset's draft listing (RENT-SPEC-023 slice 1,
// Q-144): opened once per asset, prefilled from the asset, its last lease
// and its gallery; its checks name each mandatory mention missing until the
// asset and its DPE carry them; a DPE or asset update that does not restate
// the new figures keeps them; the photos come from the gallery or the last
// exit inventory, nothing else; If-Match; an issued listing no longer
// changes; the accountant and another owner see nothing.
func TestListing(t *testing.T) {
	tok, tokX := token(t, subListing), token(t, subListingX)
	var owner, other, ten idv
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur Annonce", "address": "7 rue A, Lyon"}}).json(t, &owner)
	call(t, "PUT", "/me", req{tok: tokX, body: map[string]any{"legal_name": "Bailleur X", "address": "1 rue X"}}).json(t, &other)
	call(t, "POST", "/tenants", req{tok: tok, body: map[string]any{"names": []string{"Léa Martin"}, "email": "lea@example.test"}}).json(t, &ten)

	// A let apartment, its lease under notice and its exit issued.
	lease, entry := completedEntry(t, tok, ten.ID, "7 rue A, Lyon")
	superExec(t, `UPDATE leases SET state = 'notice', end_on = current_date + 30 WHERE id = $1`, lease)
	exit, first, _ := issuedExit(t, tok, "Bailleur Annonce", lease, entry)
	var asset string
	if err := env.super.QueryRow(`SELECT asset_id FROM lease_assets WHERE lease_id = $1`, lease).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	// A photo of the exit's first item, a room of the asset (written past
	// the issued inventory's own trigger, as the capture would have).
	exitPhoto := uuid.Must(uuid.NewV7()).String()
	tx, err := env.super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO inventory_photos (id, owner_id, inventory_id, item_id, object_key, sha256, original_sha256, width, height, created_at, created_by)
		VALUES ($1, $2, $3, $4, 'k', repeat('a', 64), repeat('b', 64), 2, 4, now(), 'itest')`, exitPhoto, owner.ID, exit, first); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var gallery assetPhotoView
	postAssetPhoto(t, tok, "", asset, "Séjour", exifJPEG(t)).json(t, &gallery)

	path := "/assets/" + asset + "/listing"
	if r := call(t, "GET", path, req{tok: tok}); r.Status != 404 {
		t.Fatalf("no listing yet: %d", r.Status)
	}
	var draft listingView
	t.Run("the exit photos a listing may show are listed with where they were taken (#320)", func(t *testing.T) {
		var room, item string
		if err := env.super.QueryRow(`SELECT room_label, label FROM inventory_items WHERE id = $1`, first).Scan(&room, &item); err != nil {
			t.Fatal(err)
		}
		var v struct {
			InventoryID string `json:"inventory_id"`
			DoneOn      string `json:"done_on"`
			Photos      []struct {
				PhotoID string `json:"photo_id"`
				Room    string `json:"room"`
				Item    string `json:"item"`
			} `json:"photos"`
		}
		if r := call(t, "GET", "/assets/"+asset+"/exit-photos", req{tok: tok}); r.Status != 200 {
			t.Fatalf("exit photos: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &v)
		}
		if v.InventoryID != exit || v.DoneOn == "" || len(v.Photos) != 1 || v.Photos[0].PhotoID != exitPhoto || v.Photos[0].Room != room || v.Photos[0].Item != item {
			t.Errorf("exit photos %+v, want %s from %s (%s, %s)", v, exitPhoto, exit, room, item)
		}
		// Its image is the inventory's own signed link.
		var link struct {
			URL string `json:"url"`
		}
		if r := call(t, "GET", "/inventories/"+exit+"/photos/"+exitPhoto+"/content", req{tok: tok}); r.Status != 200 {
			t.Errorf("the exit photo's link: %d %s", r.Status, r.Body)
		} else if r.json(t, &link); !strings.Contains(link.URL, "X-Amz-Signature") {
			t.Errorf("the exit photo's link is not a signed link: %q", link.URL)
		}
		// An asset without an exit inventory has none.
		var bare idv
		if r := call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "8 rue A, Lyon"}}); r.Status != 201 {
			t.Fatalf("an asset without an exit inventory: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &bare)
		}
		var none struct {
			InventoryID *string           `json:"inventory_id"`
			Photos      []json.RawMessage `json:"photos"`
		}
		if r := call(t, "GET", "/assets/"+bare.ID+"/exit-photos", req{tok: tok}); r.Status != 200 {
			t.Fatalf("exit photos of an asset without an exit inventory: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &none)
		}
		if none.InventoryID != nil || none.Photos == nil || len(none.Photos) != 0 {
			t.Errorf("an asset without an exit inventory: %+v", none)
		}
		// Neither the accountant nor another owner.
		superExec(t, `INSERT INTO owner_grants (id, owner_id, grantee_sub, role, granted_at, created_by, updated_at, updated_by)
			VALUES ($1, $2, $3, 'accountant', now(), 'itest', now(), 'itest')`, uuid.Must(uuid.NewV7()), owner.ID, subListingA)
		if r := call(t, "GET", "/assets/"+asset+"/exit-photos", req{tok: token(t, subListingA), scope: owner.ID}); r.Status != 403 {
			t.Errorf("the accountant reads the exit photos: %d", r.Status)
		}
		if r := call(t, "GET", "/assets/"+asset+"/exit-photos", req{tok: tokX}); r.Status != 404 {
			t.Errorf("another owner reads the exit photos: %d", r.Status)
		}
	})

	t.Run("a draft is prefilled from the asset, its last lease and its gallery", func(t *testing.T) {
		audited(t, seen, "POST /assets/{id}/listing", 201, func() resp { return call(t, "POST", path, req{tok: tok}) }).json(t, &draft)
		if draft.State != "draft" || draft.RentCents != 70000 || draft.ChargesCents != 5000 || draft.ChargesMode != "provision" ||
			len(draft.Photos) != 1 || draft.Photos[0].PhotoID != gallery.ID || draft.Photos[0].Source != "asset" {
			t.Fatalf("draft %+v", draft)
		}
		// One draft per asset: asked again, the same one comes back.
		var again listingView
		if r := call(t, "POST", path, req{tok: tok}); r.Status != 200 {
			t.Errorf("second draft: %d", r.Status)
		} else {
			r.json(t, &again)
		}
		if again.ID != draft.ID || superCount(t, `SELECT count(*) FROM listings WHERE asset_id = $1`, asset) != 1 {
			t.Errorf("a second draft %s, first %s", again.ID, draft.ID)
		}
		m := draft.missing()
		for _, code := range []string{"title", "body", "available_on", "surface", "main_rooms", "dpe"} {
			if !m[code] {
				t.Errorf("missing %s not named: %v", code, m)
			}
		}
		if draft.Checks.Ready {
			t.Error("an empty draft is ready")
		}
	})

	t.Run("the asset and its DPE complete the mentions", func(t *testing.T) {
		var a struct {
			Version int `json:"version"`
		}
		call(t, "GET", "/assets/"+asset, req{tok: tok}).json(t, &a)
		call(t, "PUT", "/assets/"+asset, req{tok: tok, ifMatch: etag(a.Version), body: map[string]any{"kind": "apartment", "address": "7 rue A, Lyon",
			"surface_hundredths_m2": 4500, "main_rooms": 2}}).json(t, &a)
		// A client unaware of main_rooms keeps it.
		call(t, "PUT", "/assets/"+asset, req{tok: tok, ifMatch: etag(a.Version), body: map[string]any{"kind": "apartment", "address": "7 rue A, Lyon",
			"surface_hundredths_m2": 4500}})
		if n := superCount(t, `SELECT count(*) FROM assets WHERE id = $1 AND main_rooms = 2`, asset); n != 1 {
			t.Error("an update without main_rooms erased it")
		}
		done := today().AddDays(-30).String()
		var dpe struct {
			ID      string `json:"id"`
			Version int    `json:"version"`
		}
		if r := call(t, "POST", "/assets/"+asset+"/diagnostics", req{tok: tok, body: map[string]any{"kind": "dpe", "done_on": done, "result": "D",
			"ges_class": "e", "energy_cost_low_cents": 90000, "energy_cost_high_cents": 80000, "energy_cost_year": 2023}}); r.Status != 422 {
			t.Errorf("an estimate low above high: %d %s", r.Status, r.Body)
		}
		// A period of price years ends at the last one (#371).
		if r := call(t, "POST", "/assets/"+asset+"/diagnostics", req{tok: tok, body: map[string]any{"kind": "dpe", "done_on": done, "result": "D",
			"ges_class": "e", "energy_cost_low_cents": 90000, "energy_cost_high_cents": 124000, "energy_cost_year": 2023,
			"energy_cost_year_from": 2024}}); r.Status != 422 || !strings.Contains(string(r.Body), "energy_cost_year_from") {
			t.Errorf("a first price year after the last: %d %s", r.Status, r.Body)
		}
		if r := call(t, "POST", "/assets/"+asset+"/diagnostics", req{tok: tok, body: map[string]any{"kind": "dpe", "done_on": done, "result": "D",
			"ges_class": "e", "energy_cost_low_cents": 90000, "energy_cost_high_cents": 124000, "energy_cost_year": 2023,
			"energy_cost_year_from": 2021}}); r.Status != 201 {
			t.Fatalf("a DPE with a price period: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &dpe)
		}
		var diags []struct {
			ID   string `json:"id"`
			From *int   `json:"energy_cost_year_from"`
		}
		call(t, "GET", "/assets/"+asset+"/diagnostics", req{tok: tok}).json(t, &diags)
		found := false
		for _, d := range diags {
			if d.ID == dpe.ID {
				found = true
				if d.From == nil || *d.From != 2021 {
					t.Errorf("the first price year read back: %v", d.From)
				}
			}
		}
		if !found {
			t.Errorf("the DPE %s is not among the asset's diagnostics", dpe.ID)
		}
		// Restated with a single year, the same report drops its first year
		// (Graphify on tenure-web#158).
		if r := call(t, "PUT", "/diagnostics/"+dpe.ID, req{tok: tok, ifMatch: etag(dpe.Version), body: map[string]any{"kind": "dpe", "done_on": done,
			"result": "D", "ges_class": "e", "energy_cost_low_cents": 90000, "energy_cost_high_cents": 124000, "energy_cost_year": 2023}}); r.Status != 200 {
			t.Fatalf("a period restated as one year: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &dpe)
		}
		if n := superCount(t, `SELECT count(*) FROM asset_diagnostics WHERE id = $1 AND energy_cost_year_from IS NULL AND energy_cost_year = 2023`, dpe.ID); n != 1 {
			t.Error("a period restated as one year kept its first year")
		}
		// The database keeps a single year in one form too (Graphify, #372).
		if _, err := env.super.Exec(`UPDATE asset_diagnostics SET energy_cost_year_from = energy_cost_year WHERE id = $1`, dpe.ID); err == nil ||
			!strings.Contains(err.Error(), "asset_diagnostics_price_period") {
			t.Errorf("a first price year equal to the last is not refused by its constraint: %v", err)
		}
		// Restated without the new figures, the same report keeps them.
		if r := call(t, "PUT", "/diagnostics/"+dpe.ID, req{tok: tok, ifMatch: etag(dpe.Version), body: map[string]any{"kind": "dpe", "done_on": done, "result": "D"}}); r.Status != 200 {
			t.Fatalf("a DPE restated without its figures: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &dpe)
		}
		if n := superCount(t, `SELECT count(*) FROM asset_diagnostics WHERE id = $1 AND ges_class = 'E' AND energy_cost_high_cents = 124000`, dpe.ID); n != 1 {
			t.Error("a DPE update without the GES class and the estimate erased them")
		}
		// A figure is erased only explicitly (#316), never given and cleared
		// at once, and only on a DPE; the other figure stays.
		if r := call(t, "PUT", "/diagnostics/"+dpe.ID, req{tok: tok, ifMatch: etag(dpe.Version), body: map[string]any{"kind": "dpe", "done_on": done, "result": "D",
			"ges_class": "E", "clear_ges_class": true}}); r.Status != 422 || !strings.Contains(string(r.Body), "clear_ges_class") {
			t.Errorf("a GES class given and cleared: %d %s", r.Status, r.Body)
		}
		var cleared struct {
			Version  int     `json:"version"`
			GESClass *string `json:"ges_class"`
			High     *int64  `json:"energy_cost_high_cents"`
		}
		call(t, "PUT", "/diagnostics/"+dpe.ID, req{tok: tok, ifMatch: etag(dpe.Version), body: map[string]any{"kind": "dpe", "done_on": done, "result": "D",
			"clear_ges_class": true}}).json(t, &cleared)
		if cleared.GESClass != nil || cleared.High == nil || *cleared.High != 124000 {
			t.Errorf("the GES class cleared, the estimate kept: %+v", cleared)
		}
		if n := superCount(t, `SELECT count(*) FROM asset_diagnostics WHERE id = $1 AND ges_class IS NULL AND energy_cost_high_cents = 124000`, dpe.ID); n != 1 {
			t.Error("the GES class was not erased, or the estimate went with it")
		}
		// The estimate cleared while the GES class is given again: the class
		// is back, the estimate gone.
		put := func(version int, body map[string]any) resp {
			t.Helper()
			r := call(t, "PUT", "/diagnostics/"+dpe.ID, req{tok: tok, ifMatch: etag(version), body: body})
			if r.Status != 200 {
				t.Fatalf("PUT /diagnostics/{id} %v: %d %s", body, r.Status, r.Body)
			}
			return r
		}
		// A figure erased is left out of the answer: decode into a new value.
		previous := cleared.Version
		cleared = struct {
			Version  int     `json:"version"`
			GESClass *string `json:"ges_class"`
			High     *int64  `json:"energy_cost_high_cents"`
		}{}
		put(previous, map[string]any{"kind": "dpe", "done_on": done, "result": "D", "ges_class": "e", "clear_energy_cost": true}).json(t, &cleared)
		if cleared.GESClass == nil || *cleared.GESClass != "E" || cleared.High != nil {
			t.Errorf("the estimate cleared, the GES class given: %+v", cleared)
		}
		if n := superCount(t, `SELECT count(*) FROM asset_diagnostics WHERE id = $1 AND ges_class = 'E'
			AND energy_cost_low_cents IS NULL AND energy_cost_high_cents IS NULL AND energy_cost_year IS NULL`, dpe.ID); n != 1 {
			t.Error("the estimate was not erased, or the GES class not kept")
		}
		// Only a DPE has figures to clear.
		var erp struct {
			ID      string `json:"id"`
			Version int    `json:"version"`
		}
		if r := call(t, "POST", "/assets/"+asset+"/diagnostics", req{tok: tok, body: map[string]any{"kind": "erp", "done_on": done, "result": "Aucun risque"}}); r.Status != 201 && r.Status != 200 {
			t.Fatalf("an ERP recorded: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &erp)
		}
		if r := call(t, "PUT", "/diagnostics/"+erp.ID, req{tok: tok, ifMatch: etag(erp.Version), body: map[string]any{"kind": "erp", "done_on": done,
			"result": "Aucun risque", "clear_energy_cost": true}}); r.Status != 422 || !strings.Contains(string(r.Body), "clear_energy_cost") {
			t.Errorf("an ERP's estimate cleared: %d %s", r.Status, r.Body)
		}
		// Given again, the figures are back, for the listing below.
		put(cleared.Version, map[string]any{"kind": "dpe", "done_on": done, "result": "D", "ges_class": "e",
			"energy_cost_low_cents": 90000, "energy_cost_high_cents": 124000, "energy_cost_year": 2023}).json(t, &dpe)
		avail := today().AddDays(20).String()
		var got listingView
		audited(t, seen, "PUT /listings/{id}", 200, func() resp {
			return call(t, "PUT", "/listings/"+draft.ID, req{tok: tok, ifMatch: etag(draft.Version), body: map[string]any{
				"title": "T2 lumineux", "body": "Proche du métro.", "available_on": avail, "rent_cents": 70000, "charges_cents": 5000,
				"charges_mode": "provision", "deposit_cents": 70000,
				"photos": []map[string]any{{"source": "inventory", "photo_id": exitPhoto}, {"source": "asset", "photo_id": gallery.ID}}}})
		}).json(t, &got)
		if got.Checks == nil || !got.Checks.Ready || len(got.Checks.Missing) != 0 {
			t.Fatalf("checks %+v", got.Checks)
		}
		if mm := got.Checks.Mentions; mm.EnergyClass != "D" || mm.GESClass != "E" || mm.ExcessiveWording != "" || mm.TotalCents != 75000 ||
			mm.MainRooms == nil || *mm.MainRooms != 2 {
			t.Errorf("mentions %+v", mm)
		}
		if len(got.Photos) != 2 || got.Photos[0].PhotoID != exitPhoto || got.Photos[1].PhotoID != gallery.ID {
			t.Errorf("photos %+v", got.Photos)
		}
		draft = got

		// A deposit above one month of an unfurnished rent, and flat-rate
		// charges on it, are named.
		call(t, "PUT", "/listings/"+draft.ID, req{tok: tok, ifMatch: etag(draft.Version), body: map[string]any{
			"title": "T2 lumineux", "body": "Proche du métro.", "available_on": avail, "rent_cents": 70000, "charges_cents": 5000,
			"charges_mode": "flat", "deposit_cents": 70001, "photos": []map[string]any{{"source": "inventory", "photo_id": exitPhoto}}}}).json(t, &draft)
		if m := draft.missing(); !m["deposit"] || !m["charges_mode"] || len(m) != 2 {
			t.Errorf("missing %v", m)
		}
	})

	t.Run("only the gallery and the last exit inventory provide photos; If-Match", func(t *testing.T) {
		body := map[string]any{"title": "T2", "charges_mode": "provision", "photos": []map[string]any{{"source": "asset", "photo_id": exitPhoto}}}
		if r := call(t, "PUT", "/listings/"+draft.ID, req{tok: tok, ifMatch: etag(draft.Version), body: body}); r.problemType(t) != "listing/photo-unknown" {
			t.Errorf("an exit photo named as a gallery photo: %d %s", r.Status, r.Body)
		}
		body["photos"] = []map[string]any{}
		if r := call(t, "PUT", "/listings/"+draft.ID, req{tok: tok, ifMatch: etag(draft.Version - 1), body: body}); r.Status != 412 {
			t.Errorf("a stale update: %d", r.Status)
		}
		body["charges_mode"] = "monthly"
		if r := call(t, "PUT", "/listings/"+draft.ID, req{tok: tok, ifMatch: etag(draft.Version), body: body}); r.Status != 422 {
			t.Errorf("an unknown charges mode: %d", r.Status)
		}
	})

	t.Run("a listing is issued into its AN once its mentions are there; its export", func(t *testing.T) {
		issue := func(version int, dry bool) resp {
			return call(t, "POST", "/listings/"+draft.ID+"/issue", req{tok: tok, ifMatch: etag(version), body: map[string]any{"dry_run": dry}})
		}
		// The draft still breaks two rules: named, nothing issued.
		r := issue(draft.Version, true)
		if r.problemType(t) != "listing/mentions-missing" || !strings.Contains(string(r.Body), "deposit") {
			t.Fatalf("dry run of an incomplete draft: %d %s", r.Status, r.Body)
		}
		if r := call(t, "GET", "/listings/"+draft.ID+"/export", req{tok: tok}); r.problemType(t) != "listing/not-issued" {
			t.Errorf("export of a draft: %d %s", r.Status, r.Body)
		}
		avail := today().AddDays(20).String()
		call(t, "PUT", "/listings/"+draft.ID, req{tok: tok, ifMatch: etag(draft.Version), body: map[string]any{
			"title": "T2 lumineux", "body": "Proche du métro.", "available_on": avail, "rent_cents": 70000, "charges_cents": 5000,
			"charges_mode": "provision", "deposit_cents": 70000, "photos": []map[string]any{{"source": "asset", "photo_id": gallery.ID}}}}).json(t, &draft)
		docs := superCount(t, `SELECT count(*) FROM documents WHERE owner_id = $1 AND class = 'listing'`, owner.ID)
		if r := issue(draft.Version, true); r.Status != 200 {
			t.Fatalf("dry run of a ready draft: %d %s", r.Status, r.Body)
		}
		if n := superCount(t, `SELECT count(*) FROM documents WHERE owner_id = $1 AND class = 'listing'`, owner.ID); n != docs {
			t.Error("a dry run issued a document")
		}
		if r := issue(draft.Version-1, false); r.Status != 412 {
			t.Errorf("a stale issue: %d", r.Status)
		}
		var issued struct {
			listingView
			Number     string `json:"number"`
			DocumentID string `json:"document_id"`
		}
		audited(t, seen, "POST /listings/{id}/issue", 200, func() resp { return issue(draft.Version, false) }).json(t, &issued)
		if issued.State != "issued" || !strings.HasPrefix(issued.Number, "AN-") || issued.DocumentID == "" {
			t.Fatalf("issued %+v", issued)
		}
		// Kept like a lease document: no retention clock until the next lease ends.
		if n := superCount(t, `SELECT count(*) FROM documents WHERE id = $1 AND class = 'listing' AND retain_until IS NULL AND lease_id IS NULL`, issued.DocumentID); n != 1 {
			t.Error("the AN document is not kept until the next lease ends")
		}
		var ex struct {
			Number string `json:"number"`
			Text   string `json:"text"`
			Photos []struct {
				PhotoID string `json:"photo_id"`
				URL     string `json:"url"`
			} `json:"photos"`
		}
		call(t, "GET", "/listings/"+draft.ID+"/export", req{tok: tok}).json(t, &ex)
		// Amounts are written the French way, with no-break spaces.
		ex.Text = strings.NewReplacer("\u00a0", " ", "\u202f", " ").Replace(ex.Text)
		for _, want := range []string{"T2 lumineux", "Logement non meublé de 45,00 m², 2 pièces principales, Lyon", "Loyer : 700,00 € par mois hors charges",
			"Total : 750,00 € par mois", "Dépôt de garantie : 700,00 €", "Classe énergie : D. Classe climat (GES) : E.", "entre 900,00 € et 1 240,00 € par an",
			"sans frais d’agence"} {
			if !strings.Contains(ex.Text, want) {
				t.Errorf("export text lacks %q:\n%s", want, ex.Text)
			}
		}
		if strings.Contains(ex.Text, "7 rue A") || ex.Number != issued.Number {
			t.Errorf("export %s shows the street or another number:\n%s", ex.Number, ex.Text)
		}
		if len(ex.Photos) != 1 || ex.Photos[0].PhotoID != gallery.ID || !strings.Contains(ex.Photos[0].URL, "X-Amz-Signature") {
			t.Errorf("export photos %+v", ex.Photos)
		}
		if n := superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'listing.export'`, owner.ID); n != 1 {
			t.Errorf("export events: %d", n)
		}
		draft.Version = issued.Version
	})

	t.Run("an issued listing no longer changes", func(t *testing.T) {
		if r := call(t, "PUT", "/listings/"+draft.ID, req{tok: tok, ifMatch: etag(draft.Version), body: map[string]any{"title": "x", "charges_mode": "provision"}}); r.problemType(t) != "listing/not-draft" {
			t.Errorf("update of an issued listing: %d %s", r.Status, r.Body)
		}
		if _, err := env.super.Exec(`UPDATE listings SET title = 'x' WHERE id = $1`, draft.ID); err == nil {
			t.Error("an issued listing's title changed")
		}
		if _, err := env.super.Exec(`INSERT INTO listing_photos (owner_id, listing_id, source, photo_id, position) VALUES ($1, $2, 'asset', $3, 5)`,
			owner.ID, draft.ID, gallery.ID); err == nil {
			t.Error("an issued listing's photos changed")
		}
		var cur listingView
		call(t, "GET", path, req{tok: tok}).json(t, &cur)
		if cur.ID != draft.ID || cur.State != "issued" || cur.Checks != nil {
			t.Errorf("the last listing %+v", cur)
		}
		// A new draft replaces it.
		var next listingView
		call(t, "POST", path, req{tok: tok}).json(t, &next)
		if next.ID == draft.ID || next.State != "draft" {
			t.Errorf("new draft %+v", next)
		}
		// A gallery photo removed leaves the draft too (Graphify, #307).
		if len(next.Photos) != 1 || next.Photos[0].PhotoID != gallery.ID {
			t.Fatalf("new draft photos %+v", next.Photos)
		}
		call(t, "DELETE", "/asset-photos/"+gallery.ID, req{tok: tok})
		call(t, "GET", path, req{tok: tok}).json(t, &next)
		if len(next.Photos) != 0 {
			t.Errorf("the draft still shows a removed photo: %+v", next.Photos)
		}
	})

	t.Run("a G dwelling is refused; the next lease activated closes the listing", func(t *testing.T) {
		var next listingView
		call(t, "GET", path, req{tok: tok}).json(t, &next)
		if next.State != "draft" {
			t.Fatalf("the current listing %+v", next)
		}
		superExec(t, `UPDATE asset_diagnostics SET result = 'G' WHERE asset_id = $1 AND kind = 'dpe'`, asset)
		if r := call(t, "POST", "/listings/"+next.ID+"/issue", req{tok: tok, ifMatch: etag(next.Version), body: map[string]any{"dry_run": true}}); r.problemType(t) != "listing/dpe-forbidden" {
			t.Errorf("a G dwelling: %d %s", r.Status, r.Body)
		}
		superExec(t, `UPDATE asset_diagnostics SET result = 'D' WHERE asset_id = $1 AND kind = 'dpe'`, asset)

		// The tenant has left; a new lease of the asset is activated.
		superExec(t, `UPDATE leases SET state = 'ended' WHERE id = $1`, lease)
		var nl idv
		call(t, "POST", "/leases", req{tok: tok, body: map[string]any{"kind": "unfurnished", "asset_ids": []string{asset},
			"tenants": []map[string]any{{"tenant_id": ten.ID}}, "start_on": today().String(), "term_months": 36, "rent_cents": 70000,
			"provision_cents": 5000, "due_day": 5, "irl_ref_quarter": "2024-Q3", "irl_ref_value": 14451, "revision_month": 9}}).json(t, &nl)
		readyToActivate(t, tok, nl.ID)
		events := superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'listing.close'`, owner.ID)
		// While a listing of the asset is being issued (its lock held), the
		// activation waits for it, then closes it (Graphify, #309).
		hold, err := env.super.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := hold.Exec(`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "asset-listing:"+asset); err != nil {
			t.Fatal(err)
		}
		done := make(chan resp, 1)
		go func() {
			done <- call(t, "POST", "/leases/"+nl.ID+"/transitions", req{tok: tok, body: map[string]any{"action": "activate"}})
		}()
		select {
		case r := <-done:
			_ = hold.Rollback()
			t.Fatalf("the activation did not wait for the listing being issued: %d %s", r.Status, r.Body)
		case <-time.After(1500 * time.Millisecond):
		}
		_ = hold.Rollback()
		if r := <-done; r.Status != 200 {
			t.Fatalf("activate: %d %s", r.Status, r.Body)
		}
		if n := superCount(t, `SELECT count(*) FROM listings WHERE id = $1 AND state = 'closed' AND closing_lease_id = $2`, draft.ID, nl.ID); n != 1 {
			t.Error("the issued listing is not closed by the lease activated")
		}
		if n := superCount(t, `SELECT count(*) FROM listings WHERE id = $1 AND state = 'draft'`, next.ID); n != 1 {
			t.Error("the draft did not stay a draft")
		}
		if n := superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'listing.close'`, owner.ID); n != events+1 {
			t.Errorf("close events: %d", n-events)
		}
		// When that lease ends, the AN's retention clock starts.
		superExec(t, `UPDATE leases SET state = 'ended', end_on = current_date WHERE id = $1`, nl.ID)
		if status, body := runJob(t, tok, "archive.retention", map[string]any{}); status != "succeeded" {
			t.Fatalf("retention: %s %s", status, body)
		}
		var docID string
		if err := env.super.QueryRow(`SELECT document_id FROM listings WHERE id = $1`, draft.ID).Scan(&docID); err != nil {
			t.Fatal(err)
		}
		if n := superCount(t, `SELECT count(*) FROM documents WHERE id = $1 AND retain_until IS NOT NULL`, docID); n != 1 {
			t.Error("the AN's retention clock did not start at the end of the next lease")
		}
	})

	t.Run("the accountant and another owner see nothing", func(t *testing.T) {
		superExec(t, `INSERT INTO owner_grants (id, owner_id, grantee_sub, role, granted_at, created_by, updated_at, updated_by)
			VALUES ($1, $2, $3, 'accountant', now(), 'itest', now(), 'itest')`, uuid.Must(uuid.NewV7()), owner.ID, subAPA)
		if r := call(t, "GET", path, req{tok: token(t, subAPA), scope: owner.ID}); r.Status != 403 {
			t.Errorf("the accountant reads the listing: %d", r.Status)
		}
		if r := call(t, "GET", path, req{tok: tokX}); r.Status != 404 {
			t.Errorf("another owner reads the listing: %d", r.Status)
		}
		if r := call(t, "POST", path, req{tok: tokX}); r.Status != 404 {
			t.Errorf("another owner opens a draft: %d", r.Status)
		}
		if r := call(t, "PUT", "/listings/"+draft.ID, req{tok: tokX, ifMatch: etag(draft.Version), body: map[string]any{"charges_mode": "provision"}}); r.Status != 404 {
			t.Errorf("another owner updates: %d", r.Status)
		}
		rlsZeroRows(t, owner.ID, other.ID, subListing, subListingX, asset, map[string]string{
			"listings": "owner_id = $1", "listing_photos": "owner_id = $1"})
	})
	t.Run("a vacant asset's reletting steps, each done when its fact is", func(t *testing.T) {
		var flat idv
		call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "9 rue B, Lyon",
			"surface_hundredths_m2": 3000, "main_rooms": 1}}).json(t, &flat)
		steps := func() []string {
			t.Helper()
			var v struct {
				Actions []struct {
					Kind string `json:"kind"`
				} `json:"actions"`
			}
			call(t, "GET", "/overview/next?asset_id="+flat.ID, req{tok: tok}).json(t, &v)
			var out []string
			for _, a := range v.Actions {
				if a.Kind != "diagnostic_missing" {
					out = append(out, a.Kind)
				}
			}
			return out
		}
		want := func(kinds ...string) {
			t.Helper()
			if got := steps(); strings.Join(got, ",") != strings.Join(kinds, ",") {
				t.Errorf("steps %v, want %v", got, kinds)
			}
		}
		want("layout", "rent_check", "photos", "listing", "lease_create")
		if r := call(t, "POST", "/assets/"+flat.ID+"/layout/seed", req{tok: tok, body: map[string]any{"bedrooms": 0}}); r.Status != 201 {
			t.Fatalf("seed: %d %s", r.Status, r.Body)
		}
		want("rent_check", "photos", "listing", "lease_create")
		postAssetPhoto(t, tok, "", flat.ID, "", exifJPEG(t))
		want("rent_check", "listing", "lease_create")
		var d listingView
		call(t, "POST", "/assets/"+flat.ID+"/listing", req{tok: tok}).json(t, &d)
		want("rent_check", "listing", "lease_create")
		call(t, "PUT", "/listings/"+d.ID, req{tok: tok, ifMatch: etag(d.Version), body: map[string]any{"rent_cents": 50000, "charges_mode": "provision"}})
		want("listing", "lease_create")
		// The accountant sees no reletting step: the listing is not theirs to see.
		var v struct {
			Actions []struct {
				Kind string `json:"kind"`
			} `json:"actions"`
		}
		call(t, "GET", "/overview/next?asset_id="+flat.ID, req{tok: token(t, subAPA), scope: owner.ID}).json(t, &v)
		for _, a := range v.Actions {
			if a.Kind == "listing" || a.Kind == "photos" || a.Kind == "rent_check" {
				t.Errorf("the accountant sees the reletting step %s", a.Kind)
			}
		}
	})
}
