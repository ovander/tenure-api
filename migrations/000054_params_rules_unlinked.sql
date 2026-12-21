-- 000054_params_rules_unlinked — management rules without a legal basis no
-- longer link to the loi 89-462, which they do not apply (acceptance of
-- v0.1.70, ANO-12, #415). Only source_url changes; the source text keeps the
-- rule's reference. Each update names one seeded row (key, date, created_by =
-- 'migration'), as in 000053: a row an administrator added is never touched,
-- and the down migration restores exactly the rows changed.

-- +goose Up
UPDATE legal_params SET source_url = '' WHERE key = 'bank.charges' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'bank.matching' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'bank.reconciliation' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'dashboard.aging' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'overview.cockpit' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'overview.setup' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' AND created_by = 'migration';

-- +goose Down
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE key = 'bank.charges' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE key = 'bank.matching' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE key = 'bank.reconciliation' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE key = 'dashboard.aging' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE key = 'overview.cockpit' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE key = 'overview.setup' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
