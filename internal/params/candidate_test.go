package params

import (
	"encoding/json"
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
	if err == nil {
		t.Error("duplicate category code accepted")
	}
}

// TestCandidateDocumentsRequiresEachRole: a role misspelled or missing in
// required would drop that role's requirements and make a file read as
// complete; the rules fail to load instead (Graphify on #329).
func TestCandidateDocumentsRequiresEachRole(t *testing.T) {
	cats := `"categories":[{"code":"identity","label":"Pièce d’identité"}]`
	for name, req := range map[string]string{
		"misspelled": `{"aplicant":["identity"],"guarantor":["identity"]}`,
		"missing":    `{"applicant":["identity"]}`,
		"empty":      `{"applicant":[],"guarantor":["identity"]}`,
	} {
		if _, err := candidateRules(t, `{`+cats+`,"required":`+req+`}`); err == nil {
			t.Errorf("%s role accepted", name)
		}
	}
	if _, err := candidateRules(t, `{`+cats+`,"required":{"applicant":["identity"],"guarantor":["identity"]}}`); err != nil {
		t.Errorf("valid rules refused: %v", err)
	}
}
