//go:build integration

package itest

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

const (
	subCand  = "9904" // owner of the candidate files scenario (RENT-SPEC-023 slice 2b, Q-145)
	subCandX = "9905" // another owner, who sees none of it
	subCandA = "9906" // the owner's accountant, refused every candidate route
)

type candidateView struct {
	ID           string  `json:"id"`
	AssetID      string  `json:"asset_id"`
	State        string  `json:"state"`
	Label        string  `json:"label"`
	ListingID    *string `json:"listing_id"`
	RentCents    *int64  `json:"rent_cents"`
	ChargesCents *int64  `json:"charges_cents"`
	PurgedAt     *string `json:"purged_at"`
	Version      int     `json:"version"`
	People       []struct {
		ID                 string `json:"id"`
		Role               string `json:"role"`
		LastName           string `json:"last_name"`
		MonthlyIncomeCents *int64 `json:"monthly_income_cents"`
		Version            int    `json:"version"`
		Documents          []struct {
			ID          string `json:"id"`
			Category    string `json:"category"`
			ContentType string `json:"content_type"`
		} `json:"documents"`
	} `json:"people"`
	Assessment struct {
		Complete bool `json:"complete"`
		People   []struct {
			PersonID string   `json:"person_id"`
			Missing  []string `json:"missing"`
		} `json:"people"`
		RentCents        *int64 `json:"rent_cents"`
		RatioBP          *int64 `json:"ratio_bp"`
		WithGuarantorsBP *int64 `json:"with_guarantors_bp"`
	} `json:"assessment"`
}

// postCandidateDocument files a document for a person, the category first
// and the file last.
func postCandidateDocument(t *testing.T, tok, person, category, name string, content []byte) resp {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	if category != "" {
		_ = mw.WriteField("category", category)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(content)
	_ = mw.Close()
	r, _ := http.NewRequest("POST", env.server.URL+"/api/v1/candidate-people/"+person+"/documents", &b)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+tok)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out, _ := io.ReadAll(res.Body)
	return resp{Status: res.StatusCode, Header: res.Header, Body: out}
}

// objectVersions counts the versions (and delete markers) the bucket holds
// under prefix.
func objectVersions(t *testing.T, prefix string) int {
	t.Helper()
	n := 0
	for o := range env.s3.ListObjects(context.Background(), bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true, WithVersions: true}) {
		if o.Err != nil {
			t.Fatal(o.Err)
		}
		n++
	}
	return n
}

// TestCandidates covers the candidate files (RENT-SPEC-023 slice 2b, Q-145):
// a file with or without a listing, its people and income, its documents
// filed under the allowed categories outside the archive's locks, its
// completeness and ratio; the audit trail holds no personal data; erasing a
// file deletes every version of its documents and keeps a dated trace; the
// accountant and another owner see nothing.
func TestCandidates(t *testing.T) {
	tok, tokX := token(t, subCand), token(t, subCandX)
	var owner, other, asset idv
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur Dossiers", "address": "3 rue C, Lyon"}}).json(t, &owner)
	call(t, "PUT", "/me", req{tok: tokX, body: map[string]any{"legal_name": "Bailleur Y", "address": "1 rue Y"}}).json(t, &other)
	call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "3 rue C, Lyon",
		"surface_hundredths_m2": 4000, "main_rooms": 2}}).json(t, &asset)
	// An issued listing (850 € + 60 €) and a draft of the asset, written as
	// the listing module would have.
	issued, draft := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	an := uuid.Must(uuid.NewV7()).String()
	superExec(t, `INSERT INTO documents (id, owner_id, class, object_key, sha256, size_bytes, created_at, created_by)
		VALUES ($1, $2, 'other', 'itest-an', repeat('a', 64), 1, now(), 'itest')`, an, owner.ID)
	superExec(t, `INSERT INTO listings (id, owner_id, asset_id, state, rent_cents, charges_cents, document_id, number, issued_at, created_at, created_by, updated_at, updated_by)
		VALUES ($1, $2, $3, 'issued', 85000, 6000, $4, 'AN-itest', now(), now(), 'itest', now(), 'itest')`, issued, owner.ID, asset.ID, an)
	superExec(t, `INSERT INTO listings (id, owner_id, asset_id, state, created_at, created_by, updated_at, updated_by)
		VALUES ($1, $2, $3, 'draft', now(), 'itest', now(), 'itest')`, draft, owner.ID, asset.ID)

	path := "/assets/" + asset.ID + "/candidates"
	var file candidateView
	t.Run("a file answers an issued listing or none, never a draft", func(t *testing.T) {
		if r := call(t, "POST", path, req{tok: tok, body: map[string]any{"label": "Dossier", "listing_id": draft}}); r.problemType(t) != "candidate/listing-invalid" {
			t.Errorf("a draft listing: %d %s", r.Status, r.Body)
		}
		var free candidateView
		if r := call(t, "POST", path, req{tok: tok, body: map[string]any{"label": "Sans annonce", "rent_cents": 70000, "charges_cents": 5000}}); r.Status != 201 {
			t.Fatalf("without a listing: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &free)
		}
		if free.ListingID != nil || free.RentCents == nil || *free.RentCents != 70000 || free.State != "open" {
			t.Errorf("file without listing: %+v", free)
		}
		audited(t, seen, "POST /assets/{id}/candidates", 201, func() resp {
			return call(t, "POST", path, req{tok: tok, body: map[string]any{"label": "Dossier", "listing_id": issued}})
		}).json(t, &file)
		if file.ListingID == nil || *file.ListingID != issued || file.Assessment.Complete || file.Assessment.RatioBP != nil {
			t.Errorf("new file: %+v", file)
		}
		file = candidateView{}
		audited(t, seen, "PUT /candidates/{id}", 200, func() resp {
			var cur candidateView
			call(t, "GET", "/candidates/"+free.ID, req{tok: tok}).json(t, &cur)
			return call(t, "PUT", "/candidates/"+free.ID, req{tok: tok, ifMatch: etag(cur.Version), body: map[string]any{
				"label": "Sans annonce", "rent_cents": 72000, "charges_cents": 5000}})
		}).json(t, &free)
		if free.RentCents == nil || *free.RentCents != 72000 {
			t.Errorf("updated file: %+v", free)
		}
		if r := call(t, "PUT", "/candidates/"+free.ID, req{tok: tok, ifMatch: etag(free.Version), body: map[string]any{
			"label": "x", "listing_id": issued, "rent_cents": 1}}); r.Status != 422 {
			t.Errorf("a rent with a listing: %d", r.Status)
		}
		call(t, "GET", "/candidates/"+mustFind(t, path, "Dossier"), req{tok: tok}).json(t, &file)
	})

	var applicant, guarantor string
	t.Run("people, income and the ratio on the listing's rent", func(t *testing.T) {
		var v candidateView
		audited(t, seen, "POST /candidates/{id}/people", 201, func() resp {
			return call(t, "POST", "/candidates/"+file.ID+"/people", req{tok: tok, body: map[string]any{"role": "applicant",
				"first_name": "Test", "last_name": "Exemple", "email": "test@example.invalid", "monthly_income_cents": 275000}})
		}).json(t, &v)
		applicant = v.People[0].ID
		// A fresh value each time: a field the answer omits must not keep the
		// previous answer's.
		v = candidateView{}
		call(t, "POST", "/candidates/"+file.ID+"/people", req{tok: tok, body: map[string]any{"role": "guarantor",
			"last_name": "Garant"}}).json(t, &v)
		guarantor = v.People[1].ID
		if v.Assessment.RentCents == nil || *v.Assessment.RentCents != 91000 || v.Assessment.RatioBP == nil || *v.Assessment.RatioBP != 30219 {
			t.Errorf("ratio on 910 €: %+v", v.Assessment)
		}
		if v.Assessment.WithGuarantorsBP != nil {
			t.Error("a ratio with a guarantor whose income is not entered")
		}
		if v.Version <= file.Version {
			t.Error("adding people did not move the file's version")
		}
		r := audited(t, seen, "PUT /candidate-people/{id}", 200, func() resp {
			return call(t, "PUT", "/candidate-people/"+guarantor, req{tok: tok, ifMatch: etag(v.People[1].Version), body: map[string]any{
				"role": "guarantor", "last_name": "Garant", "monthly_income_cents": 320000}})
		})
		v = candidateView{}
		r.json(t, &v)
		if v.Assessment.WithGuarantorsBP == nil || *v.Assessment.WithGuarantorsBP != 65384 {
			t.Errorf("ratio with the guarantor: %+v", v.Assessment)
		}
		if r := call(t, "PUT", "/candidate-people/"+guarantor, req{tok: tok, ifMatch: etag(1), body: map[string]any{
			"role": "guarantor", "last_name": "Garant"}}); r.Status != 412 {
			t.Errorf("stale person: %d", r.Status)
		}
		if r := call(t, "POST", "/candidates/"+file.ID+"/people", req{tok: tok, body: map[string]any{"role": "tenant", "last_name": "X"}}); r.Status != 422 {
			t.Errorf("unknown role: %d", r.Status)
		}
		// A third person, removed: the file holds the two others.
		var w candidateView
		call(t, "POST", "/candidates/"+file.ID+"/people", req{tok: tok, body: map[string]any{"role": "applicant", "last_name": "Retiré"}}).json(t, &w)
		w = candidateView{}
		audited(t, seen, "DELETE /candidate-people/{id}", 200, func() resp {
			return call(t, "DELETE", "/candidate-people/"+lastPerson(t, file.ID), req{tok: tok})
		}).json(t, &w)
		if len(w.People) != 2 || w.People[0].ID != applicant || w.People[1].ID != guarantor {
			t.Errorf("people after removal: %+v", w.People)
		}
	})

	var docID string
	pdf := []byte("%PDF-1.4\n1 0 obj << /Title (Avis d'imposition) /Author (Test Exemple) >> endobj\ntrailer << >>\n%%EOF\n")
	t.Run("documents: allowed categories, a PDF kept, an image stripped, never locked", func(t *testing.T) {
		if r := postCandidateDocument(t, tok, applicant, "bank_statement", "releve.pdf", pdf); r.problemType(t) != "candidate/category-unknown" {
			t.Errorf("a forbidden category: %d %s", r.Status, r.Body)
		}
		if r := postCandidateDocument(t, tok, applicant, "", "x.pdf", pdf); r.problemType(t) != "candidate/category-unknown" {
			t.Errorf("no category: %d %s", r.Status, r.Body)
		}
		if r := postCandidateDocument(t, tok, applicant, "resources", "data.csv", []byte("a;b\n1;2\n")); r.problemType(t) != "candidate/type-not-allowed" {
			t.Errorf("a CSV: %d %s", r.Status, r.Body)
		}
		before := superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'candidate.document.reject'`, owner.ID)
		if r := postCandidateDocument(t, tok, applicant, "identity", "id.pdf", eicar()); r.problemType(t) != "document/infected" {
			t.Errorf("infected: %d %s", r.Status, r.Body)
		}
		if n := superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'candidate.document.reject'`, owner.ID); n != before+1 {
			t.Error("the infected upload was not recorded")
		}
		var v candidateView
		for _, c := range []string{"identity", "domicile", "activity", "resources"} {
			audited(t, seen, "POST /candidate-people/{id}/documents", 201, func() resp {
				return postCandidateDocument(t, tok, applicant, c, c+".pdf", pdf)
			}).json(t, &v)
		}
		r := postCandidateDocument(t, tok, guarantor, "identity", "id.jpg", exifJPEG(t))
		if r.Status != 201 {
			t.Fatalf("image: %d %s", r.Status, r.Body)
		}
		v = candidateView{}
		r.json(t, &v)
		g := v.People[1]
		if len(g.Documents) != 1 || g.Documents[0].ContentType != "image/jpeg" {
			t.Fatalf("guarantor documents: %+v", g.Documents)
		}
		docID = g.Documents[0].ID
		var key, version string
		if err := env.super.QueryRow(`SELECT object_key, object_version FROM candidate_documents WHERE id = $1`, docID).Scan(&key, &version); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(key, owner.ID+"/candidates/"+file.ID+"/") {
			t.Errorf("key %s", key)
		}
		obj, err := env.s3.GetObject(context.Background(), bucket, key, minio.GetObjectOptions{VersionID: version})
		if err != nil {
			t.Fatal(err)
		}
		stored, _ := io.ReadAll(obj)
		_ = obj.Close()
		if bytes.Contains(stored, []byte("SECRET-MAKER")) || bytes.Contains(stored, []byte("Exif")) {
			t.Error("the stored image kept its metadata")
		}
		// A missing retention is an error or an empty mode; a mode set is a lock.
		if mode, _, err := env.s3.GetObjectRetention(context.Background(), bucket, key, version); err == nil && mode != nil && *mode != "" {
			t.Errorf("a candidate document is locked: %v", *mode)
		}
		if n := superCount(t, `SELECT count(*) FROM documents WHERE object_key LIKE $1`, "%/candidates/%"); n != 0 {
			t.Error("a candidate document entered the archive")
		}
		if v.Assessment.Complete {
			t.Error("complete with the guarantor's domicile, activity and resources missing")
		}
		missing := map[string]int{}
		for _, p := range v.Assessment.People {
			missing[p.PersonID] = len(p.Missing)
		}
		if missing[applicant] != 0 || missing[guarantor] != 3 {
			t.Errorf("missing %v", missing)
		}
		var link struct {
			URL string `json:"url"`
		}
		if r := call(t, "GET", "/candidate-documents/"+docID+"/content", req{tok: tok}); r.Status != 200 {
			t.Fatalf("link: %d %s", r.Status, r.Body)
		} else {
			r.json(t, &link)
		}
		if !strings.Contains(link.URL, "attachment") {
			t.Errorf("link %s", link.URL)
		}
		// A removal whose transaction failed after the object went (Graphify
		// on #329): the row is left without its object, and a retry must
		// still remove it. The object is deleted here as that half-failure
		// would have left it.
		if err := env.s3.RemoveObject(context.Background(), bucket, key, minio.RemoveObjectOptions{VersionID: version}); err != nil {
			t.Fatal(err)
		}
		audited(t, seen, "DELETE /candidate-documents/{id}", 200, func() resp {
			return call(t, "DELETE", "/candidate-documents/"+docID, req{tok: tok})
		})
		if n := superCount(t, `SELECT count(*) FROM candidate_documents WHERE id = $1`, docID); n != 0 {
			t.Error("the retried removal left the row")
		}
		if n := objectVersions(t, key); n != 0 {
			t.Errorf("%d versions left of a removed document", n)
		}
	})

	t.Run("the audit trail holds no personal data", func(t *testing.T) {
		rows, err := env.super.Query(`SELECT action, coalesce(before::text, ''), coalesce(after::text, '') FROM audit_events
			WHERE owner_id = $1 AND action LIKE 'candidate.%'`, owner.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		n := 0
		for rows.Next() {
			var action, before, after string
			if err := rows.Scan(&action, &before, &after); err != nil {
				t.Fatal(err)
			}
			n++
			for _, s := range []string{"Exemple", "Garant", "example.invalid", "Dossier", "Sans annonce", "Retiré"} {
				if strings.Contains(before+after, s) {
					t.Errorf("%s holds %q: %s %s", action, s, before, after)
				}
			}
			// Amounts as whole JSON numbers: the same digits inside an id are
			// not an amount.
			for _, n := range []string{"275000", "320000", "70000", "72000"} {
				if regexp.MustCompile(`[:\[,]\s*` + n + `\b`).MatchString(before + after) {
					t.Errorf("%s holds the amount %s: %s %s", action, n, before, after)
				}
			}
		}
		if n == 0 {
			t.Fatal("no candidate audit event")
		}
	})

	t.Run("the accountant and another owner see nothing", func(t *testing.T) {
		superExec(t, `INSERT INTO owner_grants (id, owner_id, grantee_sub, role, granted_at, created_by, updated_at, updated_by)
			VALUES ($1, $2, $3, 'accountant', now(), 'itest', now(), 'itest')`, uuid.Must(uuid.NewV7()), owner.ID, subCandA)
		acc := token(t, subCandA)
		for _, c := range []struct{ method, path string }{{"GET", path}, {"GET", "/candidates/" + file.ID}} {
			if r := call(t, c.method, c.path, req{tok: acc, scope: owner.ID}); r.Status != 403 {
				t.Errorf("the accountant %s %s: %d", c.method, c.path, r.Status)
			}
		}
		if r := call(t, "GET", path, req{tok: tokX}); r.Status != 404 {
			t.Errorf("another owner lists: %d", r.Status)
		}
		for _, c := range []struct{ method, path string }{{"GET", "/candidates/" + file.ID}, {"DELETE", "/candidates/" + file.ID},
			{"DELETE", "/candidate-people/" + applicant}} {
			if r := call(t, c.method, c.path, req{tok: tokX}); r.Status != 404 {
				t.Errorf("another owner %s %s: %d", c.method, c.path, r.Status)
			}
		}
		if r := postCandidateDocument(t, tokX, applicant, "identity", "id.pdf", pdf); r.Status != 404 {
			t.Errorf("another owner files a document: %d", r.Status)
		}
		rlsZeroRows(t, owner.ID, other.ID, subCand, subCandX, asset.ID, map[string]string{
			"candidates": "owner_id = $1", "candidate_people": "owner_id = $1", "candidate_documents": "owner_id = $1"})
		// The accountant's own reading, past the service: RLS refuses it too.
		var n int
		if err := asAPI(t, owner.ID, subCandA, func(tx *sql.Tx) error {
			return tx.QueryRow(`SELECT count(*) FROM candidates`).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("the accountant reads %d files through RLS", n)
		}
	})

	t.Run("erasing a file deletes every version of its documents and keeps a dated trace", func(t *testing.T) {
		prefix := owner.ID + "/candidates/" + file.ID + "/"
		if n := objectVersions(t, prefix); n != 4 {
			t.Fatalf("%d objects before erasing, want the applicant's 4", n)
		}
		audited(t, seen, "DELETE /candidates/{id}", 204, func() resp {
			return call(t, "DELETE", "/candidates/"+file.ID, req{tok: tok})
		})
		if n := objectVersions(t, prefix); n != 0 {
			t.Errorf("%d versions left after erasing", n)
		}
		if n := superCount(t, `SELECT count(*) FROM candidate_people WHERE candidate_id = $1`, file.ID) +
			superCount(t, `SELECT count(*) FROM candidate_documents WHERE candidate_id = $1`, file.ID); n != 0 {
			t.Errorf("%d people or documents left", n)
		}
		var v candidateView
		call(t, "GET", "/candidates/"+file.ID, req{tok: tok}).json(t, &v)
		if v.State != "deleted" || v.Label != "" || v.PurgedAt == nil || v.ListingID == nil || len(v.People) != 0 {
			t.Errorf("trace: %+v", v)
		}
		if r := call(t, "PUT", "/candidates/"+file.ID, req{tok: tok, ifMatch: etag(v.Version), body: map[string]any{"label": "x"}}); r.problemType(t) != "candidate/not-open" {
			t.Errorf("an erased file changed: %d %s", r.Status, r.Body)
		}
		if r := call(t, "POST", "/candidates/"+file.ID+"/people", req{tok: tok, body: map[string]any{"role": "applicant", "last_name": "X"}}); r.problemType(t) != "candidate/not-open" {
			t.Errorf("a person added to an erased file: %d", r.Status)
		}
		if r := call(t, "DELETE", "/candidates/"+file.ID, req{tok: tok}); r.Status != 204 {
			t.Errorf("erasing again: %d", r.Status)
		}
		var raw json.RawMessage
		call(t, "GET", path, req{tok: tok}).json(t, &raw)
		if strings.Contains(string(raw), "Dossier") {
			t.Error("the erased label is still listed")
		}
	})
}

// mustFind returns the id of the asset's file labelled label.
func mustFind(t *testing.T, path, label string) string {
	t.Helper()
	var all []candidateView
	call(t, "GET", path, req{tok: token(t, subCand)}).json(t, &all)
	for _, f := range all {
		if f.Label == label {
			return f.ID
		}
	}
	t.Fatalf("no file %q", label)
	return ""
}

// lastPerson returns the id of a file's last person.
func lastPerson(t *testing.T, file string) string {
	t.Helper()
	var v candidateView
	call(t, "GET", "/candidates/"+file, req{tok: token(t, subCand)}).json(t, &v)
	if len(v.People) == 0 {
		t.Fatal("no person")
	}
	return v.People[len(v.People)-1].ID
}
