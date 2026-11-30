package candidate

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ovander/tenure-api/internal/db"
	"github.com/ovander/tenure-api/internal/invariant"
)

// Repository runs the candidate module's SQL; RLS scopes every query.
type Repository struct{}

type fileRow struct {
	ID           uuid.UUID  `gorm:"column:id;primaryKey"`
	OwnerID      uuid.UUID  `gorm:"column:owner_id"`
	AssetID      uuid.UUID  `gorm:"column:asset_id"`
	ListingID    *uuid.UUID `gorm:"column:listing_id"`
	Label        string     `gorm:"column:label"`
	RentCents    *int64     `gorm:"column:rent_cents"`
	ChargesCents *int64     `gorm:"column:charges_cents"`
	State        string     `gorm:"column:state"`
	DecidedOn    *time.Time `gorm:"column:decided_on"`
	LeaseID      *uuid.UUID `gorm:"column:lease_id"`
	PurgeAfter   *time.Time `gorm:"column:purge_after"`
	PurgedAt     *time.Time `gorm:"column:purged_at"`
	Version      int        `gorm:"column:version"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	CreatedBy    string     `gorm:"column:created_by"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
	UpdatedBy    string     `gorm:"column:updated_by"`
}

func (fileRow) TableName() string { return "candidates" }

type personRow struct {
	ID                 uuid.UUID `gorm:"column:id;primaryKey"`
	OwnerID            uuid.UUID `gorm:"column:owner_id"`
	CandidateID        uuid.UUID `gorm:"column:candidate_id"`
	Role               string    `gorm:"column:role"`
	FirstName          string    `gorm:"column:first_name"`
	LastName           string    `gorm:"column:last_name"`
	Email              string    `gorm:"column:email"`
	Phone              string    `gorm:"column:phone"`
	MonthlyIncomeCents *int64    `gorm:"column:monthly_income_cents"`
	Version            int       `gorm:"column:version"`
	CreatedAt          time.Time `gorm:"column:created_at"`
	CreatedBy          string    `gorm:"column:created_by"`
	UpdatedAt          time.Time `gorm:"column:updated_at"`
	UpdatedBy          string    `gorm:"column:updated_by"`
}

func (personRow) TableName() string { return "candidate_people" }

type documentRow struct {
	ID            uuid.UUID `gorm:"column:id;primaryKey"`
	OwnerID       uuid.UUID `gorm:"column:owner_id"`
	CandidateID   uuid.UUID `gorm:"column:candidate_id"`
	PersonID      uuid.UUID `gorm:"column:person_id"`
	Category      string    `gorm:"column:category"`
	ObjectKey     string    `gorm:"column:object_key"`
	ObjectVersion string    `gorm:"column:object_version"`
	SHA256        string    `gorm:"column:sha256"`
	SizeBytes     int64     `gorm:"column:size_bytes"`
	ContentType   string    `gorm:"column:content_type"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	CreatedBy     string    `gorm:"column:created_by"`
}

func (documentRow) TableName() string { return "candidate_documents" }

// listingTerms is what a file reads of its listing: its asset, its state and
// its rent and charges.
type listingTerms struct {
	AssetID      uuid.UUID  `gorm:"column:asset_id"`
	State        string     `gorm:"column:state"`
	RentCents    int64      `gorm:"column:rent_cents"`
	ChargesCents int64      `gorm:"column:charges_cents"`
	DepositCents int64      `gorm:"column:deposit_cents"`
	Furnished    bool       `gorm:"column:furnished"`
	AvailableOn  *time.Time `gorm:"column:available_on"`
}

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

// Listing returns the terms of a listing of the scope, and whether there is
// one.
func (Repository) Listing(ctx context.Context, id uuid.UUID) (listingTerms, bool, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return listingTerms{}, false, err
	}
	var rows []listingTerms
	if err := t.Table("listings").Select("asset_id, state, rent_cents, charges_cents, deposit_cents, furnished, available_on").Where("id = ?", id).
		Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return listingTerms{}, false, err
	}
	return rows[0], true, nil
}

// Listings returns the terms of the listings ids, by id.
func (Repository) Listings(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]listingTerms, error) {
	out := map[uuid.UUID]listingTerms{}
	if len(ids) == 0 {
		return out, nil
	}
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID           uuid.UUID `gorm:"column:id"`
		AssetID      uuid.UUID `gorm:"column:asset_id"`
		State        string    `gorm:"column:state"`
		RentCents    int64     `gorm:"column:rent_cents"`
		ChargesCents int64     `gorm:"column:charges_cents"`
	}
	if err := t.Table("listings").Select("id, asset_id, state, rent_cents, charges_cents").Where("id IN ?", ids).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = listingTerms{AssetID: r.AssetID, State: r.State, RentCents: r.RentCents, ChargesCents: r.ChargesCents}
	}
	return out, nil
}

// Files returns an asset's files, the newest first.
func (Repository) Files(ctx context.Context, asset uuid.UUID) ([]fileRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []fileRow
	err = t.Where("asset_id = ?", asset).Order("created_at DESC, id").Find(&rows).Error
	return rows, err
}

// File returns one file of the scope; lock takes it FOR UPDATE.
func (Repository) File(ctx context.Context, id uuid.UUID, lock bool) (fileRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return fileRow{}, err
	}
	q := t.Where("id = ?", id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []fileRow
	if err := q.Limit(1).Find(&rows).Error; err != nil {
		return fileRow{}, err
	}
	if len(rows) == 0 {
		return fileRow{}, invariant.ErrNotFound
	}
	return rows[0], nil
}

// InsertFile records a new file.
func (Repository) InsertFile(ctx context.Context, r fileRow) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Create(&r).Error
}

// UpdateFile writes a file's label, listing, rent and charges when its
// version matches.
func (Repository) UpdateFile(ctx context.Context, r fileRow, version int) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	res := t.Model(&fileRow{}).Where("id = ? AND version = ?", r.ID, version).Updates(map[string]any{
		"label": r.Label, "listing_id": r.ListingID, "rent_cents": r.RentCents, "charges_cents": r.ChargesCents,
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

// Touch bumps a file's version, after a change to its people or documents,
// so a client holding the file sees it changed.
func (Repository) Touch(ctx context.Context, id uuid.UUID, at time.Time, by string) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Exec("UPDATE candidates SET version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?", at, by, id).Error
}

// Erase marks a file erased: its label and rent are cleared, its state set,
// its version bumped. Its people and documents are deleted by the caller
// first.
func (Repository) Erase(ctx context.Context, id uuid.UUID, state string, at time.Time, by string) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Exec(`UPDATE candidates SET label = '', rent_cents = NULL, charges_cents = NULL, state = ?, purged_at = ?,
		version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`, state, at, at, by, id).Error
}

// People returns the people of the files ids, by creation.
func (Repository) People(ctx context.Context, ids []uuid.UUID) ([]personRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []personRow
	err = t.Where("candidate_id IN ?", ids).Order("created_at, id").Find(&rows).Error
	return rows, err
}

// Person returns one person of the scope.
func (Repository) Person(ctx context.Context, id uuid.UUID) (personRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return personRow{}, err
	}
	var rows []personRow
	if err := t.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return personRow{}, err
	}
	if len(rows) == 0 {
		return personRow{}, invariant.ErrNotFound
	}
	return rows[0], nil
}

// CountPeople counts a file's people.
func (Repository) CountPeople(ctx context.Context, candidate uuid.UUID) (int64, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = t.Model(&personRow{}).Where("candidate_id = ?", candidate).Count(&n).Error
	return n, err
}

// InsertPerson records a person of a file.
func (Repository) InsertPerson(ctx context.Context, r personRow) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Create(&r).Error
}

// UpdatePerson writes a person when its version matches.
func (Repository) UpdatePerson(ctx context.Context, r personRow, version int) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	res := t.Model(&personRow{}).Where("id = ? AND version = ?", r.ID, version).Updates(map[string]any{
		"role": r.Role, "first_name": r.FirstName, "last_name": r.LastName, "email": r.Email, "phone": r.Phone,
		"monthly_income_cents": r.MonthlyIncomeCents, "version": version + 1, "updated_at": r.UpdatedAt, "updated_by": r.UpdatedBy,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return invariant.ErrStale
	}
	return nil
}

// DeletePeople deletes the people of a file, or the one person when person
// is set; their documents go first.
func (Repository) DeletePeople(ctx context.Context, candidate uuid.UUID, person *uuid.UUID) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	q := t.Where("candidate_id = ?", candidate)
	if person != nil {
		q = q.Where("id = ?", *person)
	}
	return q.Delete(&personRow{}).Error
}

// Documents returns the documents of the files ids, by creation.
func (Repository) Documents(ctx context.Context, ids []uuid.UUID) ([]documentRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []documentRow
	err = t.Where("candidate_id IN ?", ids).Order("created_at, id").Find(&rows).Error
	return rows, err
}

// Document returns one document of the scope.
func (Repository) Document(ctx context.Context, id uuid.UUID) (documentRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return documentRow{}, err
	}
	var rows []documentRow
	if err := t.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return documentRow{}, err
	}
	if len(rows) == 0 {
		return documentRow{}, invariant.ErrNotFound
	}
	return rows[0], nil
}

// InsertDocument records a filed document.
func (Repository) InsertDocument(ctx context.Context, r documentRow) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Create(&r).Error
}

// DeleteDocuments deletes the rows of the documents ids.
func (Repository) DeleteDocuments(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Where("id IN ?", ids).Delete(&documentRow{}).Error
}

// OpenFiles returns an asset's open files but one, locked for the change.
func (Repository) OpenFiles(ctx context.Context, asset, except uuid.UUID) ([]fileRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []fileRow
	err = t.Where("asset_id = ? AND state = 'open' AND id <> ?", asset, except).Order("created_at, id").
		Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}

// Decide records a file's decision: its state, its date, the lease it was
// chosen into (chosen only) and the date its personal data is purged.
func (Repository) Decide(ctx context.Context, r fileRow) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Model(&fileRow{}).Where("id = ? AND state = 'open'", r.ID).Updates(map[string]any{
		"state": r.State, "decided_on": r.DecidedOn, "lease_id": r.LeaseID, "purge_after": r.PurgeAfter,
		"version": gorm.Expr("version + 1"), "updated_at": r.UpdatedAt, "updated_by": r.UpdatedBy,
	}).Error
}

// ChosenFor returns the files not yet erased that were chosen into a lease.
func (Repository) ChosenFor(ctx context.Context, lease uuid.UUID) ([]fileRow, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var rows []fileRow
	err = t.Where("lease_id = ? AND state = 'chosen' AND purged_at IS NULL", lease).
		Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}

// SetPurgeAfter moves the date a file's personal data is purged.
func (Repository) SetPurgeAfter(ctx context.Context, id uuid.UUID, on time.Time, at time.Time, by string) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Model(&fileRow{}).Where("id = ?", id).Updates(map[string]any{
		"purge_after": on, "version": gorm.Expr("version + 1"), "updated_at": at, "updated_by": by,
	}).Error
}

// Due returns the ids of the files whose purge date has come by today and
// that are not erased yet.
func (Repository) Due(ctx context.Context, today time.Time) ([]uuid.UUID, error) {
	t, err := db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	err = t.Model(&fileRow{}).Where("purge_after <= ? AND purged_at IS NULL", today).Order("purge_after, id").Pluck("id", &ids).Error
	return ids, err
}

// LockDecisions serialises the decisions on an asset's files until the
// transaction ends, taken before any file is locked, so two decisions never
// lock the asset's files in opposite orders.
func (Repository) LockDecisions(ctx context.Context, asset uuid.UUID) error {
	t, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	return t.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "candidate-decision:"+asset.String()).Error
}
