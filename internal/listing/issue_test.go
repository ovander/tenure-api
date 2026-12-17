package listing

import (
	"strings"
	"testing"

	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/period"
)

func TestCommune(t *testing.T) {
	for in, want := range map[string]string{"7 rue A, 69003 Lyon": "69003 Lyon", "7 rue A": "", "Bât. B, 3 rue C , Lyon ": "Lyon"} {
		if got := Commune(in); got != want {
			t.Errorf("Commune(%q) = %q, want %q", in, got, want)
		}
	}
}

// The listing's templates render every branch: a dwelling with its DPE, an
// excessive class, a rent-controlled zone, flat-rate charges, and a box.
func TestListingTemplates(t *testing.T) {
	base := Doc{Number: "AN-0000ABCD-2026-0001", IssuedOn: period.NewDate(2026, 11, 29), Title: "T2 lumineux", Body: "Proche du métro.",
		Dwelling: true, SurfaceHundredthsM2: 4500, MainRooms: 2, Commune: "Lyon", AvailableOn: period.NewDate(2027, 1, 1),
		RentCents: 70000, ChargesCents: 5000, ChargesMode: "provision", TotalCents: 75000, DepositCents: 70000,
		EnergyClass: "F", GESClass: "E", EnergyCostLowCents: 90000, EnergyCostHighCents: 124000, EnergyCostYear: 2023,
		ExcessiveWording: "Logement à consommation énergétique excessive"}
	zoned := base
	zoned.RentControlled, zoned.ReferenceRentPerM2, zoned.ReferenceRentMaxPerM2, zoned.ReferenceRentMaxCents = true, 1800, 2160, 97200
	furnished := base
	furnished.Furnished, furnished.ChargesMode, furnished.ExcessiveWording, furnished.EnergyClass = true, "flat", "", "C"
	period2123 := base
	period2123.EnergyCostYearFrom = 2021
	box := Doc{Number: base.Number, IssuedOn: base.IssuedOn, Title: "Box fermé", AvailableOn: base.AvailableOn, RentCents: 9000,
		ChargesMode: "provision", TotalCents: 9000}
	cases := []struct {
		name string
		d    Doc
		want []string
		not  []string
	}{
		{"dwelling", base, []string{"Logement non meublé de 45,00 m², 2 pièces principales, Lyon", "Classe énergie", "F",
			"Logement à consommation énergétique excessive", "provisions, régularisées chaque année", "sans frais d’agence"}, []string{"encadrement"}},
		{"rent controlled", zoned, []string{"loyer de référence 18,00", "loyer de référence majoré 21,60"}, nil},
		{"furnished, flat rate", furnished, []string{"Logement meublé", "(forfait)"}, []string{"excessive"}},
		{"box", box, []string{"Box ou stationnement", "Box fermé"}, []string{"Classe énergie", "pièce"}},
		{"one price year", base, []string{"prix moyens de l’énergie de 2023)"}, []string{"2021"}},
		{"a price period (#371)", period2123, []string{"prix moyens de l’énergie de 2021 à 2023)"}, nil},
	}
	r := document.Renderer{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text, err := r.RenderText(document.ClassListing, DocumentTemplate, "export.txt", tc.d)
			if err != nil {
				t.Fatal(err)
			}
			html, _, err := r.Render(document.ClassListing, DocumentTemplate, tc.d, document.Footer{Number: tc.d.Number})
			if err != nil {
				t.Fatal(err)
			}
			norm := strings.NewReplacer(" ", " ", " ", " ")
			for _, out := range []string{norm.Replace(text), norm.Replace(string(html))} {
				for _, w := range tc.want {
					if !strings.Contains(out, w) {
						t.Errorf("lacks %q in:\n%s", w, out)
					}
				}
				for _, w := range tc.not {
					if strings.Contains(out, w) {
						t.Errorf("shows %q in:\n%s", w, out)
					}
				}
			}
		})
	}
}
