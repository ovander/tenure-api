-- 000049_box_lease_terms — a box let alone is a civil-code lease (owner
-- decision 2026-12-01, #362): its term is free and its IRL revision clause
-- optional. For a box lease only, term_months may be null (no fixed term)
-- and the IRL reference, value and revision month may be null together (no
-- revision). Every other kind keeps them all.
--
-- Reversible while no box lease uses a null: the down migration restores
-- NOT NULL and fails otherwise.

-- +goose Up
ALTER TABLE leases
    ALTER COLUMN term_months DROP NOT NULL,
    ALTER COLUMN irl_ref_quarter DROP NOT NULL,
    ALTER COLUMN irl_ref_value DROP NOT NULL,
    ALTER COLUMN revision_month DROP NOT NULL,
    ADD CONSTRAINT leases_term_box_only CHECK (term_months IS NOT NULL OR kind = 'box'),
    ADD CONSTRAINT leases_revision_clause CHECK (
        (irl_ref_quarter IS NOT NULL AND irl_ref_value IS NOT NULL AND revision_month IS NOT NULL)
        OR (kind = 'box' AND irl_ref_quarter IS NULL AND irl_ref_value IS NULL AND revision_month IS NULL));

-- +goose Down
ALTER TABLE leases
    DROP CONSTRAINT leases_revision_clause,
    DROP CONSTRAINT leases_term_box_only,
    ALTER COLUMN revision_month SET NOT NULL,
    ALTER COLUMN irl_ref_value SET NOT NULL,
    ALTER COLUMN irl_ref_quarter SET NOT NULL,
    ALTER COLUMN term_months SET NOT NULL;
