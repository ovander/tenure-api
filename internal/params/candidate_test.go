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
