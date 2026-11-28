-- 000043_overview_setup — when a blocked draft lease reaches the month
-- cockpit (RENT-FE-001 §4c, RENT-BE-001 §3, Q-140): a business rule without
-- a legal basis, kept in legal_params with the others.

-- +goose Up
-- seed:legal_params:begin
INSERT INTO legal_params (key, effective_from, value, source, source_url) VALUES ('overview.setup', '2024-01-01', '{"draft_start_days":30}'::jsonb, 'RENT-FE-001 §4c, Q-140 : un bail en brouillon bloqué apparaît au cockpit trente jours avant son début ; règle de gestion, sans base légale, validée par le propriétaire le 2026-11-28', 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/');
-- seed:legal_params:end

-- +goose Down
DELETE FROM legal_params WHERE key = 'overview.setup' AND effective_from = '2024-01-01';
