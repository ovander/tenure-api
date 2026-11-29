package listing

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ovander/tenure-api/internal/db"
	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/invariant"
)

// Repository runs the listing module's SQL; RLS scopes every query.
type Repository struct{}

type photoRow struct {
	ID             uuid.UUID  `gorm:"column:id;primaryKey"`
	OwnerID        uuid.UUID  `gorm:"column:owner_id"`
	AssetID        uuid.UUID  `gorm:"column:asset_id"`
	ObjectKey      string     `gorm:"column:object_key"`
	ObjectVersion  string     `gorm:"column:object_version"`
	SHA256         string     `gorm:"column:sha256"`
	OriginalSHA256 string     `gorm:"column:original_sha256"`
	Width          int        `gorm:"column:width"`
	Height         int        `gorm:"column:height"`
	Caption        string     `gorm:"column:caption"`
	Position       int        `gorm:"column:position"`
	Cover          bool       `gorm:"column:cover"`
	RemovedAt      *time.Time `gorm:"column:removed_at"`
	Version        int        `gorm:"column:version"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	CreatedBy      string     `gorm:"column:created_by"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
	UpdatedBy      string     `gorm:"column:updated_by"`
}

func (photoRow) TableName() string { return "asset_photos" }

// AssetExists reports whether the scope holds the asset.
func (Repository) AssetExists(ctx context.Context, id uuid.UUID) (bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return false, err
	}
	var n int64
	err = t.Table("assets").Where("id = ?", id).Count(&n).Error
	return n > 0, err
}

// Photos returns an asset's photos in the gallery, by position.
func (Repository) Photos(ctx context.Context, asset uuid.UUID) ([]photoRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []photoRow
	err = t.Where("asset_id = ? AND removed_at IS NULL", asset).Order("position, created_at, id").Find(&rows).Error
	return rows, err
}

// Photo returns one photo of the scope, removed or not.
func (Repository) Photo(ctx context.Context, id uuid.UUID) (photoRow, bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return photoRow{}, false, err
	}
	var rows []photoRow
	if err := t.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return photoRow{}, false, err
	}
	return rows[0], true, nil
}

// LockGallery serialises the changes to an asset's gallery (positions and
// cover) until the transaction ends.
func (Repository) LockGallery(ctx context.Context, asset uuid.UUID) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "asset-gallery:"+asset.String()).Error
}

// NextPosition is the position after an asset's last photo, and whether it
// has a cover yet.
func (Repository) NextPosition(ctx context.Context, asset uuid.UUID) (int, bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return 0, false, err
	}
	var r struct {
		Next   int
		Covers int64
	}
	err = t.Raw(`SELECT coalesce(max(position) + 1, 0) AS next, count(*) FILTER (WHERE cover) AS covers
		FROM asset_photos WHERE asset_id = ? AND removed_at IS NULL`, asset).Scan(&r).Error
	return r.Next, r.Covers > 0, err
}

// InsertPhoto records an archived photo.
func (Repository) InsertPhoto(ctx context.Context, r photoRow) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Create(&r).Error
}

// UpdatePhoto writes a photo's caption, position, cover and removal when its
// version matches.
func (Repository) UpdatePhoto(ctx context.Context, r photoRow, version int) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	res := t.Model(&photoRow{}).Where("id = ? AND version = ?", r.ID, version).Updates(map[string]any{
		"caption": r.Caption, "position": r.Position, "cover": r.Cover, "removed_at": r.RemovedAt,
		"version": version + 1, "updated_at": r.UpdatedAt, "updated_by": r.UpdatedBy,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return invariant.ErrStale
	}
	return nil
}

// Reorder moves a photo to position pos in its asset's gallery and
// renumbers the others from 0, so the gallery's order has no gap or tie; a
// photo whose position changes is bumped a version. It returns the
// position the photo takes, at most the gallery's last.
func (Repository) Reorder(ctx context.Context, asset, id uuid.UUID, pos int, at time.Time, by string) (int, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return 0, err
	}
	var ids []uuid.UUID
	if err := t.Model(&photoRow{}).Where("asset_id = ? AND removed_at IS NULL AND id <> ?", asset, id).
		Order("position, created_at, id").Pluck("id", &ids).Error; err != nil {
		return 0, err
	}
	pos = min(max(pos, 0), len(ids))
	order := append(append(append([]uuid.UUID{}, ids[:pos]...), id), ids[pos:]...)
	for i, pid := range order {
		if pid == id {
			continue
		}
		if err := t.Model(&photoRow{}).Where("id = ? AND position <> ?", pid, i).
			Updates(map[string]any{"position": i, "version": gorm.Expr("version + 1"), "updated_at": at, "updated_by": by}).Error; err != nil {
			return 0, err
		}
	}
	return pos, nil
}

// Compact renumbers an asset's gallery from 0 in its order, after a
// removal, so it keeps no gap; a photo whose position changes is bumped a
// version.
func (Repository) Compact(ctx context.Context, asset uuid.UUID, at time.Time, by string) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	if err := t.Model(&photoRow{}).Where("asset_id = ? AND removed_at IS NULL", asset).
		Order("position, created_at, id").Pluck("id", &ids).Error; err != nil {
		return err
	}
	for i, id := range ids {
		if err := t.Model(&photoRow{}).Where("id = ? AND position <> ?", id, i).
			Updates(map[string]any{"position": i, "version": gorm.Expr("version + 1"), "updated_at": at, "updated_by": by}).Error; err != nil {
			return err
		}
	}
	return nil
}

// ClearCover drops the cover of an asset's other photos.
func (Repository) ClearCover(ctx context.Context, asset, keep uuid.UUID, at time.Time, by string) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Model(&photoRow{}).Where("asset_id = ? AND id <> ? AND cover", asset, keep).
		Updates(map[string]any{"cover": false, "version": gorm.Expr("version + 1"), "updated_at": at, "updated_by": by}).Error
}

// RecentPhotos lists the scope's asset photos archived since a time, for
// archive.verify (document.RecentArchived).
func (Repository) RecentPhotos(ctx context.Context, since time.Time) ([]document.Archived, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []photoRow
	if err := t.Where("created_at >= ?", since).Order("created_at, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]document.Archived, len(rows))
	for i, r := range rows {
		out[i] = document.Archived{ID: r.ID.String(), Key: r.ObjectKey, Version: r.ObjectVersion, SHA256: r.SHA256, CreatedAt: r.CreatedAt}
	}
	return out, nil
}
