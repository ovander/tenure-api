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

type listingRow struct {
	ID           uuid.UUID  `gorm:"column:id;primaryKey"`
	OwnerID      uuid.UUID  `gorm:"column:owner_id"`
	AssetID      uuid.UUID  `gorm:"column:asset_id"`
	State        string     `gorm:"column:state"`
	Title        string     `gorm:"column:title"`
	Body         string     `gorm:"column:body"`
	AvailableOn  *time.Time `gorm:"column:available_on"`
	Furnished    bool       `gorm:"column:furnished"`
	RentCents    int64      `gorm:"column:rent_cents"`
	ChargesCents int64      `gorm:"column:charges_cents"`
	ChargesMode  string     `gorm:"column:charges_mode"`
	DepositCents int64      `gorm:"column:deposit_cents"`
	DocumentID   *uuid.UUID `gorm:"column:document_id"`
	Number       string     `gorm:"column:number"`
	IssuedAt     *time.Time `gorm:"column:issued_at"`
	ClosedAt     *time.Time `gorm:"column:closed_at"`
	ClosingLease *uuid.UUID `gorm:"column:closing_lease_id"`
	ExportText   string     `gorm:"column:export_text"`
	Version      int        `gorm:"column:version"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	CreatedBy    string     `gorm:"column:created_by"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
	UpdatedBy    string     `gorm:"column:updated_by"`
}

func (listingRow) TableName() string { return "listings" }

type listingPhotoRow struct {
	OwnerID   uuid.UUID `gorm:"column:owner_id"`
	ListingID uuid.UUID `gorm:"column:listing_id"`
	Source    string    `gorm:"column:source"`
	PhotoID   uuid.UUID `gorm:"column:photo_id"`
	Position  int       `gorm:"column:position"`
}

func (listingPhotoRow) TableName() string { return "listing_photos" }

// LockListings serialises the drafts of an asset's listing until the
// transaction ends.
func (Repository) LockListings(ctx context.Context, asset uuid.UUID) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "asset-listing:"+asset.String()).Error
}

// CurrentListing is an asset's draft, or else its last listing.
func (Repository) CurrentListing(ctx context.Context, asset uuid.UUID) (listingRow, bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return listingRow{}, false, err
	}
	var rows []listingRow
	err = t.Where("asset_id = ?", asset).Order("state = 'draft' DESC, created_at DESC, id DESC").Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return listingRow{}, false, err
	}
	return rows[0], true, nil
}

// Listing returns a listing by id.
func (Repository) Listing(ctx context.Context, id uuid.UUID) (listingRow, bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return listingRow{}, false, err
	}
	var rows []listingRow
	if err := t.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return listingRow{}, false, err
	}
	return rows[0], true, nil
}

// InsertListing records a new draft.
func (Repository) InsertListing(ctx context.Context, r listingRow) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Create(&r).Error
}

// UpdateDraft changes a draft's terms when its version matches.
func (Repository) UpdateDraft(ctx context.Context, r listingRow, version int) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	res := t.Model(&listingRow{}).Where("id = ? AND version = ? AND state = 'draft'", r.ID, version).Updates(map[string]any{
		"title": r.Title, "body": r.Body, "available_on": r.AvailableOn, "furnished": r.Furnished, "rent_cents": r.RentCents,
		"charges_cents": r.ChargesCents, "charges_mode": r.ChargesMode, "deposit_cents": r.DepositCents,
		"version": version + 1, "updated_at": r.UpdatedAt, "updated_by": r.UpdatedBy})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return invariant.ErrStale
	}
	return nil
}

// ListingPhotos returns a listing's photos, in order.
func (Repository) ListingPhotos(ctx context.Context, listing uuid.UUID) ([]listingPhotoRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []listingPhotoRow
	err = t.Where("listing_id = ?", listing).Order("position").Find(&rows).Error
	return rows, err
}

// ReplaceListingPhotos sets a draft's photos.
func (Repository) ReplaceListingPhotos(ctx context.Context, listing uuid.UUID, rows []listingPhotoRow) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	if err := t.Where("listing_id = ?", listing).Delete(&listingPhotoRow{}).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	return t.Create(&rows).Error
}

// PreviousTerms are the terms of the asset's latest lease, out of draft,
// that a new listing starts from.
type PreviousTerms struct {
	RentCents      int64
	ProvisionCents int64
	DepositCents   int64
	Kind           string
}

// LastLeaseTerms returns the terms of the latest lease of an asset that left
// its draft state.
func (Repository) LastLeaseTerms(ctx context.Context, asset uuid.UUID) (PreviousTerms, bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return PreviousTerms{}, false, err
	}
	var rows []PreviousTerms
	err = t.Raw(`SELECT l.rent_cents, l.provision_cents, l.deposit_cents, l.kind::text AS kind
		FROM leases l JOIN lease_assets la ON la.lease_id = l.id
		WHERE la.asset_id = ? AND l.state <> 'draft'
		ORDER BY l.start_on DESC, l.id DESC LIMIT 1`, asset).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return PreviousTerms{}, false, err
	}
	return rows[0], true, nil
}

// exitPhotoRow is a photo of an asset's own rooms in its latest signed or
// issued exit inventory, with where it was taken.
type exitPhotoRow struct {
	InventoryID uuid.UUID `gorm:"column:inventory_id"`
	DoneOn      time.Time `gorm:"column:done_on"`
	PhotoID     uuid.UUID `gorm:"column:photo_id"`
	Room        string    `gorm:"column:room"`
	Item        string    `gorm:"column:item"`
}

// exitPhotoRows returns the photos of the asset's own rooms in its latest
// signed or issued exit inventory, by item and then as taken: the ones a
// listing may show beside the gallery.
func (Repository) exitPhotoRows(ctx context.Context, asset uuid.UUID) ([]exitPhotoRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []exitPhotoRow
	err = t.Raw(`WITH last_exit AS (
			SELECT i.id, i.done_on FROM inventories i JOIN lease_assets la ON la.lease_id = i.lease_id
			WHERE la.asset_id = ? AND i.kind = 'exit' AND i.state IN ('signed', 'issued')
			ORDER BY i.done_on DESC, i.id DESC LIMIT 1)
		SELECT e.id AS inventory_id, e.done_on, p.id AS photo_id, it.room_label AS room, it.label AS item
		FROM last_exit e
		JOIN inventory_photos p ON p.inventory_id = e.id
		JOIN inventory_items it ON it.id = p.item_id
		JOIN asset_rooms r ON r.id = it.room_id
		WHERE r.asset_id = ?
		ORDER BY it.position, p.created_at, p.id`, asset, asset).Scan(&rows).Error
	return rows, err
}

// ExitPhotos returns the ids of the photos a listing may show from the
// asset's last exit inventory (exitPhotoRows): what GET
// /assets/{id}/exit-photos offers is what a listing accepts.
func (r Repository) ExitPhotos(ctx context.Context, asset uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.exitPhotoRows(ctx, asset)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, x := range rows {
		ids = append(ids, x.PhotoID)
	}
	return ids, nil
}

// DropFromDrafts takes a removed gallery photo out of the asset's draft
// listing; an issued listing keeps the photo it was issued with.
func (Repository) DropFromDrafts(ctx context.Context, asset, photo uuid.UUID) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Exec(`DELETE FROM listing_photos lp USING listings l
		WHERE lp.listing_id = l.id AND l.asset_id = ? AND l.state = 'draft' AND lp.source = 'asset' AND lp.photo_id = ?`, asset, photo).Error
}

// photoObject is an archived photo a listing shows: its object and caption.
type photoObject struct {
	Source        string
	PhotoID       uuid.UUID
	ObjectKey     string
	ObjectVersion string
	SHA256        string
	Caption       string
}

// PhotoObjects returns the archived objects of a listing's photos, in its
// order: a gallery photo even when removed since (an issued listing keeps
// what it was issued with), an exit inventory's photo.
func (Repository) PhotoObjects(ctx context.Context, listing uuid.UUID) ([]photoObject, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []photoObject
	err = t.Raw(`SELECT lp.source::text AS source, lp.photo_id,
			coalesce(a.object_key, i.object_key) AS object_key, coalesce(a.object_version, i.object_version) AS object_version,
			coalesce(a.sha256, i.sha256) AS sha256, coalesce(a.caption, '') AS caption
		FROM listing_photos lp
		LEFT JOIN asset_photos a ON lp.source = 'asset' AND a.id = lp.photo_id
		LEFT JOIN inventory_photos i ON lp.source = 'inventory' AND i.id = lp.photo_id
		WHERE lp.listing_id = ?
		ORDER BY lp.position`, listing).Scan(&rows).Error
	return rows, err
}

// MarkIssued records a draft issued into its document, with the text its
// export gives back, when its version matches.
func (Repository) MarkIssued(ctx context.Context, r listingRow, version int) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	res := t.Model(&listingRow{}).Where("id = ? AND version = ? AND state = 'draft'", r.ID, version).Updates(map[string]any{
		"state": "issued", "document_id": r.DocumentID, "number": r.Number, "issued_at": r.IssuedAt, "export_text": r.ExportText,
		"version": version + 1, "updated_at": r.UpdatedAt, "updated_by": r.UpdatedBy})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return invariant.ErrStale
	}
	return nil
}

// CloseIssued closes the issued listings of the assets of a lease being
// activated and links them to it; it returns the listings it closed.
func (Repository) CloseIssued(ctx context.Context, lease uuid.UUID, assets []uuid.UUID, at time.Time, by string) ([]listingRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []listingRow
	err = t.Raw(`UPDATE listings SET state = 'closed', closed_at = ?, closing_lease_id = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE asset_id IN ? AND state = 'issued' RETURNING *`, at, lease, at, by, assets).Scan(&rows).Error
	return rows, err
}

// HasOpenIssued reports whether an asset has an issued listing that no lease
// has closed yet.
func (Repository) HasOpenIssued(ctx context.Context, asset uuid.UUID) (bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return false, err
	}
	var n int64
	err = t.Model(&listingRow{}).Where("asset_id = ? AND state = 'issued'", asset).Count(&n).Error
	return n > 0, err
}
