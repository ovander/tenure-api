package params

import (
	"encoding/json"
	"strings"
	"testing"
)

// candidateRules builds a candidate.documents set from v (synthetic values).
func candidateRules(t *testing.T, v string) (CandidateDocuments, error) {
	t.Helper()
	s, err := New(Entry{Key: KeyCandidateDocuments, EffectiveFrom: d(2026, 1, 1), Value: json.RawMessage(v), Source: "synthetic test value"})
	if err != nil {
		t.Fatal(err)
	}
	return s.CandidateDocuments(d(2026, 6, 1))
}

// TestCandidateDocumentsRefusesDuplicateCodes: two categories under one
// code would make Category answer the first one only (Graphify on #329).
func TestCandidateDocumentsRefusesDuplicateCodes(t *testing.T) {
	_, err := candidateRules(t, `{"categories":[{"code":"identity","label":"A"},{"code":"identity","label":"B"}],
		"required":{"applicant":["identity"],"guarantor":["identity"]}}`)
	if err == nil || !strings.Contains(err.Error(), `category "identity" twice`) {
		t.Errorf("duplicate category code: %v, want the duplicate named", err)
	}
}

// TestCandidateDocumentsRequiresEachRole: a role misspelled or missing in
// required would drop that role's requirements and make a file read as
// complete; the rules fail to load instead (Graphify on #329).
func TestCandidateDocumentsRequiresEachRole(t *testing.T) {
	cats := `"categories":[{"code":"identity","label":"Pièce d’identité"}]`
	for name, c := range map[string]struct{ req, want string }{
		"misspelled": {`{"aplicant":["identity"],"guarantor":["identity"]}`, "requires no category of applicant"},
		"missing":    {`{"applicant":["identity"]}`, "requires roles"},
		"extra":      {`{"applicant":["identity"],"guarantor":["identity"],"tenant":["identity"]}`, "requires roles"},
		"empty":      {`{"applicant":[],"guarantor":["identity"]}`, "requires no category of applicant"},
	} {
		// The refusal must be the role check's, not another load error.
		if _, err := candidateRules(t, `{`+cats+`,"required":`+c.req+`}`); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s role: %v, want %q", name, err, c.want)
		}
	}
	if _, err := candidateRules(t, `{`+cats+`,"required":{"applicant":["identity"],"guarantor":["identity"]}}`); err != nil {
		t.Errorf("valid rules refused: %v", err)
	}
}
