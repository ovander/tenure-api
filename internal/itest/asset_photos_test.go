//go:build integration

package itest

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"

	"github.com/ovander/tenure-api/internal/auth"
)

const (
	subAP  = "9996" // owner of the asset gallery scenario (RENT-SPEC-023)
	subAPX = "9997" // another owner
	subAPA = "9998" // the owner's accountant
)

type assetPhotoView struct {
	ID       string `json:"id"`
	AssetID  string `json:"asset_id"`
	SHA256   string `json:"sha256"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Caption  string `json:"caption"`
	Position int    `json:"position"`
	Cover    bool   `json:"cover"`
	Version  int    `json:"version"`
}

// postAssetPhoto uploads a photo to an asset's gallery, the caption first
// and the file last.
func postAssetPhoto(t *testing.T, tok, scope, asset, caption string, content []byte) resp {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	if caption != "" {
		_ = mw.WriteField("caption", caption)
	}
	fw, _ := mw.CreateFormFile("file", "photo.jpg")
	_, _ = fw.Write(content)
	_ = mw.Close()
	r, _ := http.NewRequest("POST", env.server.URL+"/api/v1/assets/"+asset+"/photos", &b)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+tok)
	if scope != "" {
		r.Header.Set(auth.ScopeHeader, scope)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out, _ := io.ReadAll(res.Body)
	return resp{Status: res.StatusCode, Header: res.Header, Body: out}
}

// TestAssetPhotos covers an asset's gallery (RENT-SPEC-023 slice 1, Q-144):
// a camera photo is archived upright with no metadata through the inventory
// pipeline; the first photo is the cover, the next ones go last; one cover
// at a time; captions and order change with If-Match, the file never does;
// a removed photo leaves the gallery and its link; an infected file and a
// file that is not an image are refused; the accountant and another owner
// see nothing.
func TestAssetPhotos(t *testing.T) {
	tok, tokX := token(t, subAP), token(t, subAPX)
	var owner, other, apt idv
	call(t, "PUT", "/me", req{tok: tok, body: map[string]any{"legal_name": "Bailleur Photos", "address": "3 rue P, Lyon"}}).json(t, &owner)
	call(t, "PUT", "/me", req{tok: tokX, body: map[string]any{"legal_name": "Bailleur X", "address": "1 rue X"}}).json(t, &other)
	call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "apartment", "address": "3 rue P, Lyon"}}).json(t, &apt)

	var first, second assetPhotoView
	t.Run("a camera photo is archived upright without metadata, the cover", func(t *testing.T) {
		audited(t, seen, "POST /assets/{id}/photos", 201, func() resp {
			return postAssetPhoto(t, tok, "", apt.ID, "Séjour", exifJPEG(t))
		}).json(t, &first)
		if first.AssetID != apt.ID || first.Width != 2 || first.Height != 4 || !first.Cover || first.Position != 0 || first.Caption != "Séjour" {
			t.Fatalf("first photo %+v", first)
		}
		var key, version string
		if err := env.super.QueryRow(`SELECT object_key, object_version FROM asset_photos WHERE id = $1`, first.ID).Scan(&key, &version); err != nil {
			t.Fatal(err)
		}
		if want := owner.ID + "/asset/" + apt.ID + "/photos/" + first.ID + ".jpg"; key != want {
			t.Errorf("object key %s, want %s", key, want)
		}
		obj, err := env.s3.GetObject(context.Background(), bucket, key, minio.GetObjectOptions{VersionID: version})
		if err != nil {
			t.Fatal(err)
		}
		stored, _ := io.ReadAll(obj)
		_ = obj.Close()
		if bytes.Contains(stored, []byte("GPS")) || bytes.Contains(stored, []byte("SECRET-MAKER")) || bytes.Contains(stored, []byte("Exif")) {
			t.Error("the archived photo kept its metadata")
		}
	})
	t.Run("the next photo goes last; one cover at a time", func(t *testing.T) {
		postAssetPhoto(t, tok, "", apt.ID, "", exifJPEG(t)).json(t, &second)
		if second.Cover || second.Position != 1 {
			t.Fatalf("second photo %+v", second)
		}
		audited(t, seen, "PUT /asset-photos/{id}", 200, func() resp {
			return call(t, "PUT", "/asset-photos/"+second.ID, req{tok: tok, ifMatch: `W/"1"`, body: map[string]any{"caption": "Cuisine", "position": 0, "cover": true}})
		}).json(t, &second)
		var gallery []assetPhotoView
		call(t, "GET", "/assets/"+apt.ID+"/photos", req{tok: tok}).json(t, &gallery)
		covers := 0
		for _, p := range gallery {
			if p.Cover {
				covers++
				if p.ID != second.ID {
					t.Errorf("the cover is %s, want %s", p.ID, second.ID)
				}
			}
		}
		// Moved first, the other renumbered: no gap and no tie.
		if len(gallery) != 2 || covers != 1 || gallery[0].ID != second.ID || gallery[0].Position != 0 || gallery[1].Position != 1 {
			t.Errorf("gallery %+v", gallery)
		}
		if r := call(t, "PUT", "/asset-photos/"+second.ID, req{tok: tok, ifMatch: `W/"1"`, body: map[string]any{"caption": "x"}}); r.Status != 412 {
			t.Errorf("a stale update: %d", r.Status)
		}
		if r := call(t, "PUT", "/asset-photos/"+second.ID, req{tok: tok, ifMatch: `W/"2"`, body: map[string]any{"caption": strings.Repeat("é", 201)}}); r.Status != 422 {
			t.Errorf("a caption too long: %d", r.Status)
		}
		// The file never changes, even for the database owner.
		if _, err := env.super.Exec(`UPDATE asset_photos SET sha256 = repeat('b', 64) WHERE id = $1`, second.ID); err == nil {
			t.Error("a photo's file changed")
		}
	})
	t.Run("a link is signed and audited; a removed photo leaves the gallery", func(t *testing.T) {
		var l struct {
			URL string `json:"url"`
		}
		call(t, "GET", "/asset-photos/"+first.ID+"/content", req{tok: tok}).json(t, &l)
		if !strings.Contains(l.URL, "X-Amz-Signature") {
			t.Errorf("link %q", l.URL)
		}
		if n := superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'asset.photo.view'`, owner.ID); n != 1 {
			t.Errorf("view events: %d", n)
		}
		audited(t, seen, "DELETE /asset-photos/{id}", 204, func() resp { return call(t, "DELETE", "/asset-photos/"+first.ID, req{tok: tok}) })
		var gallery []assetPhotoView
		call(t, "GET", "/assets/"+apt.ID+"/photos", req{tok: tok}).json(t, &gallery)
		if len(gallery) != 1 || gallery[0].ID != second.ID {
			t.Errorf("gallery after removal %+v", gallery)
		}
		// Removing the photo before the last leaves no gap (Graphify, #305).
		var third, fourth assetPhotoView
		postAssetPhoto(t, tok, "", apt.ID, "", exifJPEG(t)).json(t, &third)
		postAssetPhoto(t, tok, "", apt.ID, "", exifJPEG(t)).json(t, &fourth)
		call(t, "DELETE", "/asset-photos/"+third.ID, req{tok: tok})
		gallery = nil
		call(t, "GET", "/assets/"+apt.ID+"/photos", req{tok: tok}).json(t, &gallery)
		if len(gallery) != 2 || gallery[1].ID != fourth.ID || gallery[0].Position != 0 || gallery[1].Position != 1 {
			t.Errorf("gallery after removing a middle photo %+v", gallery)
		}
		if r := call(t, "GET", "/asset-photos/"+first.ID+"/content", req{tok: tok}); r.Status != 404 {
			t.Errorf("a removed photo's link: %d", r.Status)
		}
		if r := call(t, "DELETE", "/asset-photos/"+first.ID, req{tok: tok}); r.Status != 404 {
			t.Errorf("a second removal: %d", r.Status)
		}
	})
	t.Run("an infected file and a file that is not an image are refused", func(t *testing.T) {
		// Refused, with its own audit event (asset.photo.reject), as an inventory photo.
		if r := postAssetPhoto(t, tok, "", apt.ID, "", eicar()); r.Status != 422 {
			t.Errorf("an infected file: %d %s", r.Status, r.Body)
		}
		if n := superCount(t, `SELECT count(*) FROM audit_events WHERE owner_id = $1 AND action = 'asset.photo.reject'`, owner.ID); n != 1 {
			t.Errorf("reject events: %d", n)
		}
		if r := postAssetPhoto(t, tok, "", apt.ID, "", []byte("%PDF-1.4 not a photo")); r.Status != 422 {
			t.Errorf("not an image: %d %s", r.Status, r.Body)
		}
	})
	t.Run("concurrent uploads take distinct positions and one cover (Graphify, #305)", func(t *testing.T) {
		var house idv
		call(t, "POST", "/assets", req{tok: tok, body: map[string]any{"kind": "house", "address": "5 rue P, Lyon"}}).json(t, &house)
		const n = 6
		statuses := make([]int, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				statuses[i] = postAssetPhoto(t, tok, "", house.ID, "", exifJPEG(t)).Status
			}()
		}
		wg.Wait()
		for i, st := range statuses {
			if st != 201 {
				t.Errorf("upload %d: %d", i, st)
			}
		}
		var gallery []assetPhotoView
		call(t, "GET", "/assets/"+house.ID+"/photos", req{tok: tok}).json(t, &gallery)
		covers := 0
		for i, p := range gallery {
			if p.Position != i {
				t.Errorf("photo %d at position %d", i, p.Position)
			}
			if p.Cover {
				covers++
			}
		}
		if len(gallery) != n || covers != 1 {
			t.Errorf("gallery of %d photos with %d covers: %+v", len(gallery), covers, gallery)
		}
	})
	t.Run("the accountant and another owner see nothing", func(t *testing.T) {
		superExec(t, `INSERT INTO owner_grants (id, owner_id, grantee_sub, role, granted_at, created_by, updated_at, updated_by)
			VALUES ($1, $2, $3, 'accountant', now(), 'itest', now(), 'itest')`, uuid.Must(uuid.NewV7()), owner.ID, subAPA)
		if r := call(t, "GET", "/assets/"+apt.ID+"/photos", req{tok: token(t, subAPA), scope: owner.ID}); r.Status != 403 {
			t.Errorf("the accountant reads the gallery: %d", r.Status)
		}
		if r := call(t, "GET", "/assets/"+apt.ID+"/photos", req{tok: tokX}); r.Status != 404 {
			t.Errorf("another owner reads the gallery: %d", r.Status)
		}
		if r := postAssetPhoto(t, tokX, "", apt.ID, "", exifJPEG(t)); r.Status != 404 {
			t.Errorf("another owner uploads: %d", r.Status)
		}
		if r := call(t, "PUT", "/asset-photos/"+second.ID, req{tok: tokX, ifMatch: `W/"2"`, body: map[string]any{"caption": "x"}}); r.Status != 404 {
			t.Errorf("another owner updates: %d", r.Status)
		}
		rlsZeroRows(t, owner.ID, other.ID, subAP, subAPX, apt.ID, map[string]string{"asset_photos": "owner_id = $1"})
	})
}
