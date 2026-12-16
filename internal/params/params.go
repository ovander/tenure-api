// Package params holds the legal parameter set with effective dates
// (RENT-BE-001 §7). Every legal constant used by a calculation is read from a
// Set as of the date the calculation concerns, so a 2025 figure recomputed in
// 2027 still uses the 2025 values. The Set is plain data: slice 1 loads it
// from fixtures, slice 2 from the legal_params table.
package params

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"

	"github.com/ovander/tenure-api/internal/period"
)

// Keys of the parameters the calculation engine reads.
const (
	KeyMicroFoncierThreshold = "micro_foncier_threshold_cents"
	KeyMicroFoncierAllowance = "micro_foncier_allowance_pct"
	KeyForfait222            = "forfait_222_cents"
	KeyDeficitGlobalCap      = "deficit_global_cap_cents"
	KeyDeficitCarryForward   = "deficit_carryforward_years"
	KeyCompletionWindowDays  = "inventory.completion_window_days"
	KeyHeatingWindowMonths   = "inventory.heating_window_months"
	KeyHeatingSeasonStart    = "heating_season.start_month"
	KeyHeatingSeasonEnd      = "heating_season.end_month"
	KeyDepositMaxUnfurnished = "deposit_max_months.unfurnished"
	KeyDepositMaxFurnished   = "deposit_max_months.furnished"
	KeyDepositMaxMobility    = "deposit_max_months.mobility"
	KeyRegularisationSpread  = "regularisation_spread_after_months"
	// KeyRegularisationInstalments is how many monthly instalments a late
	// regularisation balance is spread over (loi 89-462 art. 23).
	KeyRegularisationInstalments = "regularisation_spread_instalments"
	KeyReceiptReminderDays       = "receipt_due_days_before_reminder"
	KeyIRLCap                    = "irl_cap"
	KeyRentControlZoneCeiling    = "rent_control.zone_ceiling"
	KeyRentControlRelocation     = "rent_control.relocation_rule"
	KeyPreviousRent              = "rent_control.previous_rent"
	KeyForm2044LineMap           = "form_2044_line_map"
	// KeyForm2044SCILineMap is the 2044 section of the shares of
	// partnerships that hold property (Q-133, Q-135), per income year.
	KeyForm2044SCILineMap   = "form_2044_sci_line_map"
	KeyDepositWarningBox    = "deposit_warning_months.box"
	KeyDiagnostics          = "diagnostics"
	KeyRentalMinDPEClass    = "rental_min_dpe_class"
	KeyMobilityTerm         = "mobility_term_months"
	KeyLeaseTerm            = "lease_term_months"
	KeySupportingDocsMonths = "regularisation_supporting_docs_months"
	KeyReelLockYears        = "reel_option_lock_years"
	// Deposit restitution (RENT-INV-001 §6, §7), seeded by inventory slice 2.
	KeyDepositReturnConforming     = "deposit.return_months.conforming"
	KeyDepositReturnWithDeductions = "deposit.return_months.with_deductions"
	KeyDepositCollectiveHoldback   = "deposit.collective_holdback_bp"
	KeyDepositHoldbackBalance      = "deposit.holdback_balance_months_after_approval"
	KeyDepositLatePenalty          = "deposit.late_penalty_bp_of_rent"
	// Lease end (RENT-SPEC-010), seeded by migration 000017.
	KeyNoticeTenant  = "notice_months.tenant"
	KeyNoticeOwner   = "notice_months.owner"
	KeyNoticeReasons = "notice.reasons"
	// Renewal with rent re-evaluation (loi 89-462 art. 17-2), seeded by
	// migration 000018.
	KeyReevaluation = "renewal.reevaluation"
	// KeyRecovery is the escalation of unpaid rent (RENT-SPEC-011, Q-121).
	KeyRecovery = "recovery.escalation"
	// KeyRecoveryPlan is the payment plan of unpaid rent (RENT-SPEC-011, Q-122).
	KeyRecoveryPlan = "recovery.plan"
	// KeyBank is the bank reconciliation (RENT-SPEC-013, Q-123).
	KeyBank = "bank.reconciliation"
	// KeyOverview is the thresholds of the month cockpit (RENT-FE-001 §4b,
	// Q-139).
	KeyOverview = "overview.cockpit"
	// KeyOverviewSetup is when a blocked draft lease reaches the cockpit
	// (RENT-FE-001 §4c, Q-140).
	KeyOverviewSetup = "overview.setup"
	// KeyListing is what an asset's listing must show (RENT-SPEC-023,
	// Q-144).
	KeyListing = "listing"
	// KeyCandidateDocuments is what a landlord may ask of a candidate and
	// their guarantor, by category, and what a complete file holds; and
	// KeyCandidateRetention the months a candidate's data outlives the
	// decision (RENT-SPEC-023, Q-145).
	KeyCandidateDocuments = "candidate.documents"
	KeyCandidateRetention = "candidate.retention_months"
	// KeyBankMatching is how bank credits are matched to rent (Q-124).
	KeyBankMatching = "bank.matching"
	// KeyBankCharges is how bank debits are matched to charges (Q-125).
	KeyBankCharges = "bank.charges"
	// KeyLedgerChart is the chart of accounts of the owner's journal (Q-127).
	KeyLedgerChart = "ledger.chart"
	// KeyDashboardAging is how the dashboard ages the arrears (Q-129).
	KeyDashboardAging = "dashboard.aging"
	// KeyLedgerCapitalised is the account of the improvements capitalised
	// on an asset (Q-130).
	KeyLedgerCapitalised = "ledger.capitalised"
	// KeyMaintenanceRecurring is, per kind of recurring maintenance, its
	// interval and who must have it done (RENT-SPEC-015, Q-131).
	KeyMaintenanceRecurring = "maintenance.recurring"
	// KeyTaxImprovementDeductible lists the asset kinds whose improvement
	// works are deductible (CGI art. 31, I-1° b; Q-130).
	KeyTaxImprovementDeductible = "tax.improvement_deductible"
	// KeyMaintenanceChimney is the chimney sweeping rhythm by fuel (Q-131).
	KeyMaintenanceChimney = "maintenance.chimney"
	// KeyBICComponents is the default component grid of an asset let
	// furnished under the réel (Q-132); KeyBICFurniture the default duration
	// of furniture; KeyBICSmallEquipment the threshold under which an item is
	// expensed; KeyBICAcquisitionCosts whether acquisition costs are
	// capitalised.
	KeyBICComponents       = "bic.components"
	KeyBICFurniture        = "bic.furniture"
	KeyBICSmallEquipment   = "bic.small_equipment"
	KeyBICAcquisitionCosts = "bic.acquisition_costs"
	// KeyBICMicro is the micro-BIC regime of long-term furnished letting:
	// its abatement, minimum and receipts threshold (Q-132).
	KeyBICMicro = "bic.micro"
	// KeyBICDeficitYears is how many years a deficit of furnished letting
	// is carried on later results (Q-132).
	KeyBICDeficitYears = "bic.deficit_years"
	// KeyLedgerCapitalisedConstruction is the account of construction,
	// reconstruction and enlargement works (Q-130).
	KeyLedgerCapitalisedConstruction = "ledger.capitalised_construction"
)

// ErrNotFound is returned when no entry of a key is effective at the date
// asked, or when no 2044 map exists for a millésime.
var ErrNotFound = errors.New("params: no effective value")

// ErrDuplicate is returned by New for two entries of one key, date (and, for
// the 2044 map, income year).
var ErrDuplicate = errors.New("params: duplicate entry")

// Entry is one effective-dated value of a parameter, as stored in legal_params.
type Entry struct {
	Key           string          `json:"key"`
	EffectiveFrom period.Date     `json:"effective_from" swaggertype:"string" format:"date"`
	Value         json.RawMessage `json:"value" swaggertype:"object"`
	Source        string          `json:"source"`
	SourceURL     string          `json:"source_url"`
}

// Set is an immutable collection of entries.
type Set struct {
	entries map[string][]Entry // sorted by EffectiveFrom ascending
}

// New builds a Set, rejecting an entry without key, date, value or source,
// and two entries of one key with the same effective date (two
// form_2044_line_map entries may share a date when their income years differ).
func New(entries ...Entry) (Set, error) {
	s := Set{entries: map[string][]Entry{}}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Key == "" || e.EffectiveFrom.IsZero() || len(e.Value) == 0 || e.Source == "" {
			return Set{}, fmt.Errorf("params: incomplete entry %q", e.Key)
		}
		id := e.Key + "@" + e.EffectiveFrom.String()
		if e.Key == KeyForm2044LineMap {
			var m LineMap
			if err := json.Unmarshal(e.Value, &m); err != nil || m.TaxYear == 0 || m.Millesime == 0 ||
				len(m.Lines) == 0 || len(m.IncomeLines) == 0 || len(m.InterestLines) == 0 {
				return Set{}, fmt.Errorf("params: invalid %s entry", KeyForm2044LineMap)
			}
			id += fmt.Sprintf("#%d", m.TaxYear)
		}
		if seen[id] {
			return Set{}, fmt.Errorf("%w %s", ErrDuplicate, id)
		}
		seen[id] = true
		s.entries[e.Key] = append(s.entries[e.Key], e)
	}
	for k := range s.entries {
		sort.SliceStable(s.entries[k], func(i, j int) bool {
			return s.entries[k][i].EffectiveFrom.Before(s.entries[k][j].EffectiveFrom)
		})
	}
	return s, nil
}

// File is the JSON layout of a fixture file.
type File struct {
	Entries []Entry `json:"entries"`
}

// Load reads one or more fixture files and merges them into one Set.
func Load(readers ...io.Reader) (Set, error) {
	var all []Entry
	for _, r := range readers {
		var f File
		dec := json.NewDecoder(r)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			return Set{}, fmt.Errorf("params: decode: %w", err)
		}
		all = append(all, f.Entries...)
	}
	return New(all...)
}

// Entries returns every entry, ordered by key then effective date.
func (s Set) Entries() []Entry {
	keys := make([]string, 0, len(s.entries))
	for k := range s.entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Entry
	for _, k := range keys {
		out = append(out, s.entries[k]...)
	}
	return out
}

// Until returns the Set restricted to entries effective on or before d. The
// golden tests of a tax year use it, so a value dated in a later year can never
// change an earlier year's result.
func (s Set) Until(d period.Date) Set {
	var kept []Entry
	for _, e := range s.Entries() {
		if !e.EffectiveFrom.After(d) {
			kept = append(kept, e)
		}
	}
	out, _ := New(kept...) // a subset of a valid set is valid
	return out
}

// With returns a copy of s with extra entries added (used by tests and by
// what-if computations; never by an issued document).
func (s Set) With(extra ...Entry) (Set, error) {
	return New(append(s.Entries(), extra...)...)
}

// Lookup returns the entry of key in force on asOf: the latest one whose
// effective date is not after asOf.
func (s Set) Lookup(key string, asOf period.Date) (Entry, error) {
	list := s.entries[key]
	for i := len(list) - 1; i >= 0; i-- {
		if !list[i].EffectiveFrom.After(asOf) {
			return list[i], nil
		}
	}
	return Entry{}, fmt.Errorf("%w: %s on %s", ErrNotFound, key, asOf)
}

// Decode looks key up as of asOf and decodes its value into v.
func (s Set) Decode(key string, asOf period.Date, v any) error {
	e, err := s.Lookup(key, asOf)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(e.Value, v); err != nil {
		return fmt.Errorf("params: %s: %w", key, err)
	}
	return nil
}

// Int64 returns the integer value of key in force on asOf.
func (s Set) Int64(key string, asOf period.Date) (int64, error) {
	var v int64
	err := s.Decode(key, asOf, &v)
	return v, err
}

// Cap is the national cap on the IRL variation itself (irl_cap), as the
// 2022–2024 « bouclier » was: when Applies, the index variation used in a
// revision may not exceed RateBP basis points, whatever the asset.
type Cap struct {
	Applies bool  `json:"applies"`
	RateBP  int64 `json:"rate_bp"`
}

// IRLCap returns the national cap in force on asOf.
func (s Set) IRLCap(asOf period.Date) (Cap, error) {
	var c Cap
	err := s.Decode(KeyIRLCap, asOf, &c)
	return c, err
}

// ZoneCeiling is the rent-control ceiling table (rent_control.zone_ceiling):
// the loyer de référence majoré in cents per m² per month, by zone and then by
// category. It applies only to assets with controlled_zone set; the
// relocation rule applies to tense assets (Q-102).
type ZoneCeiling struct {
	Zones map[string]map[string]int64 `json:"zones"`
}

// PerSquareMetre returns the ceiling of zone and category, and false when the
// table has no value for them.
func (z ZoneCeiling) PerSquareMetre(zone, category string) (int64, bool) {
	v, ok := z.Zones[zone][category]
	return v, ok
}

// ZoneCeiling returns the ceiling table in force on asOf.
func (s Set) ZoneCeiling(asOf period.Date) (ZoneCeiling, error) {
	var z ZoneCeiling
	err := s.Decode(KeyRentControlZoneCeiling, asOf, &z)
	return z, err
}

// RelocationRule is rent_control.relocation_rule: when Applies, the rent of a
// new lease on a controlled-zone asset may not exceed the previous lease's
// rent revised by IRL, unless the lease records an exemption.
type RelocationRule struct {
	Applies bool `json:"applies"`
}

// PreviousRent is how long a dwelling must have had no tenant for the
// previous tenant's rent no longer to apply to a new lease in a zone tendue
// (décret 2015-587, #364).
type PreviousRent struct {
	VacancyMonths int `json:"vacancy_months"`
}

// PreviousRent returns the previous-rent rule in force on asOf.
func (s Set) PreviousRent(asOf period.Date) (PreviousRent, error) {
	var r PreviousRent
	err := s.Decode(KeyPreviousRent, asOf, &r)
	return r, err
}

// RelocationRule returns the relocation rule in force on asOf.
func (s Set) RelocationRule(asOf period.Date) (RelocationRule, error) {
	var r RelocationRule
	err := s.Decode(KeyRentControlRelocation, asOf, &r)
	return r, err
}

// Diagnostics is the diagnostics rule (Q-23): the kinds a lease needs by
// asset family ("dwelling", "box"), the validity of each kind in months (0:
// no expiry), and the date before which a DPE is void whatever its age.
type Diagnostics struct {
	Required       map[string][]string `json:"required"`
	ValidityMonths map[string]int      `json:"validity_months"`
	DPEMinDoneOn   period.Date         `json:"dpe_min_done_on"`
}

// Diagnostics returns the diagnostics rule in force on asOf.
func (s Set) Diagnostics(asOf period.Date) (Diagnostics, error) {
	var d Diagnostics
	err := s.Decode(KeyDiagnostics, asOf, &d)
	return d, err
}

// MinDPEClass returns the worst DPE class a dwelling may have to be let on
// asOf (« A » best, « G » worst).
func (s Set) MinDPEClass(asOf period.Date) (string, error) {
	var c string
	err := s.Decode(KeyRentalMinDPEClass, asOf, &c)
	return c, err
}

// DepositReturn holds the deposit restitution rules (loi 89-462 art. 22,
// RENT-INV-001 §6): the months after the return of the keys, without and with
// a retained deduction; the holdback allowed in a collective building, in
// basis points of the deposit, and the months after the approval of the
// accounts to pay its balance; the late penalty per started month, in basis
// points of the monthly rent excluding charges.
type DepositReturn struct {
	ConformingMonths      int
	WithDeductionsMonths  int
	CollectiveHoldbackBP  int64
	HoldbackBalanceMonths int
	LatePenaltyBP         int64
}

// DepositReturn returns the restitution rules in force on asOf; every key
// must be present.
func (s Set) DepositReturn(asOf period.Date) (DepositReturn, error) {
	var r DepositReturn
	ints := []struct {
		key string
		dst *int64
	}{{KeyDepositCollectiveHoldback, &r.CollectiveHoldbackBP}, {KeyDepositLatePenalty, &r.LatePenaltyBP}}
	for _, x := range ints {
		v, err := s.Int64(x.key, asOf)
		if err != nil {
			return DepositReturn{}, err
		}
		*x.dst = v
	}
	months := []struct {
		key string
		dst *int
	}{{KeyDepositReturnConforming, &r.ConformingMonths}, {KeyDepositReturnWithDeductions, &r.WithDeductionsMonths},
		{KeyDepositHoldbackBalance, &r.HoldbackBalanceMonths}}
	for _, x := range months {
		v, err := s.Int64(x.key, asOf)
		if err != nil {
			return DepositReturn{}, err
		}
		*x.dst = int(v)
	}
	return r, nil
}

// Range is an inclusive integer range.
type Range struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// LeaseTerms are the standard terms of a lease, in months (loi 89-462
// art. 10 and 25-7): what the web form proposes; the parties may agree a
// longer one. A mobility lease has its range in MobilityTerm.
type LeaseTerms struct {
	Unfurnished           int `json:"unfurnished"`
	UnfurnishedLegalOwner int `json:"unfurnished_legal_owner"`
	Furnished             int `json:"furnished"`
	FurnishedStudent      int `json:"furnished_student"`
}

// LeaseTerm returns the standard lease terms in force on asOf.
func (s Set) LeaseTerm(asOf period.Date) (LeaseTerms, error) {
	var t LeaseTerms
	err := s.Decode(KeyLeaseTerm, asOf, &t)
	return t, err
}

// MobilityTerm returns the allowed term of a bail mobilité, in months.
func (s Set) MobilityTerm(asOf period.Date) (Range, error) {
	var r Range
	err := s.Decode(KeyMobilityTerm, asOf, &r)
	return r, err
}

// LineMap is the form 2044 map of one millésime: category → line ("" when the
// category is deliberately not on the form, for example a recoverable charge),
// and the role of each line, so that no line number is written in Go code.
type LineMap struct {
	// TaxYear is the income year the map is for; it is the lookup key.
	TaxYear int `json:"tax_year"`
	// Millesime is the form's year (TaxYear + 1), a label only.
	Millesime int               `json:"millesime"`
	Lines     map[string]string `json:"lines"`
	// IncomeLines are the receipt lines (211, 212, 213 on the form).
	IncomeLines []string `json:"income_lines"`
	// InterestLines are the loan lines (250), which cannot create a deficit
	// against global income.
	InterestLines []string `json:"interest_lines"`
	// SubtractedLines are expense lines that reduce the expenses (230).
	SubtractedLines []string `json:"subtracted_lines"`
}

// Has reports whether line is one of lines.
func Has(lines []string, line string) bool {
	for _, l := range lines {
		if l == line {
			return true
		}
	}
	return false
}

// Form2044LineMap returns the map for income year taxYear (OPEN-QUESTIONS
// Q-31: every tax parameter is keyed by income year, the millésime is a
// label). When several entries carry that year, the latest effective one wins.
// A missing year is ErrNotFound: tax.Lines and the tax.annual pre-check refuse
// to compute without it.
func (s Set) Form2044LineMap(taxYear int) (LineMap, error) {
	list := s.entries[KeyForm2044LineMap]
	for i := len(list) - 1; i >= 0; i-- {
		var m LineMap
		if err := json.Unmarshal(list[i].Value, &m); err != nil {
			return LineMap{}, err
		}
		if m.TaxYear == taxYear {
			return m, nil
		}
	}
	return LineMap{}, fmt.Errorf("%w: %s for income year %d", ErrNotFound, KeyForm2044LineMap, taxYear)
}

// SCILineMap is the 2044 section an associate's SCI shares go to, for one
// income year (Q-135): the lines of gross income, of expenses other than
// interest, of interest (the SCI's and the associate's own loan for the
// parts) and of the result.
type SCILineMap struct {
	TaxYear   int    `json:"tax_year"`
	Millesime int    `json:"millesime"`
	Income    string `json:"income"`
	Expenses  string `json:"expenses"`
	Interest  string `json:"interest"`
	Net       string `json:"net"`
}

// Form2044SCILineMap returns the SCI section of income year taxYear; a
// missing year is ErrNotFound, as for Form2044LineMap.
func (s Set) Form2044SCILineMap(taxYear int) (SCILineMap, error) {
	list := s.entries[KeyForm2044SCILineMap]
	for i := len(list) - 1; i >= 0; i-- {
		var m SCILineMap
		if err := json.Unmarshal(list[i].Value, &m); err != nil {
			return SCILineMap{}, err
		}
		if m.TaxYear == taxYear && m.Income != "" && m.Expenses != "" && m.Interest != "" && m.Net != "" {
			return m, nil
		}
	}
	return SCILineMap{}, fmt.Errorf("%w: %s for income year %d", ErrNotFound, KeyForm2044SCILineMap, taxYear)
}

// TaxYearEnd is the date the parameters of income year taxYear are read at:
// 31 December of that year.
func TaxYearEnd(taxYear int) period.Date { return period.NewDate(taxYear, 12, 31) }

// NoticeMonths are the notice periods, in months, by lease kind (loi 89-462
// art. 15 and 25-8; the mobility lease art. 25-12): the tenant's for an
// unfurnished lease, its reduced period, and the furnished and mobility
// ones; the owner's lead time before the term for an unfurnished and a
// furnished lease.
type NoticeMonths struct {
	Unfurnished int `json:"unfurnished"`
	Reduced     int `json:"reduced"`
	Furnished   int `json:"furnished"`
	Mobility    int `json:"mobility"`
}

// NoticeReasons are the legal grounds a notice names (loi 89-462 art. 15):
// those that reduce a tenant's notice on an unfurnished lease, the owner's
// grounds, and who may be the beneficiary of a repossession.
type NoticeReasons struct {
	TenantReduced             []string `json:"tenant_reduced"`
	Owner                     []string `json:"owner"`
	RepossessionBeneficiaries []string `json:"repossession_beneficiaries"`
}

// NoticeRules are the rules of a notice in force on a date.
type NoticeRules struct {
	Tenant  NoticeMonths
	Owner   NoticeMonths
	Reasons NoticeReasons
}

// Notice returns the notice rules in force on asOf.
func (s Set) Notice(asOf period.Date) (NoticeRules, error) {
	var r NoticeRules
	if err := s.Decode(KeyNoticeTenant, asOf, &r.Tenant); err != nil {
		return NoticeRules{}, err
	}
	if err := s.Decode(KeyNoticeOwner, asOf, &r.Owner); err != nil {
		return NoticeRules{}, err
	}
	if err := s.Decode(KeyNoticeReasons, asOf, &r.Reasons); err != nil {
		return NoticeRules{}, err
	}
	return r, nil
}

// Reevaluation are the rules of a rent re-evaluation at renewal (loi 89-462
// art. 17-2, Q-120): the proposal's lead time before the term, the rent
// references it needs (more in a large agglomeration), the yearly steps of
// the increase (thirds, sixths for a six-year lease or an increase above the
// threshold), and the zone tendue cap on the increase.
type Reevaluation struct {
	LeadMonths                      int   `json:"lead_months"`
	MinReferences                   int   `json:"min_references"`
	MinReferencesLargeAgglomeration int   `json:"min_references_large_agglomeration"`
	StepsShort                      int   `json:"steps_short"`
	StepsLong                       int   `json:"steps_long"`
	LongTermMonths                  int   `json:"long_term_months"`
	IncreaseThresholdBP             int64 `json:"increase_threshold_bp"`
	TenseZoneCapBP                  int64 `json:"tense_zone_cap_bp"`
}

// Reevaluation returns the re-evaluation rules in force on asOf.
func (s Set) Reevaluation(asOf period.Date) (Reevaluation, error) {
	var r Reevaluation
	err := s.Decode(KeyReevaluation, asOf, &r)
	return r, err
}

// Recovery is the escalation of unpaid rent (RENT-SPEC-011, Q-121): the days
// after the first unpaid due day for the formal notice and the insurer's
// claim, the months for informing a natural-person surety, the days from the
// formal notice to the commandement de payer and from it to its notice to
// the surety, and the delay of the clause résolutoire: ResolutionWeeks for a
// lease whose term began on or after ResolutionWeeksFrom, else
// FormerResolutionMonths.
type Recovery struct {
	FormalNoticeAfterDays   int    `json:"formal_notice_after_days"`
	CommandementAfterDays   int    `json:"commandement_after_days"`
	InsuranceClaimAfterDays int    `json:"insurance_claim_after_days"`
	SuretyNoticeAfterMonths int    `json:"surety_notice_after_months"`
	SuretyCommandementDays  int    `json:"surety_commandement_days"`
	ResolutionWeeks         int    `json:"resolution_weeks"`
	FormerResolutionMonths  int    `json:"former_resolution_months"`
	ResolutionWeeksFrom     string `json:"resolution_weeks_from"`
}

// Recovery returns the escalation of unpaid rent effective on asOf.
func (s Set) Recovery(asOf period.Date) (Recovery, error) {
	var r Recovery
	err := s.Decode(KeyRecovery, asOf, &r)
	return r, err
}

// RecoveryPlan is how a payment plan of unpaid rent is checked (RENT-SPEC-011,
// Q-122): an instalment counts as late GraceDays after its due day, and a
// plan has at most MaxInstalments instalments.
type RecoveryPlan struct {
	GraceDays      int `json:"grace_days"`
	MaxInstalments int `json:"max_instalments"`
}

// RecoveryPlan returns the payment-plan rules effective on asOf.
func (s Set) RecoveryPlan(asOf period.Date) (RecoveryPlan, error) {
	var r RecoveryPlan
	err := s.Decode(KeyRecoveryPlan, asOf, &r)
	return r, err
}

// Bank is the bank reconciliation (RENT-SPEC-013, Q-123): a line still
// unmatched UnmatchedAlertDays after its booking day is flagged.
type Bank struct {
	UnmatchedAlertDays int `json:"unmatched_alert_days"`
}

// Bank returns the bank reconciliation rules effective on asOf.
func (s Set) Bank(asOf period.Date) (Bank, error) {
	var r Bank
	err := s.Decode(KeyBank, asOf, &r)
	return r, err
}

// Overview is the thresholds of the month cockpit (RENT-FE-001 §4b, Q-139),
// business rules without a legal basis: a paid call's receipt is missing
// ReceiptDelayHours after the payment; the bank is behind when no line is
// booked in the period's last StatementGapDays; a call is overdue
// OverdueGraceDays after its due day; a failed job run is shown for
// JobWindowDays; an exercise is to regularise RegularisationAfterDays after
// its end; a diagnostic or a deposit deadline is watched ExpiringDays ahead.
type Overview struct {
	ReceiptDelayHours       int `json:"receipt_delay_hours"`
	StatementGapDays        int `json:"statement_gap_days"`
	OverdueGraceDays        int `json:"overdue_grace_days"`
	JobWindowDays           int `json:"job_window_days"`
	RegularisationAfterDays int `json:"regularisation_after_days"`
	ExpiringDays            int `json:"expiring_days"`
}

// Overview returns the cockpit thresholds effective on asOf.
func (s Set) Overview(asOf period.Date) (Overview, error) {
	var r Overview
	err := s.Decode(KeyOverview, asOf, &r)
	return r, err
}

// OverviewSetup is when a draft lease that its blockers stop reaches the
// month cockpit: DraftStartDays before its start (RENT-FE-001 §4c, Q-140), a
// business rule without a legal basis.
type OverviewSetup struct {
	DraftStartDays int `json:"draft_start_days"`
}

// OverviewSetup returns the rule effective on asOf.
func (s Set) OverviewSetup(asOf period.Date) (OverviewSetup, error) {
	var r OverviewSetup
	err := s.Decode(KeyOverviewSetup, asOf, &r)
	return r, err
}

// Listing is what an asset's listing must show (RENT-SPEC-023, Q-144): the
// DPE energy classes that carry ExcessiveWording, and the reference rent
// (loyer de référence, not majoré) in cents per m² per month by zone and
// category, read beside rent_control.zone_ceiling for a rent-controlled
// asset.
type Listing struct {
	ExcessiveClasses []string    `json:"excessive_classes"`
	ExcessiveWording string      `json:"excessive_wording"`
	ReferenceRent    ZoneCeiling `json:"reference_rent"`
}

// Listing returns the listing rules in force on asOf; the wording must be
// present.
func (s Set) Listing(asOf period.Date) (Listing, error) {
	var r Listing
	if err := s.Decode(KeyListing, asOf, &r); err != nil {
		return r, err
	}
	if r.ExcessiveWording == "" {
		return r, fmt.Errorf("params: %s has no excessive_wording", KeyListing)
	}
	return r, nil
}

// CandidateCategory is a category of documents a landlord may ask of a
// candidate (décret 2015-1437): its code, its French label and the kinds of
// document it takes.
type CandidateCategory struct {
	Code  string   `json:"code"`
	Label string   `json:"label"`
	Kinds []string `json:"kinds"`
}

// CandidateRoles are the roles of a person in a candidate file, each of
// which candidate.documents must require categories of.
var CandidateRoles = []string{"applicant", "guarantor"}

// CandidateDocuments is what a candidate file may hold (Q-145): the
// categories a document is filed under, and per person role (applicant,
// guarantor) the categories a complete file needs.
type CandidateDocuments struct {
	Categories []CandidateCategory `json:"categories"`
	Required   map[string][]string `json:"required"`
}

// Category returns the category of code, and whether there is one.
func (c CandidateDocuments) Category(code string) (CandidateCategory, bool) {
	for _, k := range c.Categories {
		if k.Code == code {
			return k, true
		}
	}
	return CandidateCategory{}, false
}

// CandidateDocuments returns the candidate document rules in force on asOf;
// every category is labelled, its code is unique, every role of
// CandidateRoles and no other requires at least one category, and every
// required one exists.
func (s Set) CandidateDocuments(asOf period.Date) (CandidateDocuments, error) {
	var r CandidateDocuments
	if err := s.Decode(KeyCandidateDocuments, asOf, &r); err != nil {
		return r, err
	}
	if len(r.Categories) == 0 {
		return r, fmt.Errorf("params: %s has no category", KeyCandidateDocuments)
	}
	codes := map[string]bool{}
	for _, c := range r.Categories {
		if c.Code == "" || c.Label == "" {
			return r, fmt.Errorf("params: %s has a category without code or label", KeyCandidateDocuments)
		}
		if codes[c.Code] {
			return r, fmt.Errorf("params: %s has category %q twice", KeyCandidateDocuments, c.Code)
		}
		codes[c.Code] = true
	}
	// Exactly the two roles of a file, each requiring something: a role
	// misspelled or left out would drop its requirements, and a file would
	// read as complete (fail closed).
	if len(r.Required) != len(CandidateRoles) {
		return r, fmt.Errorf("params: %s requires roles %v exactly", KeyCandidateDocuments, CandidateRoles)
	}
	for _, role := range CandidateRoles {
		if len(r.Required[role]) == 0 {
			return r, fmt.Errorf("params: %s requires no category of %s", KeyCandidateDocuments, role)
		}
	}
	for role, codes := range r.Required {
		for _, code := range codes {
			if _, ok := r.Category(code); !ok {
				return r, fmt.Errorf("params: %s requires unknown category %q of %s", KeyCandidateDocuments, code, role)
			}
		}
	}
	return r, nil
}

// BankMatching is how bank credits are matched to rent calls (RENT-SPEC-013,
// Q-124): a credit of the amount owed matches a call booked within
// WindowDays of its due day; a label naming a housing allowance holds one
// of AllowanceKeywords; a tenant's name is matched on its words of
// MinNameLength letters or more.
type BankMatching struct {
	WindowDays        int      `json:"window_days"`
	AllowanceKeywords []string `json:"allowance_keywords"`
	MinNameLength     int      `json:"min_name_length"`
}

// BankMatching returns the matching rules effective on asOf.
func (s Set) BankMatching(asOf period.Date) (BankMatching, error) {
	var r BankMatching
	err := s.Decode(KeyBankMatching, asOf, &r)
	return r, err
}

// BankCharges is how bank debits are matched to charges (RENT-SPEC-013,
// Q-125): a charge is suggested for a debit booked at most WindowDays from
// the day it was charged.
type BankCharges struct {
	WindowDays int `json:"window_days"`
}

// BankCharges returns the debit matching rules effective on asOf.
func (s Set) BankCharges(asOf period.Date) (BankCharges, error) {
	var r BankCharges
	err := s.Decode(KeyBankCharges, asOf, &r)
	return r, err
}

// LedgerAccount is an account of the owner's journal: its number in the
// plan comptable général and its label.
type LedgerAccount struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// LedgerChart is the chart of accounts of the owner's journal (RENT-SPEC-014,
// Q-127): the accounts by role (bank, tenants, rent, deposits, loans, ...),
// the account of each charge category, and the categories that are income
// (money received) rather than expenses.
type LedgerChart struct {
	Accounts         map[string]LedgerAccount `json:"accounts"`
	Categories       map[string]LedgerAccount `json:"categories"`
	IncomeCategories []string                 `json:"income_categories"`
}

// LedgerChart returns the chart of accounts effective on asOf.
func (s Set) LedgerChart(asOf period.Date) (LedgerChart, error) {
	var r LedgerChart
	err := s.Decode(KeyLedgerChart, asOf, &r)
	return r, err
}

// DashboardAging is how the dashboard ages the arrears (RENT-SPEC-016,
// Q-129): the upper bounds, in days past the due day, of each bucket but
// the last, which is open.
type DashboardAging struct {
	BucketsDays []int `json:"buckets_days"`
}

// DashboardAging returns the aging buckets effective on asOf.
func (s Set) DashboardAging(asOf period.Date) (DashboardAging, error) {
	var r DashboardAging
	err := s.Decode(KeyDashboardAging, asOf, &r)
	return r, err
}

// LedgerCapitalised is the account of the owner's journal that receives
// the improvement works capitalised on an asset, never deducted
// (RENT-SPEC-015, Q-130).
type LedgerCapitalised struct {
	Account LedgerAccount `json:"account"`
}

// LedgerCapitalised returns the account of improvements effective on asOf.
func (s Set) LedgerCapitalised(asOf period.Date) (LedgerCapitalised, error) {
	var r LedgerCapitalised
	err := s.Decode(KeyLedgerCapitalised, asOf, &r)
	return r, err
}

// MaintenanceKind is the legal rhythm of a kind of recurring maintenance
// and who must have it done: tenant or owner.
type MaintenanceKind struct {
	IntervalMonths int    `json:"interval_months"`
	Responsible    string `json:"responsible"`
}

// MaintenanceRecurring is the parameter maintenance.recurring, by kind
// (RENT-SPEC-015, Q-131).
type MaintenanceRecurring struct {
	Kinds map[string]MaintenanceKind `json:"kinds"`
}

// MaintenanceRecurring returns maintenance.recurring in force on asOf.
func (s Set) MaintenanceRecurring(asOf period.Date) (MaintenanceRecurring, error) {
	var r MaintenanceRecurring
	err := s.Decode(KeyMaintenanceRecurring, asOf, &r)
	return r, err
}

// ImprovementDeductible is the parameter tax.improvement_deductible: the
// asset kinds (dwellings) whose improvement works are deductible on line
// 224 of the 2044 (CGI art. 31, I-1° b; Q-130).
type ImprovementDeductible struct {
	AssetKinds []string `json:"asset_kinds"`
}

// ImprovementDeductible returns tax.improvement_deductible in force on asOf.
func (s Set) ImprovementDeductible(asOf period.Date) (ImprovementDeductible, error) {
	var r ImprovementDeductible
	err := s.Decode(KeyTaxImprovementDeductible, asOf, &r)
	return r, err
}

// LedgerCapitalisedConstruction returns ledger.capitalised_construction in
// force on asOf: the account of construction, reconstruction and
// enlargement works, never deducted (Q-130).
func (s Set) LedgerCapitalisedConstruction(asOf period.Date) (LedgerCapitalised, error) {
	var r LedgerCapitalised
	err := s.Decode(KeyLedgerCapitalisedConstruction, asOf, &r)
	return r, err
}

// MaintenanceChimney is the parameter maintenance.chimney: the months
// between two sweepings by fuel, and for a fuel it does not list (Q-131).
type MaintenanceChimney struct {
	DefaultMonths int            `json:"default_months"`
	Fuels         map[string]int `json:"fuels"`
}

// Months is the sweeping rhythm of a fuel.
func (c MaintenanceChimney) Months(fuel string) int {
	if m, ok := c.Fuels[fuel]; ok {
		return m
	}
	return c.DefaultMonths
}

// MaintenanceChimney returns maintenance.chimney in force on asOf.
func (s Set) MaintenanceChimney(asOf period.Date) (MaintenanceChimney, error) {
	var r MaintenanceChimney
	err := s.Decode(KeyMaintenanceChimney, asOf, &r)
	return r, err
}

// BICComponent is one line of the default component grid: its share of the
// depreciable cost in basis points and its duration in months (0: not
// depreciated, the land).
type BICComponent struct {
	Component string `json:"component"`
	ShareBP   int64  `json:"share_bp"`
	Months    int    `json:"months"`
}

// BICComponents is the parameter bic.components (Q-132).
type BICComponents struct {
	Lines []BICComponent `json:"lines"`
}

// BICComponents returns bic.components in force on asOf.
func (s Set) BICComponents(asOf period.Date) (BICComponents, error) {
	var r BICComponents
	err := s.Decode(KeyBICComponents, asOf, &r)
	return r, err
}

// BICFurniture is the parameter bic.furniture: the default duration of
// furniture in months (Q-132).
type BICFurniture struct {
	Months int `json:"months"`
}

// BICFurniture returns bic.furniture in force on asOf.
func (s Set) BICFurniture(asOf period.Date) (BICFurniture, error) {
	var r BICFurniture
	err := s.Decode(KeyBICFurniture, asOf, &r)
	return r, err
}

// BICSmallEquipment is the parameter bic.small_equipment: the cost under
// which an item is expensed rather than depreciated (Q-132).
type BICSmallEquipment struct {
	ThresholdCents int64 `json:"threshold_cents"`
}

// BICSmallEquipment returns bic.small_equipment in force on asOf.
func (s Set) BICSmallEquipment(asOf period.Date) (BICSmallEquipment, error) {
	var r BICSmallEquipment
	err := s.Decode(KeyBICSmallEquipment, asOf, &r)
	return r, err
}

// BICAcquisitionCosts is the parameter bic.acquisition_costs: whether the
// acquisition costs are capitalised by default (Q-132).
type BICAcquisitionCosts struct {
	Capitalise bool `json:"capitalise"`
}

// BICAcquisitionCosts returns bic.acquisition_costs in force on asOf.
func (s Set) BICAcquisitionCosts(asOf period.Date) (BICAcquisitionCosts, error) {
	var r BICAcquisitionCosts
	err := s.Decode(KeyBICAcquisitionCosts, asOf, &r)
	return r, err
}

// BICMicro is the parameter bic.micro: the abatement in basis points, its
// minimum, and the receipts up to which the micro regime applies (Q-132).
type BICMicro struct {
	AbatementBP           int64 `json:"abatement_bp"`
	MinimumAbatementCents int64 `json:"minimum_abatement_cents"`
	ThresholdCents        int64 `json:"threshold_cents"`
}

// BICMicro returns bic.micro in force on asOf.
func (s Set) BICMicro(asOf period.Date) (BICMicro, error) {
	var r BICMicro
	err := s.Decode(KeyBICMicro, asOf, &r)
	return r, err
}

// BICDeficitYears is the parameter bic.deficit_years (Q-132).
type BICDeficitYears struct {
	Years int `json:"years"`
}

// BICDeficitYears returns bic.deficit_years in force on asOf.
func (s Set) BICDeficitYears(asOf period.Date) (BICDeficitYears, error) {
	var r BICDeficitYears
	err := s.Decode(KeyBICDeficitYears, asOf, &r)
	return r, err
}
