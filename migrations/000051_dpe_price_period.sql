-- 000051_dpe_price_period — a DPE's energy-cost estimate may rest on the
-- prices of several years (« indexés au 1er janvier 2021, 2022 et 2023 »):
-- energy_cost_year stays the last year, energy_cost_year_from is the first,
-- null for a single year (owner decision 2026-12-17, #371).
--
-- Reversible as the earlier ones: the down migration drops the column, and
-- with it the first years stored (Graphify, #372).

-- +goose Up
ALTER TABLE asset_diagnostics
    ADD COLUMN energy_cost_year_from smallint,
    ADD CONSTRAINT asset_diagnostics_price_period CHECK (energy_cost_year_from IS NULL
        OR (energy_cost_year_from > 0 AND energy_cost_year IS NOT NULL AND energy_cost_year_from < energy_cost_year));

-- +goose Down
ALTER TABLE asset_diagnostics
    DROP CONSTRAINT asset_diagnostics_price_period,
    DROP COLUMN energy_cost_year_from;
