package listing

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/lease"
	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/portfolio"
)

// MaxAmountCents is the largest amount a listing takes, a product limit
// that keeps every sum within int64.
const MaxAmountCents = money.Cents(math.MaxInt32)

// Terms are what the owner writes on a listing.
type Terms struct {
	Title        string
	Body         string
	AvailableOn  *period.Date
	Furnished    bool
	RentCents    money.Cents
	ChargesCents money.Cents
	ChargesMode  ChargesMode
	DepositCents money.Cents
}

// ChargesMode is how a listing's charges are paid: a provision regularised
// each year, or a flat rate.
type ChargesMode string

// The charges modes.
const (
	ChargesProvision ChargesMode = "provision"
	ChargesFlat      ChargesMode = "flat"
)

// DPE is what a listing reads of the asset's DPE: its classes, its estimate
// of annual energy costs, and the last day it is valid (Valid false when it
// never was, such as a DPE made before dpe_min_done_on).
type DPE struct {
	EnergyClass   string
	GESClass      string
	CostLowCents  *money.Cents
	CostHighCents *money.Cents
	CostYear      *int
	// CostYearFrom is the first year of the prices, for a period (#371).
	CostYearFrom *int
	ExpiresOn    *period.Date
}

// Facts are what the checks of a listing read: its terms, its asset (with
// its number of main rooms), the asset's DPE when it has one, and the day
// the listing is checked for (its issue date).
type Facts struct {
	Terms     Terms
	Asset     portfolio.Asset
	MainRooms *int
	DPE       *DPE
	AsOf      period.Date
	// Relocation is the relocation rule a new lease of the asset would meet
	// (the previous rent revised by IRL), for an asset in a zone tendue.
	Relocation *lease.Relocation
}

// Problem is a mention a listing lacks or gets wrong, by code, with what to
// do in French.
type Problem struct {
	Code   string `json:"code" example:"ges_class"`
	Detail string `json:"detail"`
}

// Mentions are what Tenure writes on the listing itself, from the facts:
// the DPE's classes and estimate, the wording of an excessive class, and in
// a rent-controlled zone the reference rents of the asset's surface.
type Mentions struct {
	EnergyClass           string       `json:"energy_class,omitempty"`
	GESClass              string       `json:"ges_class,omitempty"`
	EnergyCostLowCents    *money.Cents `json:"energy_cost_low_cents,omitempty"`
	EnergyCostHighCents   *money.Cents `json:"energy_cost_high_cents,omitempty"`
	EnergyCostYear        *int         `json:"energy_cost_year,omitempty"`
	EnergyCostYearFrom    *int         `json:"energy_cost_year_from,omitempty"`
	ExcessiveWording      string       `json:"excessive_wording,omitempty"`
	ReferenceRentCents    *money.Cents `json:"reference_rent_cents,omitempty"`
	ReferenceRentMaxCents *money.Cents `json:"reference_rent_max_cents,omitempty"`
	TotalCents            money.Cents  `json:"total_cents"`
	SurfaceHundredthsM2   int64        `json:"surface_hundredths_m2,omitempty"`
	MainRooms             *int         `json:"main_rooms,omitempty"`
	DepositCapCents       *money.Cents `json:"deposit_cap_cents,omitempty"`
	RentControlled        bool         `json:"rent_controlled"`
	DPEExpiresOn          *period.Date `json:"dpe_expires_on,omitempty" swaggertype:"string" format:"date"`
	// RelocationLimitCents is the previous lease's rent revised by IRL, the
	// most a new lease may ask in a zone tendue without an exemption.
	RelocationLimitCents  *money.Cents `json:"relocation_limit_cents,omitempty"`
	ReferenceRentPerM2    *int64       `json:"reference_rent_per_m2_cents,omitempty"`
	ReferenceRentMaxPerM2 *int64       `json:"reference_rent_max_per_m2_cents,omitempty"`
}

// Checks are a listing's mentions and what stops it from being issued:
// Missing lists each mention that is absent or inconsistent with the asset;
// Forbidden is set when the dwelling may not be let at all on its
// available-from date (its DPE class).
//
// Warnings do not stop the issue: the relocation rule, which an exemption
// recorded on the lease may lift and which the lease's creation enforces.
type Checks struct {
	Ready     bool      `json:"ready"`
	Missing   []Problem `json:"missing"`
	Forbidden *Problem  `json:"forbidden,omitempty"`
	Warnings  []Problem `json:"warnings"`
	Mentions  Mentions  `json:"mentions"`
}

// rentCodes are the problems that leave a listing's rent unchecked (the
// reletting step rent_check).
var rentCodes = map[string]bool{"rent": true, "reference_rent": true, "rent_above_ceiling": true}

// RentChecked reports whether the listing's rent is set and within the
// rent-control ceiling.
func (c Checks) RentChecked() bool {
	for _, m := range c.Missing {
		if rentCodes[m.Code] {
			return false
		}
	}
	return true
}

// Check returns a listing's mentions and every rule it breaks (RENT-SPEC-023,
// Q-144), from the parameters in force on its available-from date (on the
// check date when it has none):
//   - a title, a text, an available-from date and a rent;
//   - furnished or not as the asset is, and flat-rate charges only for a
//     furnished dwelling;
//   - for a dwelling, its surface and its number of main rooms, and a DPE
//     valid on the check date with both classes and the estimate of annual
//     energy costs; a class at or below listing.excessive_classes carries
//     its wording; a class worse than rental_min_dpe_class on the
//     available-from date may not be let (Forbidden);
//   - in a rent-controlled zone, the reference rent and the increased
//     reference rent of the asset's zone and category, and a rent within
//     the ceiling;
//   - the deposit within its cap for the kind of lease the listing offers.
//
// It reads no clock: the caller passes the check date.
func Check(f Facts, ps params.Set) (Checks, error) {
	var c Checks
	c.Missing, c.Warnings = []Problem{}, []Problem{}
	miss := func(code, detail string) { c.Missing = append(c.Missing, Problem{Code: code, Detail: detail}) }
	t := f.Terms
	asOf := f.AsOf
	if t.AvailableOn != nil && asOf.Before(*t.AvailableOn) {
		asOf = *t.AvailableOn
	}
	rules, err := ps.Listing(asOf)
	if err != nil {
		return c, err
	}
	if t.RentCents < 0 || t.ChargesCents < 0 || t.RentCents > MaxAmountCents || t.ChargesCents > MaxAmountCents {
		return c, fmt.Errorf("listing: amounts out of range")
	}
	c.Mentions.TotalCents = t.RentCents + t.ChargesCents
	c.Mentions.MainRooms = f.MainRooms
	c.Mentions.SurfaceHundredthsM2 = f.Asset.SurfaceHundredthsM2

	if strings.TrimSpace(t.Title) == "" {
		miss("title", "Donnez un titre à l’annonce.")
	}
	if strings.TrimSpace(t.Body) == "" {
		miss("body", "Rédigez le texte de l’annonce.")
	}
	if t.AvailableOn == nil {
		miss("available_on", "Indiquez la date de disponibilité du logement.")
	} else if t.AvailableOn.Before(f.AsOf) {
		miss("available_on", "La date de disponibilité est passée.")
	}
	if t.RentCents <= 0 {
		miss("rent", "Indiquez le loyer hors charges.")
	}
	if t.Furnished != f.Asset.Furnished {
		miss("furnished", "L’annonce et la fiche du bien ne disent pas la même chose sur l’ameublement.")
	}
	dwelling := f.Asset.Dwelling()
	if t.ChargesMode == ChargesFlat && (!dwelling || !t.Furnished) {
		miss("charges_mode", "Un forfait de charges n’est possible que pour un logement meublé : choisissez des provisions régularisées chaque année.")
	}

	if dwelling {
		if f.Asset.SurfaceHundredthsM2 <= 0 {
			miss("surface", "Indiquez la surface habitable sur la fiche du bien.")
		}
		if f.MainRooms == nil {
			miss("main_rooms", "Indiquez le nombre de pièces principales sur la fiche du bien.")
		}
		if err := checkDPE(&c, f, asOf, rules, ps, miss); err != nil {
			return c, err
		}
		if f.Asset.ControlledZone {
			if err := checkRentControl(&c, f, asOf, rules, ps, miss); err != nil {
				return c, err
			}
		}
	}

	if r := f.Relocation; r != nil && r.Applies && f.Asset.Tense() {
		switch {
		case r.IndexMissing:
			c.Warnings = append(c.Warnings, Problem{Code: "relocation_index",
				Detail: "L’indice IRL qui révise le loyer du bail précédent n’est pas encore publié : le plafond de relocation sera vérifié à la création du bail."})
		case t.RentCents > r.LimitCents:
			limit := r.LimitCents
			c.Mentions.RelocationLimitCents = &limit
			c.Warnings = append(c.Warnings, Problem{Code: "rent_above_relocation",
				Detail: fmt.Sprintf("En zone tendue, le loyer ne peut dépasser celui du bail précédent révisé, soit %s, sauf exception (travaux, loyer sous-évalué) à justifier dans le bail.", document.Euros(limit))})
		default:
			limit := r.LimitCents
			c.Mentions.RelocationLimitCents = &limit
		}
	}

	kind := lease.KindUnfurnished
	switch {
	case !dwelling:
		kind = lease.KindBox
	case t.Furnished:
		kind = lease.KindFurnished
	}
	limit, capped, err := lease.DepositCap(kind, t.RentCents, asOf, ps)
	if err != nil {
		return c, err
	}
	if capped {
		c.Mentions.DepositCapCents = &limit
		if t.DepositCents > limit {
			miss("deposit", fmt.Sprintf("Le dépôt de garantie dépasse son plafond de %s.", document.Euros(limit)))
		}
	}
	c.Ready = len(c.Missing) == 0 && c.Forbidden == nil
	return c, nil
}

func checkDPE(c *Checks, f Facts, asOf period.Date, rules params.Listing, ps params.Set, miss func(string, string)) error {
	d := f.DPE
	if d == nil || d.EnergyClass == "" {
		miss("dpe", "Enregistrez le DPE du logement : l’annonce en reprend les classes.")
		return nil
	}
	c.Mentions.EnergyClass = d.EnergyClass
	c.Mentions.DPEExpiresOn = d.ExpiresOn
	// The DPE is handed over with the lease: it must still be valid on the
	// available-from date, not only today.
	if d.ExpiresOn != nil && d.ExpiresOn.Before(asOf) {
		miss("dpe_expired", "Le DPE ne sera plus valide à la date de disponibilité : faites-en réaliser un nouveau.")
	}
	if d.GESClass == "" {
		miss("ges_class", "Indiquez la classe GES du DPE.")
	} else {
		c.Mentions.GESClass = d.GESClass
	}
	if d.CostLowCents == nil || d.CostHighCents == nil || d.CostYear == nil {
		miss("energy_cost", "Indiquez l’estimation des coûts annuels d’énergie du DPE et l’année des prix.")
	} else {
		c.Mentions.EnergyCostLowCents, c.Mentions.EnergyCostHighCents, c.Mentions.EnergyCostYear = d.CostLowCents, d.CostHighCents, d.CostYear
		c.Mentions.EnergyCostYearFrom = d.CostYearFrom
	}
	// The worse of the two classes decides, as the DPE's own label does.
	worst := d.EnergyClass
	if d.GESClass > worst {
		worst = d.GESClass
	}
	if slices.Contains(rules.ExcessiveClasses, worst) {
		c.Mentions.ExcessiveWording = rules.ExcessiveWording
	}
	minClass, err := ps.MinDPEClass(asOf)
	if err != nil {
		return err
	}
	if worst > minClass {
		c.Forbidden = &Problem{Code: "dpe_forbidden",
			Detail: fmt.Sprintf("Un logement classé %s ne peut plus être loué à cette date : la classe %s au plus est exigée.", worst, minClass)}
	}
	return nil
}

func checkRentControl(c *Checks, f Facts, asOf period.Date, rules params.Listing, ps params.Set, miss func(string, string)) error {
	c.Mentions.RentControlled = true
	a := f.Asset
	ceilings, err := ps.ZoneCeiling(asOf)
	if err != nil {
		return err
	}
	maxPerM2, okMax := ceilings.PerSquareMetre(a.RentControlZone, a.RentControlCategory)
	refPerM2, okRef := rules.ReferenceRent.PerSquareMetre(a.RentControlZone, a.RentControlCategory)
	if !okMax || !okRef {
		miss("reference_rent", "Les loyers de référence de la zone et de la catégorie du bien ne sont pas encore dans les paramètres légaux.")
		return nil
	}
	c.Mentions.ReferenceRentPerM2, c.Mentions.ReferenceRentMaxPerM2 = &refPerM2, &maxPerM2
	if a.SurfaceHundredthsM2 <= 0 {
		return nil
	}
	ref, err := money.MulDivFloor(money.Cents(refPerM2), a.SurfaceHundredthsM2, 100)
	if err != nil {
		return err
	}
	ceiling, err := money.MulDivFloor(money.Cents(maxPerM2), a.SurfaceHundredthsM2, 100)
	if err != nil {
		return err
	}
	c.Mentions.ReferenceRentCents, c.Mentions.ReferenceRentMaxCents = &ref, &ceiling
	if f.Terms.RentCents > ceiling {
		miss("rent_above_ceiling", fmt.Sprintf("Le loyer dépasse le loyer de référence majoré de %s : un complément de loyer n’est pas pris en charge.", document.Euros(ceiling)))
	}
	return nil
}
