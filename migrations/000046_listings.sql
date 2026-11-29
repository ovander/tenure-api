-- 000046_listings — an asset's listing (annonce) checked against its
-- mandatory mentions (RENT-SPEC-023 slice 1, Q-144). One draft per asset;
-- once issued it no longer changes, and a new draft replaces it. Its photos
-- are chosen among the asset's gallery and the asset's last exit inventory,
-- referenced, never copied.
--
-- The mentions need facts Tenure did not keep: the DPE's greenhouse-gas
-- class and its estimate of annual energy costs, and the asset's number of
-- main rooms (Q-144). They are optional columns: the listing refuses to be
-- ready while one it needs is missing.

-- +goose Up
-- seed:legal_params:begin
INSERT INTO legal_params (key, effective_from, value, source, source_url) VALUES ('listing', '2024-01-01', '{"excessive_classes":["F","G"],"excessive_wording":"Logement à consommation énergétique excessive","reference_rent":{"zones":{}}}'::jsonb, 'RENT-SPEC-023, Q-144 (à vérifier sur Légifrance) : CCH L126-33 et loi 2021-1104 art. 148 (classes énergie et GES, estimation des coûts annuels d’énergie, mention « logement à consommation énergétique excessive » pour les classes F et G) ; loi 89-462 art. 17 et loi ELAN art. 140 (loyer de référence et loyer de référence majoré par m² en zone encadrée, par zone et catégorie comme rent_control.zone_ceiling, ajoutés quand un bien est dans la zone)', 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000043956924');
-- seed:legal_params:end

ALTER TABLE asset_diagnostics
    ADD COLUMN ges_class char(1) CHECK (ges_class IN ('A', 'B', 'C', 'D', 'E', 'F', 'G')),
    ADD COLUMN energy_cost_low_cents bigint CHECK (energy_cost_low_cents >= 0),
    ADD COLUMN energy_cost_high_cents bigint CHECK (energy_cost_high_cents >= 0),
    ADD COLUMN energy_cost_year smallint CHECK (energy_cost_year BETWEEN 2000 AND 2100),
    ADD CONSTRAINT asset_diagnostics_energy_cost CHECK (
        energy_cost_low_cents IS NULL OR energy_cost_high_cents IS NULL OR energy_cost_low_cents <= energy_cost_high_cents);
ALTER TABLE assets ADD COLUMN main_rooms smallint CHECK (main_rooms > 0);

CREATE TYPE listing_state AS ENUM ('draft', 'issued', 'closed');
CREATE TYPE listing_charges_mode AS ENUM ('provision', 'flat');

CREATE TABLE listings (
    id            uuid PRIMARY KEY,
    owner_id      uuid NOT NULL REFERENCES owners (id),
    asset_id      uuid NOT NULL,
    state         listing_state NOT NULL DEFAULT 'draft',
    title         text NOT NULL DEFAULT '' CHECK (length(title) <= 120),
    body          text NOT NULL DEFAULT '' CHECK (length(body) <= 4000),
    available_on  date,
    furnished     boolean NOT NULL DEFAULT false,
    rent_cents    bigint NOT NULL DEFAULT 0 CHECK (rent_cents >= 0),
    charges_cents bigint NOT NULL DEFAULT 0 CHECK (charges_cents >= 0),
    charges_mode  listing_charges_mode NOT NULL DEFAULT 'provision',
    deposit_cents bigint NOT NULL DEFAULT 0 CHECK (deposit_cents >= 0),
    document_id   uuid,
    number        text NOT NULL DEFAULT '',
    issued_at     timestamptz,
    closed_at     timestamptz,
    version       integer NOT NULL DEFAULT 1,
    created_at    timestamptz NOT NULL,
    created_by    text NOT NULL,
    updated_at    timestamptz NOT NULL,
    updated_by    text NOT NULL,
    UNIQUE (id, owner_id),
    FOREIGN KEY (asset_id, owner_id) REFERENCES assets (id, owner_id),
    FOREIGN KEY (document_id, owner_id) REFERENCES documents (id, owner_id),
    CHECK ((state = 'draft') = (issued_at IS NULL)),
    CHECK ((state = 'closed') = (closed_at IS NOT NULL))
);
CREATE INDEX listings_asset ON listings (asset_id, created_at);
-- One draft per asset.
CREATE UNIQUE INDEX listings_one_draft ON listings (asset_id) WHERE state = 'draft';

CREATE TYPE listing_photo_source AS ENUM ('asset', 'inventory');

CREATE TABLE listing_photos (
    owner_id   uuid NOT NULL REFERENCES owners (id),
    listing_id uuid NOT NULL,
    source     listing_photo_source NOT NULL,
    photo_id   uuid NOT NULL,
    position   integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY (listing_id, position),
    UNIQUE (listing_id, source, photo_id),
    FOREIGN KEY (listing_id, owner_id) REFERENCES listings (id, owner_id)
);

-- An issued listing no longer changes, but for its closing; a closed one
-- never changes. A draft's photos change; an issued listing's never do.
-- +goose StatementBegin
CREATE FUNCTION listing_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE FUNCTION listing_photos_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    st listing_state;
BEGIN
    SELECT state INTO st FROM listings WHERE id = coalesce(NEW.listing_id, OLD.listing_id);
    IF st IS DISTINCT FROM 'draft' THEN
        RAISE EXCEPTION 'listing: an issued listing''s photos no longer change' USING ERRCODE = 'check_violation';
    END IF;
    RETURN coalesce(NEW, OLD);
END
$$;
-- +goose StatementEnd
CREATE TRIGGER listings_frozen BEFORE UPDATE ON listings FOR EACH ROW EXECUTE FUNCTION listing_frozen();
CREATE TRIGGER listing_photos_frozen BEFORE INSERT OR UPDATE OR DELETE ON listing_photos
    FOR EACH ROW EXECUTE FUNCTION listing_photos_frozen();

ALTER TABLE listings ENABLE ROW LEVEL SECURITY;
ALTER TABLE listings FORCE ROW LEVEL SECURITY;
CREATE POLICY api_read ON listings FOR SELECT TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) IS NOT NULL);
CREATE POLICY api_insert ON listings FOR INSERT TO tenure_api
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY api_update ON listings FOR UPDATE TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner')
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY jobs_scope ON listings TO tenure_jobs
    USING (owner_id = app_owner_id()) WITH CHECK (owner_id = app_owner_id());

ALTER TABLE listing_photos ENABLE ROW LEVEL SECURITY;
ALTER TABLE listing_photos FORCE ROW LEVEL SECURITY;
CREATE POLICY api_read ON listing_photos FOR SELECT TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) IS NOT NULL);
CREATE POLICY api_insert ON listing_photos FOR INSERT TO tenure_api
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY api_delete ON listing_photos FOR DELETE TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY jobs_scope ON listing_photos TO tenure_jobs
    USING (owner_id = app_owner_id()) WITH CHECK (owner_id = app_owner_id());

-- A listing is never deleted; a draft's photo choice is replaced.
GRANT SELECT, INSERT, UPDATE ON listings TO tenure_api;
GRANT SELECT, INSERT, DELETE ON listing_photos TO tenure_api;
GRANT SELECT ON listings TO tenure_jobs;
GRANT SELECT ON listing_photos TO tenure_jobs;

-- +goose Down
DELETE FROM legal_params WHERE key = 'listing' AND effective_from = '2024-01-01';
DROP TABLE listing_photos;
DROP TABLE listings;
DROP FUNCTION listing_photos_frozen();
DROP FUNCTION listing_frozen();
DROP TYPE listing_photo_source;
DROP TYPE listing_charges_mode;
DROP TYPE listing_state;
ALTER TABLE assets DROP COLUMN main_rooms;
ALTER TABLE asset_diagnostics
    DROP CONSTRAINT asset_diagnostics_energy_cost,
    DROP COLUMN energy_cost_year,
    DROP COLUMN energy_cost_high_cents,
    DROP COLUMN energy_cost_low_cents,
    DROP COLUMN ges_class;
