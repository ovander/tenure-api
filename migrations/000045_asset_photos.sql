-- 000045_asset_photos — an asset's photo gallery (RENT-SPEC-023 slice 1,
-- Q-144): photos of the asset itself, apart from the inventories', through
-- the same pipeline (quarantine, ClamAV, metadata stripped, archived under
-- compliance lock). A photo's caption, order and cover change; its file
-- never does. A photo is removed (removed_at), never deleted: the archived
-- object stays under its retention.

-- +goose Up
CREATE TABLE asset_photos (
    id              uuid PRIMARY KEY,
    owner_id        uuid NOT NULL REFERENCES owners (id),
    asset_id        uuid NOT NULL,
    object_key      text NOT NULL,
    object_version  text NOT NULL DEFAULT '',
    sha256          text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    original_sha256 text NOT NULL CHECK (original_sha256 ~ '^[0-9a-f]{64}$'),
    width           integer NOT NULL CHECK (width > 0),
    height          integer NOT NULL CHECK (height > 0),
    caption         text NOT NULL DEFAULT '' CHECK (length(caption) <= 200),
    position        integer NOT NULL CHECK (position >= 0),
    cover           boolean NOT NULL DEFAULT false,
    removed_at      timestamptz,
    version         integer NOT NULL DEFAULT 1,
    created_at      timestamptz NOT NULL,
    created_by      text NOT NULL,
    updated_at      timestamptz NOT NULL,
    updated_by      text NOT NULL,
    UNIQUE (id, owner_id),
    FOREIGN KEY (asset_id, owner_id) REFERENCES assets (id, owner_id),
    CHECK (NOT (cover AND removed_at IS NOT NULL))
);
CREATE INDEX asset_photos_asset ON asset_photos (asset_id, position);
-- At most one cover per asset.
CREATE UNIQUE INDEX asset_photos_cover ON asset_photos (asset_id) WHERE cover;

-- The file and what it belongs to never change; a removal is final.
-- +goose StatementBegin
CREATE FUNCTION asset_photo_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.owner_id <> OLD.owner_id OR NEW.asset_id <> OLD.asset_id OR NEW.object_key <> OLD.object_key
        OR NEW.object_version <> OLD.object_version OR NEW.sha256 <> OLD.sha256 OR NEW.original_sha256 <> OLD.original_sha256
        OR NEW.width <> OLD.width OR NEW.height <> OLD.height OR NEW.created_at <> OLD.created_at OR NEW.created_by <> OLD.created_by
        OR (OLD.removed_at IS NOT NULL AND NEW.removed_at IS DISTINCT FROM OLD.removed_at) THEN
        RAISE EXCEPTION 'asset photo: its file and its removal never change' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER asset_photos_frozen BEFORE UPDATE ON asset_photos FOR EACH ROW EXECUTE FUNCTION asset_photo_frozen();

ALTER TABLE asset_photos ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_photos FORCE ROW LEVEL SECURITY;
CREATE POLICY api_read ON asset_photos FOR SELECT TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) IS NOT NULL);
CREATE POLICY api_insert ON asset_photos FOR INSERT TO tenure_api
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY api_update ON asset_photos FOR UPDATE TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner')
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY jobs_scope ON asset_photos TO tenure_jobs
    USING (owner_id = app_owner_id()) WITH CHECK (owner_id = app_owner_id());
-- Removed, never deleted.
GRANT SELECT, INSERT, UPDATE ON asset_photos TO tenure_api;
GRANT SELECT ON asset_photos TO tenure_jobs;

-- +goose Down
DROP TABLE asset_photos;
DROP FUNCTION asset_photo_frozen();
