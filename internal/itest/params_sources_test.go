//go:build integration

package itest

import "testing"

// TestSeededParamsMatchFixtureSources checks that, after the migrations, every
// legal parameter of the fixtures carries the fixture's source text and link:
// the French translation of 000052 (#409) and the links of 000053 (#411) and 000054 (#415)
// reach the rows seeded before them.
func TestSeededParamsMatchFixtureSources(t *testing.T) {
	rows, err := env.super.Query(`SELECT key, effective_from::text, source, source_url FROM legal_params WHERE created_by = 'migration'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	seeded := map[[4]string]bool{}
	for rows.Next() {
		var k [4]string
		if err := rows.Scan(&k[0], &k[1], &k[2], &k[3]); err != nil {
			t.Fatal(err)
		}
		seeded[k] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, e := range fixtureParams(t).Entries() {
		if !seeded[[4]string{e.Key, e.EffectiveFrom.String(), e.Source, e.SourceURL}] {
			t.Errorf("%s %s: no seeded row with source %q and link %q", e.Key, e.EffectiveFrom, e.Source, e.SourceURL)
		}
	}
}
