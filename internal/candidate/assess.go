package candidate

import (
	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/params"
)

// Roles of a person in a file.
const (
	RoleApplicant = "applicant"
	RoleGuarantor = "guarantor"
)

// bpScale is a whole, in basis points.
const bpScale = 10_000

// PersonFacts is what the assessment reads of a person: their role, their
// declared monthly income (nil when not entered) and the categories of the
// documents filed for them.
type PersonFacts struct {
	ID                 uuid.UUID    `json:"id"`
	Role               string       `json:"role"`
	MonthlyIncomeCents *money.Cents `json:"monthly_income_cents"`
	Categories         []string     `json:"categories"`
}

// PersonAssessment is a person's completeness: the categories required for
// their role that no document fills yet.
type PersonAssessment struct {
	PersonID uuid.UUID `json:"person_id"`
	Role     string    `json:"role" enums:"applicant,guarantor"`
	Missing  []string  `json:"missing"`
	Complete bool      `json:"complete"`
}

// Assessment is a file's completeness and its ratio of income to rent,
// shown without a threshold or a verdict (Q-145). A ratio is in basis
// points, rounded down, so it never overstates a candidate's means; it is
// absent when the rent including charges is unknown or nil, when the file
// has no applicant, or when an income it adds up is not entered. The rent
// is given whenever it is known, applicant or not.
type Assessment struct {
	People []PersonAssessment `json:"people"`
	// Complete is true when the file has an applicant and every person has
	// a document in each category required for their role.
	Complete bool `json:"complete"`
	// RentCents is the rent including charges the ratio is computed on.
	RentCents *money.Cents `json:"rent_cents,omitempty"`
	// ApplicantsIncomeCents and IncomeCents are the applicants' declared
	// monthly income, then with the guarantors', when every one is entered.
	ApplicantsIncomeCents *money.Cents `json:"applicants_income_cents,omitempty"`
	IncomeCents           *money.Cents `json:"income_cents,omitempty"`
	// RatioBP is the applicants' income over the rent; WithGuarantorsBP adds
	// the guarantors' income.
	RatioBP          *int64 `json:"ratio_bp,omitempty"`
	WithGuarantorsBP *int64 `json:"with_guarantors_bp,omitempty"`
}

// Assess computes a file's completeness against the document rules in
// force, and its ratios against rent (the rent including charges, nil when
// unknown). It is pure: the caller reads the people, the rules and the rent.
func Assess(people []PersonFacts, rules params.CandidateDocuments, rent *money.Cents) (Assessment, error) {
	a := Assessment{People: make([]PersonAssessment, 0, len(people)), Complete: true}
	var applicants, all money.Cents
	applicantsKnown, allKnown, hasApplicant := true, true, false
	for _, p := range people {
		have := map[string]bool{}
		for _, c := range p.Categories {
			have[c] = true
		}
		pa := PersonAssessment{PersonID: p.ID, Role: p.Role, Missing: []string{}}
		for _, code := range rules.Required[p.Role] {
			if !have[code] {
				pa.Missing = append(pa.Missing, code)
			}
		}
		pa.Complete = len(pa.Missing) == 0
		a.Complete = a.Complete && pa.Complete
		a.People = append(a.People, pa)

		if p.Role == RoleApplicant {
			hasApplicant = true
		}
		if p.MonthlyIncomeCents == nil {
			allKnown = false
			if p.Role == RoleApplicant {
				applicantsKnown = false
			}
			continue
		}
		all += *p.MonthlyIncomeCents
		if p.Role == RoleApplicant {
			applicants += *p.MonthlyIncomeCents
		}
	}
	a.Complete = a.Complete && hasApplicant
	// The rent is shown as soon as it is known, before any applicant; the
	// ratios need an applicant.
	if rent != nil && *rent > 0 {
		r := *rent
		a.RentCents = &r
	}
	if !hasApplicant {
		return a, nil
	}
	if applicantsKnown {
		v := applicants
		a.ApplicantsIncomeCents = &v
	}
	if allKnown {
		v := all
		a.IncomeCents = &v
	}
	if a.RentCents == nil {
		return a, nil
	}
	r := *a.RentCents
	ratio := func(income *money.Cents) (*int64, error) {
		if income == nil {
			return nil, nil
		}
		bp, err := money.MulDivFloor(*income, bpScale, int64(r))
		if err != nil {
			return nil, err
		}
		v := int64(bp)
		return &v, nil
	}
	var err error
	if a.RatioBP, err = ratio(a.ApplicantsIncomeCents); err != nil {
		return a, err
	}
	a.WithGuarantorsBP, err = ratio(a.IncomeCents)
	return a, err
}
