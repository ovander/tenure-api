package listing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ovander/tenure-api/internal/lease"
	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/portfolio"
)

func fixtures(t *testing.T) params.Set {
	t.Helper()
	var files []*os.File
	for _, y := range []string{"2024", "2025", "2026"} {
		f, err := os.Open(filepath.Join("..", "..", "testdata", "params", y+".json"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		files = append(files, f)
	}
	ps, err := params.Load(files[0], files[1], files[2])
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

// withZone adds synthetic rent-control values for zone Z1, category T2:
// 18,00 €/m² of reference rent and 21,60 €/m² increased, both as of the
// fixtures' listing rule.
func withZone(t *testing.T, ps params.Set) params.Set {
	t.Helper()
	ceil, _ := json.Marshal(params.ZoneCeiling{Zones: map[string]map[string]int64{"Z1": {"T2": 2160}}})
	cur, err := ps.Listing(period.NewDate(2026, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	cur.ReferenceRent = params.ZoneCeiling{Zones: map[string]map[string]int64{"Z1": {"T2": 1800}}}
	lst, _ := json.Marshal(cur)
	from := period.NewDate(2026, 6, 1)
	out, err := ps.With(
		params.Entry{Key: params.KeyRentControlZoneCeiling, EffectiveFrom: from, Value: ceil, Source: "synthetic test value"},
		params.Entry{Key: params.KeyListing, EffectiveFrom: from, Value: lst, Source: "synthetic test value"})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func cents(c int64) *money.Cents { v := money.Cents(c); return &v }

func ptr[T any](v T) *T { return &v }

// ready is a complete listing of a 45 m² unfurnished apartment of three main
// rooms with a valid DPE classed D/C, checked on 2026-11-29.
func ready() Facts {
	avail := period.NewDate(2027, 1, 1)
	exp := period.NewDate(2033, 3, 14)
	return Facts{
		Terms: Terms{Title: "T3 lumineux", Body: "Proche du métro.", AvailableOn: &avail, RentCents: 80000,
			ChargesCents: 6000, ChargesMode: ChargesProvision, DepositCents: 80000},
		Asset:     portfolio.Asset{ID: "A", Kind: portfolio.KindApartment, SurfaceHundredthsM2: 4500},
		MainRooms: ptr(3),
		DPE: &DPE{EnergyClass: "D", GESClass: "C", CostLowCents: cents(90000), CostHighCents: cents(124000), CostYear: ptr(2023),
			ExpiresOn: &exp},
		AsOf: period.NewDate(2026, 11, 29),
	}
}

func codes(ps []Problem) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.Code)
	}
	return out
}

func TestCheck(t *testing.T) {
	ps := fixtures(t)
	zoned := withZone(t, ps)
	cases := []struct {
		name      string
		edit      func(*Facts)
		set       params.Set
		missing   []string
		forbidden bool
		check     func(*testing.T, Checks)
	}{
		{name: "a complete listing is ready", check: func(t *testing.T, c Checks) {
			m := c.Mentions
			if m.EnergyClass != "D" || m.GESClass != "C" || m.ExcessiveWording != "" || m.TotalCents != 86000 || *m.EnergyCostYear != 2023 {
				t.Errorf("mentions %+v", m)
			}
			// Unfurnished: one month of rent at most, from the fixtures.
			if m.DepositCapCents == nil || *m.DepositCapCents != 80000 {
				t.Errorf("deposit cap %v", m.DepositCapCents)
			}
		}},
		{name: "an empty draft names each missing mention", edit: func(f *Facts) {
			f.Terms = Terms{ChargesMode: ChargesProvision}
			f.Asset.SurfaceHundredthsM2 = 0
			f.MainRooms = nil
			f.DPE = nil
		}, missing: []string{"title", "body", "available_on", "rent", "surface", "main_rooms", "dpe"}},
		{name: "a past available-from date", edit: func(f *Facts) { d := period.NewDate(2026, 11, 1); f.Terms.AvailableOn = &d },
			missing: []string{"available_on"}},
		{name: "furnished unlike the asset", edit: func(f *Facts) { f.Terms.Furnished = true }, missing: []string{"furnished"}},
		{name: "flat-rate charges on an unfurnished dwelling", edit: func(f *Facts) { f.Terms.ChargesMode = ChargesFlat },
			missing: []string{"charges_mode"}},
		{name: "flat-rate charges on a furnished dwelling", edit: func(f *Facts) {
			f.Terms.ChargesMode, f.Terms.Furnished, f.Asset.Furnished = ChargesFlat, true, true
		}},
		{name: "a furnished deposit up to two months", edit: func(f *Facts) {
			f.Terms.Furnished, f.Asset.Furnished, f.Terms.DepositCents = true, true, 160000
		}},
		{name: "an unfurnished deposit above one month", edit: func(f *Facts) { f.Terms.DepositCents = 80001 }, missing: []string{"deposit"}},
		{name: "a DPE without its GES class and estimate", edit: func(f *Facts) {
			f.DPE.GESClass, f.DPE.CostLowCents, f.DPE.CostHighCents, f.DPE.CostYear = "", nil, nil, nil
		}, missing: []string{"ges_class", "energy_cost"}},
		{name: "an expired DPE", edit: func(f *Facts) { d := period.NewDate(2026, 11, 28); f.DPE.ExpiresOn = &d },
			missing: []string{"dpe_expired"}},
		{name: "a DPE that expires before the available-from date", edit: func(f *Facts) {
			d := period.NewDate(2026, 12, 15)
			f.DPE.ExpiresOn = &d
		}, missing: []string{"dpe_expired"}},
		{name: "class F carries the excessive wording", edit: func(f *Facts) { f.DPE.EnergyClass = "F" }, check: func(t *testing.T, c Checks) {
			if c.Mentions.ExcessiveWording == "" {
				t.Error("no excessive wording on class F")
			}
		}},
		{name: "the worse class decides the wording", edit: func(f *Facts) { f.DPE.GESClass = "F" }, check: func(t *testing.T, c Checks) {
			if c.Mentions.ExcessiveWording == "" {
				t.Error("no excessive wording on GES class F")
			}
		}},
		{name: "class G may not be let", edit: func(f *Facts) { f.DPE.EnergyClass = "G" }, forbidden: true},
		{name: "a box needs neither DPE nor rooms", edit: func(f *Facts) {
			f.Asset.Kind, f.Asset.SurfaceHundredthsM2, f.MainRooms, f.DPE = portfolio.KindBox, 0, nil, nil
			f.Terms.DepositCents = 500000
		}},
		{name: "a controlled zone without reference rents fails closed", edit: func(f *Facts) {
			f.Asset.ControlledZone, f.Asset.RentControlZone, f.Asset.RentControlCategory = true, "Z1", "T2"
		}, missing: []string{"reference_rent"}},
		{name: "a controlled zone shows both reference rents", set: zoned, edit: func(f *Facts) {
			f.Asset.ControlledZone, f.Asset.RentControlZone, f.Asset.RentControlCategory = true, "Z1", "T2"
			f.Terms.RentCents, f.Terms.DepositCents = 97200, 97200
		}, check: func(t *testing.T, c Checks) {
			// 45 m² × 18,00 € and × 21,60 €.
			if m := c.Mentions; !m.RentControlled || *m.ReferenceRentCents != 81000 || *m.ReferenceRentMaxCents != 97200 {
				t.Errorf("mentions %+v", m)
			}
		}},
		{name: "a rent above the increased reference rent", set: zoned, edit: func(f *Facts) {
			f.Asset.ControlledZone, f.Asset.RentControlZone, f.Asset.RentControlCategory = true, "Z1", "T2"
			f.Terms.RentCents = 97201
		}, missing: []string{"rent_above_ceiling"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := ready()
			if tc.edit != nil {
				tc.edit(&f)
			}
			set := ps
			if tc.set.Entries() != nil {
				set = tc.set
			}
			c, err := Check(f, set)
			if err != nil {
				t.Fatal(err)
			}
			got := codes(c.Missing)
			want := tc.missing
			if want == nil {
				want = []string{}
			}
			if !slices.Equal(got, want) {
				t.Errorf("missing %v, want %v", got, want)
			}
			if (c.Forbidden != nil) != tc.forbidden {
				t.Errorf("forbidden %+v", c.Forbidden)
			}
			if c.Ready != (len(want) == 0 && !tc.forbidden) {
				t.Errorf("ready %v", c.Ready)
			}
			if tc.check != nil {
				tc.check(t, c)
			}
		})
	}
}

func TestCheckRefusesAmountsOutOfRange(t *testing.T) {
	f := ready()
	f.Terms.RentCents, f.Terms.ChargesCents = MaxAmountCents+1, MaxAmountCents
	if _, err := Check(f, fixtures(t)); err == nil {
		t.Error("an amount out of range was summed")
	}
}

// Each amount out of range names its own field (Graphify, #307).
func TestDraftInputNamesTheAmountField(t *testing.T) {
	for field, in := range map[string]DraftInput{
		"rent_cents":    {RentCents: -1, ChargesMode: ChargesProvision},
		"charges_cents": {ChargesCents: -1, ChargesMode: ChargesProvision},
		"deposit_cents": {DepositCents: MaxAmountCents + 1, ChargesMode: ChargesProvision},
	} {
		f := in.validate()
		if len(f) != 1 || f[0].Field != field {
			t.Errorf("%s: %+v", field, f)
		}
	}
}

// In a zone tendue the relocation rule warns, never blocks: an exemption on
// the lease may lift it, and the lease's creation enforces it (Q-144).
func TestCheckRelocation(t *testing.T) {
	ps := fixtures(t)
	for _, tc := range []struct {
		name    string
		rel     *lease.Relocation
		tense   bool
		warning string
		limit   bool
	}{
		{"within the previous rent revised", &lease.Relocation{Applies: true, LimitCents: 80000}, true, "", true},
		{"above the previous rent revised", &lease.Relocation{Applies: true, LimitCents: 79999}, true, "rent_above_relocation", true},
		{"index not published", &lease.Relocation{Applies: true, IndexMissing: true}, true, "relocation_index", false},
		{"no previous lease", &lease.Relocation{}, true, "", false},
		{"not a zone tendue", &lease.Relocation{Applies: true, LimitCents: 1}, false, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ready()
			f.Asset.TenseZone, f.Relocation = tc.tense, tc.rel
			c, err := Check(f, ps)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if len(c.Warnings) > 0 {
				got = c.Warnings[0].Code
			}
			if got != tc.warning || len(c.Warnings) > 1 {
				t.Errorf("warnings %+v, want %q", c.Warnings, tc.warning)
			}
			if !c.Ready || !c.RentChecked() {
				t.Errorf("a warning blocked the listing: ready %v, rent checked %v", c.Ready, c.RentChecked())
			}
			if (c.Mentions.RelocationLimitCents != nil) != tc.limit {
				t.Errorf("relocation limit %v", c.Mentions.RelocationLimitCents)
			}
		})
	}
}

func TestRentChecked(t *testing.T) {
	for codes, want := range map[string]bool{"": true, "title": true, "rent": false, "reference_rent": false, "rent_above_ceiling": false, "deposit": true} {
		c := Checks{}
		if codes != "" {
			c.Missing = []Problem{{Code: codes}}
		}
		if c.RentChecked() != want {
			t.Errorf("%q: rent checked %v", codes, !want)
		}
	}
}
