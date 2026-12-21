package migrations

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/ovander/tenure-api/internal/params"
)

var update = flag.Bool("update", false, "regenerate the legal_params seed of 000001_init.sql")

const (
	seedBegin = "-- seed:legal_params:begin\n"
	seedEnd   = "-- seed:legal_params:end\n"
)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// fixtureFiles returns the legal parameter fixtures in order, and fails the
// test when there is none rather than letting it check nothing.
func fixtureFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "testdata", "params", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sort.Strings(files)
	return files
}

// fixtureInserts renders one INSERT per fixture entry, in a stable order, so
// the migrations seed exactly what the calculation tests use.
func fixtureInserts(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, f := range fixtureFiles(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		set, err := params.Load(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, e := range set.Entries() {
			var v any
			if err := json.Unmarshal(e.Value, &v); err != nil {
				t.Fatal(err)
			}
			compact, _ := json.Marshal(v)
			out = append(out, fmt.Sprintf("INSERT INTO legal_params (key, effective_from, value, source, source_url) VALUES (%s, %s, %s, %s, %s);",
				quote(e.Key), quote(e.EffectiveFrom.String()), quote(string(compact))+"::jsonb", quote(e.Source), quote(e.SourceURL)))
		}
	}
	return out
}

type seedBlock struct {
	file       string
	text       string
	begin, end int
}

func seedBlocks(t *testing.T) []seedBlock {
	t.Helper()
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var out []seedBlock
	for _, e := range entries {
		raw, _ := FS.ReadFile(e.Name())
		s := string(raw)
		i, j := strings.Index(s, seedBegin), strings.Index(s, seedEnd)
		if i < 0 || j < i {
			continue
		}
		out = append(out, seedBlock{file: e.Name(), text: s, begin: i + len(seedBegin), end: j})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].file < out[b].file })
	return out
}

// sourceUpdate is a migration line that rewrites a seeded source text, such as
// the French translation of 000052 (#409). A link update is scoped to one row
// instead (scopedLinkUpdate, 000053).
var sourceUpdate = regexp.MustCompile(`^UPDATE legal_params SET (source|source_url) = ('(?:[^']|'')*') WHERE (source|source_url) = ('(?:[^']|'')*');$`)

// seededInserts replays the migrations in order: each one's seed block adds
// its INSERT lines, then its up section's source updates rewrite the lines
// seeded so far, as they rewrite the rows in the database.
func seededInserts(t *testing.T) map[string]int {
	t.Helper()
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	seeded := map[string]int{}
	for _, e := range entries { // ReadDir returns the names in order
		raw, _ := FS.ReadFile(e.Name())
		s := string(raw)
		if i, j := strings.Index(s, seedBegin), strings.Index(s, seedEnd); i >= 0 && j > i {
			for _, l := range strings.Split(s[i+len(seedBegin):j], "\n") {
				if strings.HasPrefix(l, "INSERT INTO legal_params") {
					seeded[l]++
				}
			}
		}
		up := s
		if k := strings.Index(up, "-- +goose Down"); k >= 0 {
			up = up[:k]
		}
		for _, l := range strings.Split(up, "\n") {
			if m := scopedLinkUpdate.FindStringSubmatch(l); m != nil {
				row, from, to := "VALUES ("+m[2]+", "+m[3]+", ", ", "+m[4]+");", ", "+m[1]+");"
				for line, n := range seeded {
					if strings.Contains(line, row) && strings.HasSuffix(line, from) {
						delete(seeded, line)
						seeded[strings.TrimSuffix(line, from)+to] += n
					}
				}
				continue
			}
			m := sourceUpdate.FindStringSubmatch(l)
			if m == nil || m[1] != m[3] {
				continue
			}
			// The source is followed by the link, the link ends the INSERT.
			from, to := ", "+m[4]+", ", ", "+m[2]+", "
			if m[1] == "source_url" {
				from, to = ", "+m[4]+");", ", "+m[2]+");"
			}
			for line, n := range seeded {
				if strings.Contains(line, from) {
					delete(seeded, line)
					seeded[strings.Replace(line, from, to, 1)] += n
				}
			}
		}
	}
	return seeded
}

// TestSeedMatchesFixtures checks that the seed blocks of every migration,
// together, insert exactly the fixture entries, each once. With -update, the
// missing entries are appended to the latest migration's block; an entry that
// is seeded but no longer in the fixtures is an error to fix by hand (a new
// migration that deletes it), never by editing an applied migration.
func TestSeedMatchesFixtures(t *testing.T) {
	want := fixtureInserts(t)
	blocks := seedBlocks(t)
	if len(blocks) == 0 {
		t.Fatal("no seed block found")
	}
	seeded := seededInserts(t)
	wanted := map[string]bool{}
	var missing []string
	for _, w := range want {
		wanted[w] = true
		switch seeded[w] {
		case 0:
			missing = append(missing, w)
		case 1:
		default:
			t.Errorf("seeded twice: %s", w)
		}
	}
	for l := range seeded {
		if !wanted[l] {
			t.Errorf("seeded but not in testdata/params: %s", l)
		}
	}
	if len(missing) == 0 {
		return
	}
	if !*update {
		t.Errorf("%d fixture entries are not seeded; run go test ./migrations -update and review", len(missing))
		return
	}
	last := blocks[len(blocks)-1]
	out := last.text[:last.end] + strings.Join(missing, "\n") + "\n" + last.text[last.end:]
	if err := os.WriteFile(last.file, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("appended %d entries to %s", len(missing), last.file)
}

func TestEveryMigrationHasUpAndDown(t *testing.T) {
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if len(name) < 7 || name[6] != '_' || strings.Trim(name[:6], "0123456789") != "" {
			t.Errorf("%s: name must start with a six-digit zero-padded number", name)
		}
		b, _ := FS.ReadFile(name)
		if !bytes.Contains(b, []byte("-- +goose Up")) || !bytes.Contains(b, []byte("-- +goose Down")) {
			t.Errorf("%s: needs both -- +goose Up and -- +goose Down sections", name)
		}
	}
}

// downDeletesBySeedDate is the first migration whose Down must name the
// effective dates it seeded: a rollback removes its own rows only, never an
// entry a later migration added under the same key. Earlier migrations are
// applied and left as they are.
const downDeletesBySeedDate = "000040"

// TestDownDeletesOnlyItsSeed checks that, from downDeletesBySeedDate on,
// every legal_params deletion in a Down section is scoped by effective_from.
func TestDownDeletesOnlyItsSeed(t *testing.T) {
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") || name[:6] < downDeletesBySeedDate {
			continue
		}
		b, _ := FS.ReadFile(name)
		_, down, _ := strings.Cut(string(b), "-- +goose Down")
		for _, stmt := range strings.Split(down, ";") {
			if strings.Contains(stmt, "DELETE FROM legal_params") && !strings.Contains(stmt, "effective_from") {
				t.Errorf("%s: %s: scope the deletion by effective_from", name, strings.TrimSpace(stmt))
			}
		}
	}
}

// englishWords are common English words that a French source text never
// contains: function words first, then the words of the English sources
// translated in #409. A heuristic, not a language detector: it catches an
// English sentence, not a single English term among French ones.
var englishWords = map[string]bool{
	"a":   false, // also French (« il a »)
	"the": true, "and": true, "of": true, "for": true, "with": true, "to": true, "from": true, "by": true,
	"is": true, "are": true, "be": true, "this": true, "that": true, "which": true, "only": true, "not": true,
	"when": true, "each": true, "per": true, "yet": true, "come": true, "added": true, "applied": true,
	"renewed": true, "rule": true, "rules": true, "statutory": true, "income": true, "year": true, "tax": true,
}

// englishWord returns the first English word of s, or "" if it has none.
func englishWord(s string) string {
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if englishWords[w] {
			return w
		}
	}
	return ""
}

func TestEnglishWord(t *testing.T) {
	for s, want := range map[string]string{
		"Tax rules for dependents":                        "tax",
		"Loi 2022-1158 art. 12: cap applied to indices":   "applied",
		"Notice 2044, income year 2025":                   "income",
		"Loi 89-462 art. 22":                              "",
		"RENT-SPEC-003 (règle produit, sans base légale)": "",
		"Loi 89-462 art. 3-2 : le locataire a dix jours":  "",
	} {
		if got := englishWord(s); got != want {
			t.Errorf("englishWord(%q) = %q, want %q", s, got, want)
		}
	}
}

// TestFixtureSourcesInFrench checks that no legal parameter source, shown to
// the owner on the parameters page, reads as English (#409): every
// user-facing text is in French. See englishWords for what it can catch.
func TestFixtureSourcesInFrench(t *testing.T) {
	for _, f := range fixtureFiles(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		set, err := params.Load(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, e := range set.Entries() {
			if w := englishWord(e.Source); w != "" {
				t.Errorf("%s %s %s: English word %q in source %q", filepath.Base(f), e.Key, e.EffectiveFrom, w, e.Source)
			}
		}
	}
}

// verifiedSourceURLs are the only links a legal parameter may carry: each one
// was opened in the acceptance of 2026-12-21 and showed the text it names
// (ANO-06 to ANO-08, #411). A source without a verified link keeps its precise
// reference in its text and has no link. A new link is added here once it has
// been opened and checked.
var verifiedSourceURLs = map[string]bool{
	"https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/":         true, // code général des impôts
	"https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/":                true, // loi 89-462
	"https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000046186723":                 true, // loi 2022-1158
	"https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000043956924":                 true, // loi 2021-1104
	"https://www.impots.gouv.fr/formulaire/2044/declaration-des-revenus-fonciers": true, // notice 2044
	"https://bofip.impots.gouv.fr/node/382831":                                    true, // BOFiP, actualisation des seuils
	// Reached in the acceptance; the content of the PDF was not read.
	"https://www.impots.gouv.fr/sites/default/files/formulaires/2044/2026/2044_5483.pdf": true,
}

// managementRule is a source that names only a product rule (RENT-SPEC,
// RENT-FE, an open question) and says it has no legal basis.
var managementRule = regexp.MustCompile(`(?i)sans base légale`)

// citesLaw reports whether a source names a legal text a link could open.
// "art." ends on a dot, where \b cannot follow: it is matched apart (Graphify, #416).
var citesLaw = regexp.MustCompile(`(?i)\b(loi|code|décret|cgi|bofip|notice|formulaire)\b|\bart\.`)

func TestCitesLaw(t *testing.T) {
	for src, want := range map[string]bool{
		"règle de gestion, sans base légale":                 false,
		"valeur par défaut sans base légale ; art. 24 V":     true,
		"loi 89-462 art. 24 V":                               true,
		"Code civil art. 2303":                               true,
		"RENT-SPEC-013 : règle de gestion, sans base légale": false,
		"partenaire, sans base légale":                       false,
	} {
		if got := citesLaw.MatchString(src); got != want {
			t.Errorf("citesLaw(%q) = %v", src, got)
		}
	}
}

// TestManagementRulesHaveNoLink checks that a parameter whose source is a
// management rule without a legal basis carries no link: a link to a law it
// does not apply misleads the owner (ANO-12, #415). A source that also cites a
// legal text (recovery.plan: loi 89-462 art. 24 V) may keep its link.
func TestManagementRulesHaveNoLink(t *testing.T) {
	for _, f := range fixtureFiles(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		set, err := params.Load(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, e := range set.Entries() {
			if e.SourceURL != "" && managementRule.MatchString(e.Source) && !citesLaw.MatchString(e.Source) {
				t.Errorf("%s %s %s: management rule without a legal basis links to %s", filepath.Base(f), e.Key, e.EffectiveFrom, e.SourceURL)
			}
		}
	}
}

// TestFixtureSourceURLsVerified checks that every legal parameter link is one
// that opened the text it names (#411).
func TestFixtureSourceURLsVerified(t *testing.T) {
	for _, f := range fixtureFiles(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		set, err := params.Load(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, e := range set.Entries() {
			if e.SourceURL != "" && !verifiedSourceURLs[e.SourceURL] {
				t.Errorf("%s %s %s: link not verified: %s", filepath.Base(f), e.Key, e.EffectiveFrom, e.SourceURL)
			}
		}
	}
}

// scopedLinkUpdate is a link update scoped to one seeded row.
var scopedLinkUpdate = regexp.MustCompile(`^UPDATE legal_params SET source_url = ('(?:[^']|'')*') WHERE key = ('(?:[^']|'')*') AND effective_from = ('[0-9-]+') AND source_url = ('(?:[^']|'')*') AND created_by = 'migration';$`)

// paramsUpdate is any UPDATE of legal_params, in any case or spacing, with a
// block comment, a schema or quotes around the name, even split over lines:
// Postgres runs them all, so the replay must know them all. Dynamic SQL in a
// DO block is beyond a lexical check; the integration suite compares the
// migrated sources and links with the fixtures (TestSeededParamsMatchFixtureSources).
var paramsUpdate = regexp.MustCompile(`(?i)\bupdate(?:\s|(?s:/\*.*?\*/))+(?:"?public"?\s*\.\s*)?"?legal_params\b`)

// unrecognizedParamsUpdates returns the UPDATEs of legal_params in a migration
// that seededInserts cannot replay: anything but a link update scoped to one
// seeded row (scopedLinkUpdate) or a source text rewrite (sourceUpdate on the
// source column alone), written on one line in the canonical form.
func unrecognizedParamsUpdates(sql string) []string {
	var bad, lines []string
	for _, l := range strings.Split(sql, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "--") { // a comment line runs nothing
			lines = append(lines, l)
		}
	}
	sql = strings.Join(lines, "\n")
	onOneLine := 0
	for _, l := range lines {
		onOneLine += len(paramsUpdate.FindAllString(l, -1))
	}
	if len(paramsUpdate.FindAllString(sql, -1)) > onOneLine {
		bad = append(bad, "UPDATE legal_params split over lines")
	}
	for _, l := range lines {
		if !paramsUpdate.MatchString(l) {
			continue
		}
		if scopedLinkUpdate.MatchString(l) {
			continue
		}
		if m := sourceUpdate.FindStringSubmatch(l); m != nil && m[1] == "source" && m[3] == "source" {
			continue
		}
		bad = append(bad, l)
	}
	return bad
}

func TestUnrecognizedParamsUpdates(t *testing.T) {
	for _, tc := range []struct {
		sql string
		bad int
	}{
		{"UPDATE legal_params SET source = 'a' WHERE source = 'b';", 0},
		{"UPDATE legal_params SET source_url = 'a' WHERE key = 'k' AND effective_from = '2025-01-01' AND source_url = 'b' AND created_by = 'migration';", 0},
		{"UPDATE legal_params SET source = 'a' WHERE source_url = 'b';", 1},
		{"UPDATE legal_params SET source_url = 'a' WHERE source = 'b';", 1},
		{"UPDATE legal_params SET source_url = 'a' WHERE source_url = 'b';", 1},
		{"update legal_params set source = 'a' where source = 'b';", 1},
		{"  UPDATE legal_params SET source = 'a' WHERE source = 'b';", 1},
		{"UPDATE  legal_params SET source = 'a' WHERE source = 'b';", 1},
		{"UPDATE\nlegal_params SET source = 'a' WHERE source = 'b';", 1},
		{"UPDATE legal_params SET value = 1 WHERE key = 'k';", 1},
		{"SELECT 1 FROM legal_params;", 0},
		{"-- UPDATE legal_params is scoped to migration rows", 0},
		{"UPDATE /* c */ legal_params SET value = 1 WHERE key = 'k';", 1},
		{"UPDATE /* note\n more */ legal_params SET source = 'a' WHERE source = 'b';", 1},
		{"UPDATE public.legal_params SET source = 'a' WHERE source = 'b';", 1},
		{"UPDATE \"legal_params\" SET source = 'a' WHERE source = 'b';", 1},
		{"  -- update\nlegal_params comment", 0},
	} {
		if got := unrecognizedParamsUpdates(tc.sql); len(got) != tc.bad {
			t.Errorf("%q: %d unrecognized, want %d: %q", tc.sql, len(got), tc.bad, got)
		}
	}
}

// TestSourceURLUpdatesScoped checks that every UPDATE of legal_params in a
// migration is one seededInserts replays, so the seed replay never drifts from
// the database (Graphify, #412): a link update touches only the rows it
// seeded, in both directions, by key, date and created_by = 'migration', so a
// row an administrator added (PUT /params) is never changed and a down
// migration restores exactly the rows its up migration changed; a mixed-column,
// non-canonical or multi-line update fails here instead of being skipped.
func TestSourceURLUpdatesScoped(t *testing.T) {
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, _ := FS.ReadFile(e.Name())
		for _, l := range unrecognizedParamsUpdates(string(raw)) {
			t.Errorf("%s: legal_params update the seed replay does not recognise: %s", e.Name(), l)
		}
	}
}
