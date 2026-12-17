package portfolio

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ovander/tenure-api/internal/period"
)

func ptr[T any](v T) *T { return &v }

// A DPE as recorded: its GES class and its estimate of energy costs.
func recorded(done time.Time) diagnosticRow {
	return diagnosticRow{Kind: string(DiagnosticDPE), DoneOn: &done, GESClass: ptr("E"),
		EnergyCostLow: ptr(int64(3)), EnergyCostHigh: ptr(int64(5)), EnergyCostYear: ptr(7)}
}

func TestKeepDPEFigures(t *testing.T) {
	done := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	other := done.AddDate(0, 1, 0)
	for _, c := range []struct {
		name                string
		upd                 diagnosticRow
		clearGES, clearCost bool
		ges                 bool // the GES class is there afterwards
		cost                bool // the estimate is there afterwards
	}{
		{"the same report, not restated: both kept", diagnosticRow{Kind: "dpe", DoneOn: &done}, false, false, true, true},
		{"the GES class cleared, the estimate kept", diagnosticRow{Kind: "dpe", DoneOn: &done}, true, false, false, true},
		{"the estimate cleared, the GES class kept", diagnosticRow{Kind: "dpe", DoneOn: &done}, false, true, true, false},
		{"both cleared", diagnosticRow{Kind: "dpe", DoneOn: &done}, true, true, false, false},
		{"another report starts without them", diagnosticRow{Kind: "dpe", DoneOn: &other}, false, false, false, false},
	} {
		d := c.upd
		keepDPEFigures(&d, recorded(done), c.clearGES, c.clearCost)
		if (d.GESClass != nil) != c.ges || (d.EnergyCostLow != nil) != c.cost || (d.EnergyCostHigh != nil) != c.cost || (d.EnergyCostYear != nil) != c.cost {
			t.Errorf("%s: ges %s cost %s/%s/%s", c.name, show(d.GESClass), show(d.EnergyCostLow), show(d.EnergyCostHigh), show(d.EnergyCostYear))
		}
	}
	// A figure restated replaces the recorded one, whatever the flags.
	d := diagnosticRow{Kind: "dpe", DoneOn: &done, GESClass: ptr("B")}
	keepDPEFigures(&d, recorded(done), false, false)
	if d.GESClass == nil || *d.GESClass != "B" || d.EnergyCostLow == nil {
		t.Errorf("restated: ges %s cost %s", show(d.GESClass), show(d.EnergyCostLow))
	}
}

// show is a figure as a failure reads it: its value, or « none ».
func show[T any](p *T) string {
	if p == nil {
		return "none"
	}
	return fmt.Sprint(*p)
}

func TestValidateClears(t *testing.T) {
	on := period.NewDate(2026, time.March, 1)
	dpe := DiagnosticInput{Kind: DiagnosticDPE, DoneOn: &on, Result: "D"}
	fields := func(up DiagnosticUpdate) map[string]bool {
		m := map[string]bool{}
		for _, f := range validateClears(up) {
			m[f.Field] = true
		}
		return m
	}
	if m := fields(DiagnosticUpdate{DiagnosticInput: dpe, ClearGESClass: true, ClearEnergyCost: true}); len(m) != 0 {
		t.Errorf("both cleared on a DPE: %v", m)
	}
	if m := fields(DiagnosticUpdate{DiagnosticInput: dpe}); len(m) != 0 {
		t.Errorf("no clear: %v", m)
	}
	withGES := dpe
	withGES.GESClass = ptr("C")
	if m := fields(DiagnosticUpdate{DiagnosticInput: withGES, ClearGESClass: true}); !m["clear_ges_class"] {
		t.Errorf("a GES class given and cleared: %v", m)
	}
	withCost := dpe
	withCost.EnergyCostYear = ptr(7)
	if m := fields(DiagnosticUpdate{DiagnosticInput: withCost, ClearEnergyCost: true}); !m["clear_energy_cost"] {
		t.Errorf("an estimate given and cleared: %v", m)
	}
	erp := DiagnosticInput{Kind: DiagnosticERP, DoneOn: &on}
	if m := fields(DiagnosticUpdate{DiagnosticInput: erp, ClearGESClass: true, ClearEnergyCost: true}); !m["clear_ges_class"] || !m["clear_energy_cost"] {
		t.Errorf("an ERP has no DPE figures: %v", m)
	}
	notRequired := DiagnosticInput{Kind: DiagnosticDPE, NotRequiredReason: "box"}
	if m := fields(DiagnosticUpdate{DiagnosticInput: notRequired, ClearGESClass: true}); !m["clear_ges_class"] {
		t.Errorf("a DPE declared not required: %v", m)
	}
}

// A DPE's prices may cover a period: energy_cost_year_from, the first year,
// goes with an estimate and is at most energy_cost_year, the last (#371).
func TestValidateDiagnosticPricePeriod(t *testing.T) {
	s := Service{Now: func() time.Time { return time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) }}
	done := period.NewDate(2026, 11, 1)
	base := DiagnosticInput{Kind: DiagnosticDPE, DoneOn: &done, Result: "D",
		EnergyCostLowCents: ptr(int64(90000)), EnergyCostHighCents: ptr(int64(124000)), EnergyCostYear: ptr(2023)}
	for _, c := range []struct {
		name string
		from *int
		yr   *int
		bad  bool
	}{
		{"one year", nil, ptr(2023), false},
		{"a period", ptr(2021), ptr(2023), false},
		{"the same year twice", ptr(2023), ptr(2023), false},
		{"first after last", ptr(2024), ptr(2023), true},
		{"first not positive", ptr(0), ptr(2023), true},
	} {
		in := base
		in.EnergyCostYearFrom, in.EnergyCostYear = c.from, c.yr
		bad := false
		for _, f := range s.validateDiagnostic(&in) {
			bad = bad || f.Field == "energy_cost_year_from"
			// The message says what is wrong, not the rule (Graphify, #372).
			if f.Field == "energy_cost_year_from" && !strings.Contains(f.Message, "ne peut pas suivre") {
				t.Errorf("%s: message %q", c.name, f.Message)
			}
		}
		if bad != c.bad {
			t.Errorf("%s: energy_cost_year_from refused = %v, want %v", c.name, bad, c.bad)
		}
		// A single year has one form: no first year (Graphify, #372).
		if c.name == "the same year twice" && in.EnergyCostYearFrom != nil {
			t.Errorf("the same year twice keeps a first year %d", *in.EnergyCostYearFrom)
		}
	}
	// A missing last year is reported once, not again for the first year
	// (Graphify cleanup, #372).
	noYear := base
	noYear.EnergyCostYear, noYear.EnergyCostYearFrom = nil, ptr(2021)
	n := 0
	for _, f := range s.validateDiagnostic(&noYear) {
		if f.Field == "energy_cost_low_cents" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("a missing last year reported %d times", n)
	}
	// Without an estimate, no first year.
	in := DiagnosticInput{Kind: DiagnosticDPE, DoneOn: &done, Result: "D", EnergyCostYearFrom: ptr(2021)}
	refused := false
	for _, f := range s.validateDiagnostic(&in) {
		refused = refused || f.Field == "energy_cost_low_cents"
	}
	if !refused {
		t.Error("a first year without an estimate is accepted")
	}
}
