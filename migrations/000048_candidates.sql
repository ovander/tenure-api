-- 000048_candidates — candidate files (RENT-SPEC-023 slice 2b, Q-145). The
-- owner files each candidate of an asset (with or without a listing): its
-- people, their declared monthly income and their documents. The documents
-- are stored outside the archive's locks, under <owner>/candidates/ in the
-- same bucket, never locked, so they can be deleted on time.
--
-- A file's personal data (its label, people and documents) is erased at the
-- owner's request or, from slice 2c, by candidates.purge; the row stays as a
-- dated trace holding its id, asset, listing, state and dates.

-- +goose Up
-- seed:legal_params:begin
INSERT INTO legal_params (key, effective_from, value, source, source_url) VALUES ('candidate.documents', '2024-01-01', '{"categories":[{"code":"identity","kinds":["Carte nationale d’identité","Passeport","Permis de conduire","Titre de séjour","Carte d’identité de ressortissant de l’Union européenne"],"label":"Pièce d’identité"},{"code":"domicile","kinds":["Trois dernières quittances de loyer ou attestation du précédent bailleur","Attestation d’hébergement","Dernier avis de taxe foncière ou titre de propriété de la résidence principale","Attestation d’élection de domicile"],"label":"Justificatif de domicile"},{"code":"activity","kinds":["Contrat de travail ou attestation de l’employeur","Extrait K ou K bis, ou extrait D1","Carte d’étudiant ou certificat de scolarité","Carte professionnelle ou justificatif d’inscription au répertoire SIRENE"],"label":"Justificatif de situation professionnelle"},{"code":"resources","kinds":["Dernier ou avant-dernier avis d’imposition","Trois derniers bulletins de salaire","Justificatif de pension, de retraite ou d’allocations","Avis d’attribution de bourse","Deux derniers bilans pour un travailleur indépendant","Simulation d’aide au logement"],"label":"Justificatif de ressources"}],"required":{"applicant":["identity","domicile","activity","resources"],"guarantor":["identity","domicile","activity","resources"]}}'::jsonb, 'RENT-SPEC-023, Q-145 (à vérifier sur Légifrance avant la porte de la phase 2) : décret 2015-1437 du 5 novembre 2015 et loi 89-462 art. 22-2 (pièces qu’un bailleur peut demander au candidat et à sa caution : une pièce d’identité, une de domicile, des pièces d’activité professionnelle et de ressources ; toute autre est interdite)', 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000031444228');
INSERT INTO legal_params (key, effective_from, value, source, source_url) VALUES ('candidate.retention_months', '2024-01-01', '3'::jsonb, 'RENT-SPEC-023, Q-145 (à vérifier) : CNIL, référentiel relatif aux traitements de données personnelles mis en œuvre dans le cadre de la gestion locative (2021), durée de conservation des pièces d’un candidat non retenu ; appliquée aussi au candidat retenu après la prise d’effet du bail', 'https://www.cnil.fr/fr/la-gestion-locative');
-- seed:legal_params:end

CREATE TYPE candidate_state AS ENUM ('open', 'rejected', 'chosen', 'deleted');
CREATE TYPE candidate_role AS ENUM ('applicant', 'guarantor');

CREATE TABLE candidates (
    id            uuid PRIMARY KEY,
    owner_id      uuid NOT NULL REFERENCES owners (id),
    asset_id      uuid NOT NULL,
    listing_id    uuid,
    label         text NOT NULL DEFAULT '' CHECK (length(label) <= 120),
    -- The rent and charges the ratio is computed on when the file has no
    -- listing (Q-145); a listing's own are used otherwise.
    rent_cents    bigint CHECK (rent_cents >= 0),
    charges_cents bigint CHECK (charges_cents >= 0),
    state         candidate_state NOT NULL DEFAULT 'open',
    decided_on    date,
    lease_id      uuid,
    purge_after   date,
    purged_at     timestamptz,
    version       integer NOT NULL DEFAULT 1,
    created_at    timestamptz NOT NULL,
    created_by    text NOT NULL,
    updated_at    timestamptz NOT NULL,
    updated_by    text NOT NULL,
    UNIQUE (id, owner_id),
    FOREIGN KEY (asset_id, owner_id) REFERENCES assets (id, owner_id),
    FOREIGN KEY (listing_id, owner_id) REFERENCES listings (id, owner_id),
    FOREIGN KEY (lease_id, owner_id) REFERENCES leases (id, owner_id),
    CHECK ((state = 'deleted') = (purged_at IS NOT NULL) OR state IN ('rejected', 'chosen')),
    CHECK (state <> 'open' OR decided_on IS NULL),
    CHECK (purged_at IS NULL OR label = '')
);
CREATE INDEX candidates_asset ON candidates (asset_id, created_at);
CREATE INDEX candidates_listing ON candidates (listing_id) WHERE listing_id IS NOT NULL;
CREATE INDEX candidates_purge ON candidates (purge_after) WHERE purged_at IS NULL AND purge_after IS NOT NULL;

CREATE TABLE candidate_people (
    id                   uuid PRIMARY KEY,
    owner_id             uuid NOT NULL REFERENCES owners (id),
    candidate_id         uuid NOT NULL,
    role                 candidate_role NOT NULL,
    first_name           text NOT NULL DEFAULT '' CHECK (length(first_name) <= 100),
    last_name            text NOT NULL CHECK (length(last_name) BETWEEN 1 AND 100),
    email                text NOT NULL DEFAULT '' CHECK (length(email) <= 254),
    phone                text NOT NULL DEFAULT '' CHECK (length(phone) <= 30),
    monthly_income_cents bigint CHECK (monthly_income_cents >= 0),
    version              integer NOT NULL DEFAULT 1,
    created_at           timestamptz NOT NULL,
    created_by           text NOT NULL,
    updated_at           timestamptz NOT NULL,
    updated_by           text NOT NULL,
    UNIQUE (id, owner_id),
    UNIQUE (id, candidate_id),
    FOREIGN KEY (candidate_id, owner_id) REFERENCES candidates (id, owner_id)
);
CREATE INDEX candidate_people_candidate ON candidate_people (candidate_id, created_at);

CREATE TABLE candidate_documents (
    id             uuid PRIMARY KEY,
    owner_id       uuid NOT NULL REFERENCES owners (id),
    candidate_id   uuid NOT NULL,
    person_id      uuid NOT NULL,
    category       text NOT NULL CHECK (length(category) BETWEEN 1 AND 40),
    object_key     text NOT NULL UNIQUE,
    object_version text NOT NULL,
    sha256         char(64) NOT NULL,
    size_bytes     bigint NOT NULL CHECK (size_bytes > 0),
    content_type   text NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg')),
    created_at     timestamptz NOT NULL,
    created_by     text NOT NULL,
    FOREIGN KEY (candidate_id, owner_id) REFERENCES candidates (id, owner_id),
    FOREIGN KEY (person_id, candidate_id) REFERENCES candidate_people (id, candidate_id)
);
CREATE INDEX candidate_documents_candidate ON candidate_documents (candidate_id, created_at);
CREATE INDEX candidate_documents_person ON candidate_documents (person_id);

-- A file's asset and creation never change; an erased file never changes
-- again. A document is written once: filed or deleted, never updated.
-- +goose StatementBegin
CREATE FUNCTION candidate_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.owner_id <> OLD.owner_id OR NEW.asset_id <> OLD.asset_id OR NEW.created_at <> OLD.created_at
        OR NEW.created_by <> OLD.created_by THEN
        RAISE EXCEPTION 'candidate: its asset never changes' USING ERRCODE = 'check_violation';
    END IF;
    IF OLD.purged_at IS NOT NULL THEN
        RAISE EXCEPTION 'candidate: an erased file never changes' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER candidates_frozen BEFORE UPDATE ON candidates FOR EACH ROW EXECUTE FUNCTION candidate_frozen();

-- A candidate's data is the owner's only: an accountant reads none of it
-- (RENT-BE-001 §3, Q-145).
ALTER TABLE candidates ENABLE ROW LEVEL SECURITY;
ALTER TABLE candidates FORCE ROW LEVEL SECURITY;
CREATE POLICY api_read ON candidates FOR SELECT TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) <> 'accountant');
CREATE POLICY api_insert ON candidates FOR INSERT TO tenure_api
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY api_update ON candidates FOR UPDATE TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner')
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY jobs_scope ON candidates TO tenure_jobs
    USING (owner_id = app_owner_id()) WITH CHECK (owner_id = app_owner_id());

ALTER TABLE candidate_people ENABLE ROW LEVEL SECURITY;
ALTER TABLE candidate_people FORCE ROW LEVEL SECURITY;
CREATE POLICY api_read ON candidate_people FOR SELECT TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) <> 'accountant');
CREATE POLICY api_insert ON candidate_people FOR INSERT TO tenure_api
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY api_update ON candidate_people FOR UPDATE TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner')
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY api_delete ON candidate_people FOR DELETE TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY jobs_scope ON candidate_people TO tenure_jobs
    USING (owner_id = app_owner_id()) WITH CHECK (owner_id = app_owner_id());

ALTER TABLE candidate_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE candidate_documents FORCE ROW LEVEL SECURITY;
CREATE POLICY api_read ON candidate_documents FOR SELECT TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) <> 'accountant');
CREATE POLICY api_insert ON candidate_documents FOR INSERT TO tenure_api
    WITH CHECK (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY api_delete ON candidate_documents FOR DELETE TO tenure_api
    USING (owner_id = app_owner_id() AND tenure_scope_role(owner_id) = 'owner');
CREATE POLICY jobs_scope ON candidate_documents TO tenure_jobs
    USING (owner_id = app_owner_id()) WITH CHECK (owner_id = app_owner_id());

-- A file is never deleted, only erased (its trace stays); its people and
-- documents are. candidates.purge (slice 2c) erases as the jobs role.
GRANT SELECT, INSERT, UPDATE ON candidates TO tenure_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON candidate_people TO tenure_api;
GRANT SELECT, INSERT, DELETE ON candidate_documents TO tenure_api;
GRANT SELECT, UPDATE ON candidates TO tenure_jobs;
GRANT SELECT, DELETE ON candidate_people TO tenure_jobs;
GRANT SELECT, DELETE ON candidate_documents TO tenure_jobs;

-- +goose Down
DELETE FROM legal_params WHERE key IN ('candidate.documents', 'candidate.retention_months') AND effective_from = '2024-01-01';
DROP TABLE candidate_documents;
DROP TABLE candidate_people;
DROP TABLE candidates;
DROP FUNCTION candidate_frozen();
DROP TYPE candidate_role;
DROP TYPE candidate_state;
