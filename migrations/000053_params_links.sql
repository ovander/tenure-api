-- 000053_params_links — legal parameter links that opened an empty page or
-- the wrong text in the acceptance of 2026-12-21 (ANO-06 to ANO-08, #411).
-- Owner decision: a broken link becomes the stable link of the whole text when
-- that one was verified (the CGI, the loi 89-462), otherwise it is removed and
-- the source text keeps the precise reference. Only source_url changes; the
-- seed blocks of the earlier migrations keep the old links, and
-- migrations/seed_test.go replays these updates. Each update names one seeded
-- row (key, date, created_by = 'migration'): a row an administrator added is
-- never touched, and the down migration restores exactly the rows changed.

-- +goose Up
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE key = 'bic.acquisition_costs' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000006303638' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE key = 'bic.components' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000044986768' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE key = 'bic.deficit_years' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000048825835' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE key = 'bic.furniture' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000044986768' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE key = 'bic.micro' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000050840931' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'bic.small_equipment' AND effective_from = '2024-01-01' AND source_url = 'https://bofip.impots.gouv.fr/bofip/2101-PGP.html' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE key = 'candidate.documents' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000031444228' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'candidate.retention_months' AND effective_from = '2024-01-01' AND source_url = 'https://www.cnil.fr/fr/la-gestion-locative' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'ledger.capitalised' AND effective_from = '2024-01-01' AND source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'ledger.capitalised_construction' AND effective_from = '2024-01-01' AND source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'ledger.chart' AND effective_from = '2024-01-01' AND source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'ledger.chart' AND effective_from = '2025-01-01' AND source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'maintenance.chimney' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000047867011' AND created_by = 'migration';
UPDATE legal_params SET source_url = '' WHERE key = 'maintenance.recurring' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000020722484' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE key = 'tax.improvement_deductible' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000041464101' AND created_by = 'migration';

-- +goose Down
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000006303638' WHERE key = 'bic.acquisition_costs' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000044986768' WHERE key = 'bic.components' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000048825835' WHERE key = 'bic.deficit_years' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000044986768' WHERE key = 'bic.furniture' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000050840931' WHERE key = 'bic.micro' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://bofip.impots.gouv.fr/bofip/2101-PGP.html' WHERE key = 'bic.small_equipment' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000031444228' WHERE key = 'candidate.documents' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.cnil.fr/fr/la-gestion-locative' WHERE key = 'candidate.retention_months' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' WHERE key = 'ledger.capitalised' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' WHERE key = 'ledger.capitalised_construction' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' WHERE key = 'ledger.chart' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' WHERE key = 'ledger.chart' AND effective_from = '2025-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000047867011' WHERE key = 'maintenance.chimney' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000020722484' WHERE key = 'maintenance.recurring' AND effective_from = '2024-01-01' AND source_url = '' AND created_by = 'migration';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000041464101' WHERE key = 'tax.improvement_deductible' AND effective_from = '2024-01-01' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' AND created_by = 'migration';
