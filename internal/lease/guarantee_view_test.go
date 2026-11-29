package lease

import (
	"testing"

	"github.com/ovander/tenure-api/internal/auth"
)

// TestGuaranteeViewLegacy: migration 000044 wrote received_legacy into every
// existing row; the view shows it for a deposit only (Graphify, #297).
func TestGuaranteeViewLegacy(t *testing.T) {
	for _, c := range []struct {
		kind GuaranteeKind
		want bool
	}{{GuaranteeDeposit, true}, {GuaranteeSurety, false}, {GuaranteeVisale, false}, {GuaranteeInsurance, false}} {
		v := guaranteeView(guaranteeRow{Kind: string(c.kind), ReceivedLegacy: true}, auth.RoleOwner)
		if v.ReceivedLegacy != c.want {
			t.Errorf("%s: received_legacy %v, want %v", c.kind, v.ReceivedLegacy, c.want)
		}
	}
}
