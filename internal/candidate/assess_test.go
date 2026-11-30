package candidate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
)

func fixtureSet(t *testing.T) params.Set {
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

func rules(t *testing.T) params.CandidateDocuments {
	t.Helper()
	r, err := fixtureSet(t).CandidateDocuments(period.NewDate(2026, 11, 30))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func cents(c int64) *money.Cents { v := money.Cents(c); return &v }

func i64(v int64) *int64 { return &v }

func TestAssess(t *testing.T) {
	r := rules(t)
	all := slices.Clone(r.Required[RoleApplicant])
	app := uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	gua := uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	cases := []struct {
		name         string
		people       []PersonFacts
		rent         *money.Cents
		complete     bool
		ratio, withG *int64
		missing      map[uuid.UUID]int
	}{
		{name: "empty file", rent: cents(100000)},
		{name: "guarantor only", people: []PersonFacts{{ID: gua, Role: RoleGuarantor, MonthlyIncomeCents: cents(500000), Categories: all}},
			rent: cents(100000), missing: map[uuid.UUID]int{gua: 0}},
		{name: "applicant complete, ratio floored", people: []PersonFacts{{ID: app, Role: RoleApplicant, MonthlyIncomeCents: cents(333333), Categories: all}},
			rent: cents(100000), complete: true, ratio: i64(33333), withG: i64(33333), missing: map[uuid.UUID]int{app: 0}},
		{name: "missing category", people: []PersonFacts{{ID: app, Role: RoleApplicant, MonthlyIncomeCents: cents(300000), Categories: all[1:]}},
			rent: cents(100000), ratio: i64(30000), withG: i64(30000), missing: map[uuid.UUID]int{app: 1}},
		{name: "guarantor adds income", people: []PersonFacts{
			{ID: app, Role: RoleApplicant, MonthlyIncomeCents: cents(150000), Categories: all},
			{ID: gua, Role: RoleGuarantor, MonthlyIncomeCents: cents(450000), Categories: all}},
			rent: cents(100000), complete: true, ratio: i64(15000), withG: i64(60000), missing: map[uuid.UUID]int{app: 0, gua: 0}},
		{name: "guarantor income unknown", people: []PersonFacts{
			{ID: app, Role: RoleApplicant, MonthlyIncomeCents: cents(150000), Categories: all},
			{ID: gua, Role: RoleGuarantor, Categories: nil}},
			rent: cents(100000), ratio: i64(15000), missing: map[uuid.UUID]int{app: 0, gua: len(all)}},
		{name: "applicant income unknown", people: []PersonFacts{{ID: app, Role: RoleApplicant, Categories: all}},
			rent: cents(100000), complete: true, missing: map[uuid.UUID]int{app: 0}},
		{name: "no rent", people: []PersonFacts{{ID: app, Role: RoleApplicant, MonthlyIncomeCents: cents(300000), Categories: all}},
			complete: true, missing: map[uuid.UUID]int{app: 0}},
		{name: "zero rent", people: []PersonFacts{{ID: app, Role: RoleApplicant, MonthlyIncomeCents: cents(300000), Categories: all}},
			rent: cents(0), complete: true, missing: map[uuid.UUID]int{app: 0}},
		{name: "unknown category ignored", people: []PersonFacts{{ID: app, Role: RoleApplicant, MonthlyIncomeCents: cents(1), Categories: []string{"other"}}},
			rent: cents(3), ratio: i64(3333), withG: i64(3333), missing: map[uuid.UUID]int{app: len(all)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, err := Assess(c.people, r, c.rent)
			if err != nil {
				t.Fatal(err)
			}
			if a.Complete != c.complete {
				t.Errorf("complete = %v, want %v", a.Complete, c.complete)
			}
			// The rent is shown whenever it is known, with or without an
			// applicant; only the ratios need one.
			var wantRent *int64
			if c.rent != nil && *c.rent > 0 {
				wantRent = i64(int64(*c.rent))
			}
			var gotRent *int64
			if a.RentCents != nil {
				gotRent = i64(int64(*a.RentCents))
			}
			if !eq(gotRent, wantRent) {
				t.Errorf("rent = %v, want %v", show(gotRent), show(wantRent))
			}
			if !eq(a.RatioBP, c.ratio) || !eq(a.WithGuarantorsBP, c.withG) {
				t.Errorf("ratios = %v, %v; want %v, %v", show(a.RatioBP), show(a.WithGuarantorsBP), show(c.ratio), show(c.withG))
			}
			if len(a.People) != len(c.people) {
				t.Fatalf("people = %d", len(a.People))
			}
			for _, p := range a.People {
				if len(p.Missing) != c.missing[p.PersonID] || p.Complete != (len(p.Missing) == 0) {
					t.Errorf("%s missing %v, want %d", p.Role, p.Missing, c.missing[p.PersonID])
				}
			}
		})
	}
}

func eq(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func show(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func TestRulesRequireKnownCategories(t *testing.T) {
	r := rules(t)
	for _, role := range []string{RoleApplicant, RoleGuarantor} {
		if len(r.Required[role]) == 0 {
			t.Errorf("no category required of %s", role)
		}
	}
}

func TestFileInputValidate(t *testing.T) {
	l := uuid.New()
	for _, c := range []struct {
		name string
		in   FileInput
		bad  bool
	}{
		{"label", FileInput{Label: "  Dupont  "}, false},
		{"no label", FileInput{Label: " "}, true},
		{"long label", FileInput{Label: string(make([]rune, 121))}, true},
		{"rent without listing", FileInput{Label: "x", RentCents: cents(80000), ChargesCents: cents(5000)}, false},
		{"rent with listing", FileInput{Label: "x", ListingID: &l, RentCents: cents(80000)}, true},
		{"negative charges", FileInput{Label: "x", ChargesCents: cents(-1)}, true},
	} {
		in := c.in
		if got := len(in.validate()) > 0; got != c.bad {
			t.Errorf("%s: invalid = %v", c.name, got)
		}
	}
}

func TestPersonInputValidate(t *testing.T) {
	for _, c := range []struct {
		name string
		in   PersonInput
		bad  bool
	}{
		{"minimal", PersonInput{Role: RoleApplicant, LastName: "Exemple"}, false},
		{"full", PersonInput{Role: RoleGuarantor, FirstName: "Test", LastName: "Exemple", Email: "test@example.invalid", Phone: "+33 1 00 00 00 00", MonthlyIncomeCents: cents(200000)}, false},
		{"role", PersonInput{Role: "tenant", LastName: "Exemple"}, true},
		{"no name", PersonInput{Role: RoleApplicant}, true},
		{"email", PersonInput{Role: RoleApplicant, LastName: "Exemple", Email: "Test <test@example.invalid>"}, true},
		{"income", PersonInput{Role: RoleApplicant, LastName: "Exemple", MonthlyIncomeCents: cents(-1)}, true},
	} {
		in := c.in
		if got := len(in.validate()) > 0; got != c.bad {
			t.Errorf("%s: invalid = %v", c.name, got)
		}
	}
}

// TestLongFirstNameReportedOnItsField: the error of a first name over the
// limit is shown on first_name, not last_name (Graphify on #329).
func TestLongFirstNameReportedOnItsField(t *testing.T) {
	in := PersonInput{Role: RoleApplicant, FirstName: strings.Repeat("a", 101), LastName: "Exemple"}
	f := in.validate()
	if len(f) != 1 || f[0].Field != "first_name" {
		t.Errorf("errors %+v, want one on first_name", f)
	}
}
