package lease

import (
	"encoding/json"
	"testing"
)

// A cover in force says who covers it: the insurer and the policy of a rent
// insurance, the visa number of Visale; a surety its guarantor's name and
// address (RENT-SPEC-008, Q-72, #348).
func TestValidateGuaranteeCoverIdentifiers(t *testing.T) {
	obj := func(v map[string]any) json.RawMessage { b, _ := json.Marshal(v); return b }
	for _, c := range []struct {
		name string
		in   GuaranteeInput
		bad  bool
	}{
		{"insurance valid, no insurer", GuaranteeInput{Kind: GuaranteeInsurance, Status: StatusValid, Guarantor: obj(map[string]any{"policy": "P-1"})}, true},
		{"insurance valid, no policy", GuaranteeInput{Kind: GuaranteeInsurance, Status: StatusValid, Guarantor: obj(map[string]any{"insurer": "Assureur Exemple"})}, true},
		{"insurance valid, blank", GuaranteeInput{Kind: GuaranteeInsurance, Status: StatusValid, Guarantor: obj(map[string]any{"insurer": " ", "policy": " "})}, true},
		{"insurance valid, named", GuaranteeInput{Kind: GuaranteeInsurance, Status: StatusValid, Guarantor: obj(map[string]any{"insurer": "Assureur Exemple", "policy": "P-1"})}, false},
		{"insurance held, being arranged", GuaranteeInput{Kind: GuaranteeInsurance, Status: StatusHeld}, false},
		{"visale valid, no visa", GuaranteeInput{Kind: GuaranteeVisale, Status: StatusValid}, true},
		{"visale valid, visa", GuaranteeInput{Kind: GuaranteeVisale, Status: StatusValid, Guarantor: obj(map[string]any{"visa_number": "V-1"})}, false},
		{"visale expired, no visa", GuaranteeInput{Kind: GuaranteeVisale, Status: StatusExpired}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := c.in
			f := validateGuarantee(&in)
			if (len(f) > 0) != c.bad {
				t.Errorf("errors = %v, want bad = %v", f, c.bad)
			}
		})
	}
}

// The contract is blocked by a live cover that does not say who covers it.
func TestCoverIncomplete(t *testing.T) {
	for _, c := range []struct {
		kind GuaranteeKind
		g    Guarantor
		want string
	}{
		{GuaranteeSurety, Guarantor{Name: "Exemple"}, TypeGuarantorIncomplete},
		{GuaranteeSurety, Guarantor{Name: "Exemple", Address: "1 rue Exemple"}, ""},
		{GuaranteeInsurance, Guarantor{Insurer: "Assureur Exemple"}, TypeCoverIncomplete},
		{GuaranteeInsurance, Guarantor{Insurer: "Assureur Exemple", Policy: "P-1"}, ""},
		{GuaranteeVisale, Guarantor{}, TypeCoverIncomplete},
		{GuaranteeVisale, Guarantor{VisaNumber: "V-1"}, ""},
		{GuaranteeDeposit, Guarantor{}, ""},
	} {
		if got := coverIncomplete(c.kind, c.g); got != c.want {
			t.Errorf("%s %+v = %q, want %q", c.kind, c.g, got, c.want)
		}
	}
}
