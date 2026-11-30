package golden

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"github.com/ovander/tenure-api/internal/candidate"
	"github.com/ovander/tenure-api/internal/money"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
)

// The candidate file cases (RENT-SPEC-023, Q-145) live under
// testdata/golden/<year>/candidate/ and run candidate.Assess with the
// candidate.documents rules of that year's fixtures as of each step's date.
// A step's expected value is the assessment.
type candidateStep struct {
	Name      string                  `json:"name"`
	AsOf      period.Date             `json:"as_of"`
	People    []candidate.PersonFacts `json:"people"`
	RentCents *money.Cents            `json:"rent_cents"`
	// DecidedOn and ActivatedOn, when set, add the file's purge day: its
	// decision plus candidate.retention_months, moved later by its lease's
	// activation (candidate.PurgeAfter, candidate.LaterOf).
	DecidedOn   *period.Date `json:"decided_on,omitempty"`
	ActivatedOn *period.Date `json:"activated_on,omitempty"`
}

type candidateCase struct {
	Case        string          `json:"case"`
	Description string          `json:"description"`
	Steps       []candidateStep `json:"steps"`
	Expected    json.RawMessage `json:"expected"`
}

func TestCandidateGolden(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(root, "golden", "*", "candidate", "*.json"))
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no candidate golden case found")
	}
	for _, f := range files {
		year, err := strconv.Atoi(filepath.Base(filepath.Dir(filepath.Dir(f))))
		if err != nil {
			t.Fatal(err)
		}
		t.Run(filepath.Base(f), func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var c candidateCase
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&c); err != nil {
				t.Fatalf("decode: %v", err)
			}
			ps := loadParams(t, year, nil)
			out := map[string]any{}
			for _, s := range c.Steps {
				rules, err := ps.CandidateDocuments(s.AsOf)
				if err != nil {
					t.Fatal(err)
				}
				a, err := candidate.Assess(s.People, rules, s.RentCents)
				if err != nil {
					out[s.Name] = map[string]string{"error": err.Error()}
					continue
				}
				if s.DecidedOn == nil {
					if s.ActivatedOn != nil {
						t.Fatalf("%s: activated_on needs decided_on, the purge day starts at the decision", s.Name)
					}
					out[s.Name] = a
					continue
				}
				months, err := ps.Int64(params.KeyCandidateRetention, *s.DecidedOn)
				if err != nil {
					t.Fatal(err)
				}
				purge := candidate.PurgeAfter(*s.DecidedOn, int(months))
				if s.ActivatedOn != nil {
					purge = candidate.LaterOf(purge, candidate.PurgeAfter(*s.ActivatedOn, int(months)))
				}
				out[s.Name] = map[string]any{"assessment": a, "purge_after": purge}
			}
			got, err := json.MarshalIndent(out, "  ", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if *update {
				if !bytes.Equal(normalise(t, c.Expected), normalise(t, got)) {
					c.Expected = got
					b, err := json.MarshalIndent(c, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(f, append(b, '\n'), 0o644); err != nil {
						t.Fatal(err)
					}
					t.Logf("updated %s", f)
				}
				return
			}
			if !bytes.Equal(normalise(t, c.Expected), normalise(t, got)) {
				t.Fatalf("%s: got\n%s\nwant\n%s", c.Case, got, c.Expected)
			}
		})
	}
}
