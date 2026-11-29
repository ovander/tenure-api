-- 000047_listing_issue — a listing issued into a PDF of class listing,
-- numbered AN (RENT-SPEC-023 slice 1, Q-144), and closed by the lease of the
-- asset that is activated next, which starts the PDF's retention clock when
-- it ends, like a lease document (Q-68).
--
-- Reversible except for the enum value listing of document_class:
-- PostgreSQL cannot drop an enum value, so the down migration leaves it.

-- +goose Up
ALTER TYPE document_class ADD VALUE IF NOT EXISTS 'listing';

ALTER TABLE listings
    ADD COLUMN closing_lease_id uuid,
    ADD CONSTRAINT listings_closing_lease FOREIGN KEY (closing_lease_id, owner_id) REFERENCES leases (id, owner_id),
    ADD CONSTRAINT listings_closed_by_lease CHECK ((state = 'closed') = (closing_lease_id IS NOT NULL)),
    ADD COLUMN export_text text NOT NULL DEFAULT '',
    ADD CONSTRAINT listings_issued_document CHECK (state = 'draft' OR (document_id IS NOT NULL AND number <> ''));

-- The text written at issue, which the export gives back, freezes with the
-- rest of an issued listing.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION listing_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.owner_id <> OLD.owner_id OR NEW.asset_id <> OLD.asset_id OR NEW.created_at <> OLD.created_at
        OR NEW.created_by <> OLD.created_by THEN
        RAISE EXCEPTION 'listing: its asset never changes' USING ERRCODE = 'check_violation';
    END IF;
    IF OLD.state = 'closed' OR (OLD.state = 'issued' AND (NEW.state <> 'closed'
        OR (NEW.title, NEW.body, NEW.available_on, NEW.furnished, NEW.rent_cents, NEW.charges_cents, NEW.charges_mode,
            NEW.deposit_cents, NEW.document_id, NEW.number, NEW.issued_at, NEW.export_text)
        IS DISTINCT FROM (OLD.title, OLD.body, OLD.available_on, OLD.furnished, OLD.rent_cents, OLD.charges_cents,
            OLD.charges_mode, OLD.deposit_cents, OLD.document_id, OLD.number, OLD.issued_at, OLD.export_text))) THEN
        RAISE EXCEPTION 'listing: an issued listing no longer changes' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION listing_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.owner_id <> OLD.owner_id OR NEW.asset_id <> OLD.asset_id OR NEW.created_at <> OLD.created_at
        OR NEW.created_by <> OLD.created_by THEN
        RAISE EXCEPTION 'listing: its asset never changes' USING ERRCODE = 'check_violation';
    END IF;
    IF OLD.state = 'closed' OR (OLD.state = 'issued' AND (NEW.state <> 'closed'
        OR (NEW.title, NEW.body, NEW.available_on, NEW.furnished, NEW.rent_cents, NEW.charges_cents, NEW.charges_mode,
            NEW.deposit_cents, NEW.document_id, NEW.number, NEW.issued_at)
        IS DISTINCT FROM (OLD.title, OLD.body, OLD.available_on, OLD.furnished, OLD.rent_cents, OLD.charges_cents,
            OLD.charges_mode, OLD.deposit_cents, OLD.document_id, OLD.number, OLD.issued_at))) THEN
        RAISE EXCEPTION 'listing: an issued listing no longer changes' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
ALTER TABLE listings
    DROP COLUMN export_text,
    DROP CONSTRAINT listings_issued_document,
    DROP CONSTRAINT listings_closed_by_lease,
    DROP CONSTRAINT listings_closing_lease,
    DROP COLUMN closing_lease_id;
