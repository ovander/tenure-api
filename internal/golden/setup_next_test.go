package golden

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/ovander/tenure-api/internal/overview"
)

// The getting-started and next-step cases (RENT-FE-001 §4c, Q-140) live under
// testdata/golden/<year>/setup/ and testdata/golden/<year>/next/; they replay
// overview.Setup and overview.Next, which read no parameter.
type setupCase struct {
	Case        string              `json:"case"`
	Description string              `json:"description"`
	Facts       overview.SetupFacts `json:"facts"`
	Expected    json.RawMessage     `json:"expected"`
}

type nextCase struct {
	Case        string             `json:"case"`
	Description string             `json:"description"`
	Facts       overview.NextFacts `json:"facts"`
	Expected    json.RawMessage    `json:"expected"`
}

func replay[C any](t *testing.T, dir string, run func(*C) (any, *json.RawMessage)) {
	files, _ := filepath.Glob(filepath.Join(root, "golden", "*", dir, "*.json"))
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatalf("no %s golden case found", dir)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var c C
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&c); err != nil {
				t.Fatalf("decode: %v", err)
			}
			res, expected := run(&c)
			got, err := json.MarshalIndent(res, "  ", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if *update {
				if !bytes.Equal(normalise(t, *expected), normalise(t, got)) {
					*expected = got
					out, err := json.MarshalIndent(c, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(f, append(out, '\n'), 0o644); err != nil {
						t.Fatal(err)
					}
					t.Logf("updated %s", f)
				}
				return
			}
			if len(*expected) == 0 {
				t.Fatal("no expected result; run with -update and review")
			}
			if want, have := normalise(t, *expected), normalise(t, got); !bytes.Equal(want, have) {
				t.Errorf("differs from the golden file\nwant %s\n got %s", want, have)
			}
		})
	}
}

func TestSetupGolden(t *testing.T) {
	replay(t, "setup", func(c *setupCase) (any, *json.RawMessage) { return overview.Setup(c.Facts), &c.Expected })
}

func TestNextGolden(t *testing.T) {
	replay(t, "next", func(c *nextCase) (any, *json.RawMessage) { return overview.Next(c.Facts), &c.Expected })
}
