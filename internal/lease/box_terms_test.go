package lease

import (
	"testing"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/period"
)

// A box lease may have no term and no IRL revision (owner decision, #362);
// the IRL reference, value and revision month go together; every other kind
// keeps its requirements.
func TestValidateInputBoxTerms(t *testing.T) {
	base := func(k Kind) Input {
		return Input{Kind: k, AssetIDs: []uuid.UUID{uuid.New()}, Tenants: []TenantLink{{TenantID: uuid.New()}},
			StartOn: period.NewDate(2026, 12, 1), RentCents: 8000, DueDay: 1}
	}
	has := func(f invariant.Fields, k string) bool {
		for _, x := range f {
			if x.Field == k {
				return true
			}
		}
		return false
	}
	t.Run("box without term nor revision", func(t *testing.T) {
		in := base(KindBox)
		f := validateInput(&in)
		for _, k := range []string{"term_months", "irl_ref_quarter", "irl_ref_value", "revision_month"} {
			if has(f, k) {
				t.Errorf("%s refused: %v", k, f)
			}
		}
	})
	t.Run("box with half a revision clause", func(t *testing.T) {
		in := base(KindBox)
		in.IRLRefQuarter = "2026-Q2"
		if f := validateInput(&in); !has(f, "irl_ref_value") || !has(f, "revision_month") {
			t.Errorf("half a clause accepted: %v", f)
		}
	})
	t.Run("box with a negative term", func(t *testing.T) {
		in := base(KindBox)
		in.TermMonths = -1
		if f := validateInput(&in); !has(f, "term_months") {
			t.Errorf("negative term accepted: %v", f)
		}
	})
	t.Run("unfurnished still needs them", func(t *testing.T) {
		in := base(KindUnfurnished)
		f := validateInput(&in)
		for _, k := range []string{"term_months", "irl_ref_quarter", "irl_ref_value", "revision_month"} {
			if !has(f, k) {
				t.Errorf("%s not required: %v", k, f)
			}
		}
	})
}
