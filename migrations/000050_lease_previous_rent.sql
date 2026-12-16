-- 000050_lease_previous_rent — the relocation rule in a zone tendue needs
-- the previous tenant's rent, which Tenure knows only when the previous
-- lease is in it (owner decision 2026-12-01, #364). The owner gives it on
-- the lease (previous_rent_cents), or declares that the dwelling had no
-- tenant in the last 18 months (no_recent_tenant); not both.
--
-- The months of vacancy after which no previous rent applies are a legal
-- parameter, rent_control.previous_rent (seeded below).
--
-- Reversible: the down migration drops both columns and the parameter.

-- +goose Up
-- seed:legal_params:begin
INSERT INTO legal_params (key, effective_from, value, source, source_url) VALUES ('rent_control.previous_rent', '2024-01-01', '{"vacancy_months":18}'::jsonb, 'Loi 89-462 art. 3 et 17, décret 2015-587 (contrat type, rubrique du loyer du dernier locataire) : le bail d’un logement en zone tendue mentionne le dernier loyer du précédent locataire s’il a quitté le logement moins de dix-huit mois avant la signature ; au-delà, la règle de relocation ne s’applique pas (#364, relecture juridique due)', 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/');
-- seed:legal_params:end
ALTER TABLE leases
    ADD COLUMN previous_rent_cents bigint,
    ADD COLUMN no_recent_tenant boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT leases_previous_rent_positive CHECK (previous_rent_cents IS NULL OR previous_rent_cents > 0),
    ADD CONSTRAINT leases_previous_rent_or_vacant CHECK (NOT (no_recent_tenant AND previous_rent_cents IS NOT NULL));

-- +goose Down
DELETE FROM legal_params WHERE key = 'rent_control.previous_rent' AND effective_from = '2024-01-01';
ALTER TABLE leases
    DROP CONSTRAINT leases_previous_rent_or_vacant,
    DROP CONSTRAINT leases_previous_rent_positive,
    DROP COLUMN no_recent_tenant,
    DROP COLUMN previous_rent_cents;
