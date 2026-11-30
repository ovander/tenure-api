package listing

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/audit"
	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/db"
	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/inventory"
	"github.com/ovander/tenure-api/internal/lease"
	"github.com/ovander/tenure-api/internal/params"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/portfolio"
)

// maxCaption is the longest caption a photo takes (asset_photos.caption).
const maxCaption = 200

// Service serves the listing module with the API role.
type Service struct {
	DB        *db.DB
	Repo      Repository
	Photos    inventory.PhotoStore
	Portfolio portfolio.Service
	Params    params.Repository
	Issuer    document.Issuer
	// Lease reads the relocation rule a new lease would meet; set after the
	// lease service, which holds this one to close listings.
	Lease lease.Service
	Now   func() time.Time
	NewID func() uuid.UUID
}

func (s Service) now() time.Time { return s.Now().UTC().Truncate(time.Microsecond) }

func paris() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return time.UTC
	}
	return loc
}

// scoped is the caller's scope; an accountant has no access to an asset's
// photos or listing (RENT-BE-001 §3, Q-144).
func scoped(p *auth.Principal, requestID string) (db.Scope, error) {
	if p.Active == nil || p.Active.Role == auth.RoleAccountant {
		return db.Scope{}, invariant.ErrForbidden
	}
	return p.DBScope(requestID), nil
}

// PhotoView is a photo of an asset's gallery.
type PhotoView struct {
	ID        uuid.UUID `json:"id"`
	AssetID   uuid.UUID `json:"asset_id"`
	SHA256    string    `json:"sha256"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Caption   string    `json:"caption"`
	Position  int       `json:"position"`
	Cover     bool      `json:"cover"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
}

// PhotoInput is what changes on a photo: its caption, position and cover.
type PhotoInput struct {
	Caption  string `json:"caption"`
	Position int    `json:"position"`
	Cover    bool   `json:"cover"`
}

func photoView(r photoRow) PhotoView {
	return PhotoView{ID: r.ID, AssetID: r.AssetID, SHA256: r.SHA256, Width: r.Width, Height: r.Height, Caption: r.Caption,
		Position: r.Position, Cover: r.Cover, Version: r.Version, CreatedAt: r.CreatedAt}
}

func validCaption(c string) invariant.Fields {
	var f invariant.Fields
	if utf8.RuneCountInString(c) > maxCaption {
		f.Add("caption", fmt.Sprintf("La légende tient en %d caractères.", maxCaption))
	}
	return f
}

// Gallery returns an asset's photos, by position.
func (s Service) Gallery(ctx context.Context, p *auth.Principal, requestID string, asset uuid.UUID) ([]PhotoView, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return nil, err
	}
	out := []PhotoView{}
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		ok, err := s.Repo.AssetExists(ctx, asset)
		if err != nil {
			return err
		}
		if !ok {
			return invariant.ErrNotFound
		}
		rows, err := s.Repo.Photos(ctx, asset)
		for _, r := range rows {
			out = append(out, photoView(r))
		}
		return err
	})
	return out, err
}

// ExitPhoto is a photo of the asset's last exit inventory a listing may show:
// its image is GET /inventories/{inventory_id}/photos/{photo_id}/content.
type ExitPhoto struct {
	PhotoID uuid.UUID `json:"photo_id"`
	// Room and Item are where it was taken, as the inventory names them.
	Room string `json:"room"`
	Item string `json:"item"`
}

// ExitPhotosView is the exit inventory a listing may take photos from, and
// those photos; without a signed or issued exit inventory, no photo.
type ExitPhotosView struct {
	InventoryID *uuid.UUID   `json:"inventory_id,omitempty"`
	DoneOn      *period.Date `json:"done_on,omitempty" swaggertype:"string" format:"date"`
	Photos      []ExitPhoto  `json:"photos"`
}

// ExitPhotos returns the photos of the asset's last signed or issued exit
// inventory that a listing may show beside the gallery (Q-144, #320).
func (s Service) ExitPhotos(ctx context.Context, p *auth.Principal, requestID string, asset uuid.UUID) (ExitPhotosView, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return ExitPhotosView{}, err
	}
	out := ExitPhotosView{Photos: []ExitPhoto{}}
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		ok, err := s.Repo.AssetExists(ctx, asset)
		if err != nil {
			return err
		}
		if !ok {
			return invariant.ErrNotFound
		}
		rows, err := s.Repo.exitPhotoRows(ctx, asset)
		if err != nil {
			return err
		}
		out = exitPhotosView(rows)
		return nil
	})
	return out, err
}

// exitPhotosView shapes the rows of one exit inventory.
func exitPhotosView(rows []exitPhotoRow) ExitPhotosView {
	out := ExitPhotosView{Photos: make([]ExitPhoto, 0, len(rows))}
	for i, r := range rows {
		if i == 0 {
			id, on := r.InventoryID, period.FromTime(r.DoneOn)
			out.InventoryID, out.DoneOn = &id, &on
		}
		out.Photos = append(out.Photos, ExitPhoto{PhotoID: r.PhotoID, Room: r.Room, Item: r.Item})
	}
	return out
}

// UploadPhoto adds a photo to an asset's gallery through the inventory
// photo pipeline (quarantine, antivirus failing closed, metadata stripped)
// and archives it under compliance lock at
// <owner>/asset/<asset>/photos/<photo>.jpg. It goes last in the gallery;
// the first photo of a gallery without a cover becomes its cover. Its row
// and its audit event asset.photo.add are written in one transaction.
func (s Service) UploadPhoto(ctx context.Context, p *auth.Principal, requestID string, asset uuid.UUID, caption string, file io.Reader) (PhotoView, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return PhotoView{}, err
	}
	caption = strings.TrimSpace(caption)
	if f := validCaption(caption); len(f) > 0 {
		return PhotoView{}, f
	}
	if s.Photos.Scanner == nil {
		return PhotoView{}, invariant.New(document.TypeScanUnavailable, "no scanner configured")
	}
	// Fail fast on an asset of another scope, before the upload is streamed.
	if err := s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		ok, err := s.Repo.AssetExists(ctx, asset)
		if err == nil && !ok {
			err = invariant.ErrNotFound
		}
		return err
	}); err != nil {
		return PhotoView{}, err
	}
	id := s.NewID()
	c, err := s.Photos.Ingest(ctx, sc.OwnerID, id, file)
	if c.Infected != "" {
		slog.WarnContext(ctx, "asset photo rejected by antivirus", "owner_id", sc.OwnerID, "sub", p.Sub, "signature", c.Infected,
			"sha256", c.OriginalSHA256, "size", c.OriginalSize, "request_id", requestID)
		if err := s.DB.InScope(ctx, sc, func(ctx context.Context) error {
			return audit.Record(ctx, "asset.photo.reject", audit.Entity{Type: "asset", ID: asset.String()}, nil,
				map[string]any{"sha256": c.OriginalSHA256, "size_bytes": c.OriginalSize, "signature": c.Infected})
		}); err != nil {
			return PhotoView{}, err
		}
	}
	if err != nil {
		if inventory.IsScanFailure(err) {
			slog.ErrorContext(ctx, "asset photo scan failed", "error", err, "request_id", requestID)
			return PhotoView{}, invariant.New(document.TypeScanUnavailable, "")
		}
		return PhotoView{}, err
	}
	var out PhotoView
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		ps, err := s.Photos.Params.Load(ctx)
		if err != nil {
			return err
		}
		now := s.now()
		years, err := ps.Int64(document.KeyArchiveRetention, period.FromTime(now.In(paris())))
		if err != nil {
			return err
		}
		key := fmt.Sprintf("%s/asset/%s/photos/%s.jpg", sc.OwnerID, asset, id)
		version, err := document.Archive(ctx, s.Photos.Store, key, c.Bytes, "image/jpeg", c.SHA256, document.RetainUntil(now.In(paris()), years).Time())
		if err != nil {
			return err
		}
		// Concurrent uploads to one gallery take distinct positions and a
		// single cover.
		if err := s.Repo.LockGallery(ctx, asset); err != nil {
			return err
		}
		pos, hasCover, err := s.Repo.NextPosition(ctx, asset)
		if err != nil {
			return err
		}
		row := photoRow{ID: id, OwnerID: sc.OwnerID, AssetID: asset, ObjectKey: key, ObjectVersion: version, SHA256: c.SHA256,
			OriginalSHA256: c.OriginalSHA256, Width: c.Width, Height: c.Height, Caption: caption, Position: pos, Cover: !hasCover,
			Version: 1, CreatedAt: now, CreatedBy: p.Sub, UpdatedAt: now, UpdatedBy: p.Sub}
		if err := s.Repo.InsertPhoto(ctx, row); err != nil {
			return err
		}
		out = photoView(row)
		return audit.Record(ctx, "asset.photo.add", audit.Entity{Type: "asset", ID: asset.String()}, nil,
			map[string]any{"photo": out, "original_sha256": c.OriginalSHA256, "original_size_bytes": c.OriginalSize, "size_bytes": len(c.Bytes)})
	})
	return out, err
}

// lockedPhoto reads a photo once its gallery is locked, so that the
// positions and the cover it changes are not moved by another transaction
// meanwhile.
func (s Service) lockedPhoto(ctx context.Context, id uuid.UUID) (photoRow, bool, error) {
	cur, ok, err := s.Repo.Photo(ctx, id)
	if err != nil || !ok {
		return cur, ok, err
	}
	if err := s.Repo.LockGallery(ctx, cur.AssetID); err != nil {
		return photoRow{}, false, err
	}
	return s.Repo.Photo(ctx, id)
}

// UpdatePhoto changes a photo's caption, position and cover when its
// version matches: moving it renumbers the gallery without gap, and making
// it the cover drops the asset's other cover. A removed photo no longer
// changes.
func (s Service) UpdatePhoto(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID, version int, in PhotoInput) (PhotoView, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return PhotoView{}, err
	}
	in.Caption = strings.TrimSpace(in.Caption)
	f := validCaption(in.Caption)
	if in.Position < 0 {
		f.Add("position", "La position est un entier positif ou nul.")
	}
	if len(f) > 0 {
		return PhotoView{}, f
	}
	var out PhotoView
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		cur, ok, err := s.lockedPhoto(ctx, id)
		if err != nil {
			return err
		}
		if !ok || cur.RemovedAt != nil {
			return invariant.ErrNotFound
		}
		if cur.Version != version {
			return invariant.ErrStale
		}
		before := photoView(cur)
		now := s.now()
		if in.Cover && !cur.Cover {
			if err := s.Repo.ClearCover(ctx, cur.AssetID, id, now, p.Sub); err != nil {
				return err
			}
		}
		pos := in.Position
		if pos != cur.Position {
			// The others make room: the gallery keeps a gapless order.
			if pos, err = s.Repo.Reorder(ctx, cur.AssetID, id, pos, now, p.Sub); err != nil {
				return err
			}
		}
		next := cur
		next.Caption, next.Position, next.Cover, next.UpdatedAt, next.UpdatedBy = in.Caption, pos, in.Cover, now, p.Sub
		if err := s.Repo.UpdatePhoto(ctx, next, version); err != nil {
			return err
		}
		next.Version = version + 1
		out = photoView(next)
		return audit.Record(ctx, "asset.photo.update", audit.Entity{Type: "asset", ID: cur.AssetID.String()}, before, out)
	})
	return out, err
}

// RemovePhoto takes a photo out of the gallery and renumbers the others
// without gap. Its archived file stays under its retention; the removal is
// final.
func (s Service) RemovePhoto(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) error {
	sc, err := scoped(p, requestID)
	if err != nil {
		return err
	}
	return s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		cur, ok, err := s.lockedPhoto(ctx, id)
		if err != nil {
			return err
		}
		if !ok || cur.RemovedAt != nil {
			return invariant.ErrNotFound
		}
		before := photoView(cur)
		now := s.now()
		next := cur
		next.Cover, next.RemovedAt, next.UpdatedAt, next.UpdatedBy = false, &now, now, p.Sub
		if err := s.Repo.UpdatePhoto(ctx, next, cur.Version); err != nil {
			return err
		}
		// The gallery keeps a gapless order.
		if err := s.Repo.Compact(ctx, cur.AssetID, now, p.Sub); err != nil {
			return err
		}
		// A draft listing no longer shows it.
		if err := s.Repo.DropFromDrafts(ctx, cur.AssetID, id); err != nil {
			return err
		}
		return audit.Record(ctx, "asset.photo.remove", audit.Entity{Type: "asset", ID: cur.AssetID.String()}, before,
			map[string]any{"photo_id": id, "removed_at": now})
	})
}

// PhotoContent returns a short-lived link to a photo shown inline, and
// records the view as an audit event, as a document download is.
func (s Service) PhotoContent(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) (document.Link, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return document.Link{}, err
	}
	var out document.Link
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		ph, ok, err := s.Repo.Photo(ctx, id)
		if err != nil {
			return err
		}
		if !ok || ph.RemovedAt != nil {
			return invariant.ErrNotFound
		}
		u, err := s.Photos.Store.PresignGet(ctx, ph.ObjectKey, ph.ObjectVersion, document.SignedURLTTL, url.Values{
			"response-content-disposition": {"inline"},
			"response-content-type":        {"image/jpeg"},
			"x-tenure-sub":                 {p.Sub},
			"x-tenure-photo":               {ph.ID.String()},
		})
		if err != nil {
			return err
		}
		out = document.Link{URL: u.String(), ExpiresAt: s.Now().UTC().Add(document.SignedURLTTL).Truncate(time.Second)}
		return audit.Record(ctx, "asset.photo.view", audit.Entity{Type: "asset", ID: ph.AssetID.String()}, nil,
			map[string]any{"photo_id": ph.ID, "expires_at": out.ExpiresAt})
	})
	return out, err
}
