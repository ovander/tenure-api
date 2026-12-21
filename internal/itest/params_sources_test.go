//go:build integration

package itest

import "testing"

// TestSeededParamsMatchFixtureSources checks that, after the migrations, every
// legal parameter of the fixtures carries the fixture's source text: the
// French translation of 000052 reaches the rows seeded in English (#409).
func TestSeededParamsMatchFixtureSources(t *testing.T) {
	rows, err := env.super.Query(`SELECT key, effective_from::text, source FROM legal_params WHERE created_by = 'migration'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	seeded := map[[3]string]bool{}
	for rows.Next() {
		var k [3]string
		if err := rows.Scan(&k[0], &k[1], &k[2]); err != nil {
			t.Fatal(err)
		}
		seeded[k] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, e := range fixtureParams(t).Entries() {
		if !seeded[[3]string{e.Key, e.EffectiveFrom.String(), e.Source}] {
			t.Errorf("%s %s: no seeded row with source %q", e.Key, e.EffectiveFrom, e.Source)
		}
	}
}
