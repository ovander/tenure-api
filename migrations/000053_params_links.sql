-- 000053_params_links — legal parameter links that opened an empty page or
-- the wrong text in the acceptance of 2026-12-21 (ANO-06 to ANO-08, #411).
-- Owner decision: a broken link becomes the stable link of the whole text when
-- that one was verified (the CGI, the loi 89-462), otherwise it is removed and
-- the source text keeps the precise reference. Only source_url changes; the
-- seed blocks of the earlier migrations keep the old links, and
-- migrations/seed_test.go replays these updates.

-- +goose Up
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000006303638';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000041464101';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000044986768';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000048825835';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/' WHERE source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000050840931';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/' WHERE source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000031444228';
UPDATE legal_params SET source_url = '' WHERE source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000047867011';
UPDATE legal_params SET source_url = '' WHERE source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000020722484';
UPDATE legal_params SET source_url = '' WHERE source_url = 'https://bofip.impots.gouv.fr/bofip/2101-PGP.html';
UPDATE legal_params SET source_url = '' WHERE source_url = 'https://www.cnil.fr/fr/la-gestion-locative';
UPDATE legal_params SET source_url = '' WHERE source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general';

-- +goose Down
-- Several old links map to the same new one: the down migration restores each
-- old link by key, as the fixtures held it before this migration.
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000006303638' WHERE key = 'bic.acquisition_costs' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000044986768' WHERE key = 'bic.components' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000048825835' WHERE key = 'bic.deficit_years' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000044986768' WHERE key = 'bic.furniture' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000050840931' WHERE key = 'bic.micro' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/';
UPDATE legal_params SET source_url = 'https://bofip.impots.gouv.fr/bofip/2101-PGP.html' WHERE key = 'bic.small_equipment' AND source_url = '';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000031444228' WHERE key = 'candidate.documents' AND source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000000509310/';
UPDATE legal_params SET source_url = 'https://www.cnil.fr/fr/la-gestion-locative' WHERE key = 'candidate.retention_months' AND source_url = '';
UPDATE legal_params SET source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' WHERE key = 'ledger.capitalised' AND source_url = '';
UPDATE legal_params SET source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' WHERE key = 'ledger.capitalised_construction' AND source_url = '';
UPDATE legal_params SET source_url = 'https://www.anc.gouv.fr/normes-francaises/plan-comptable-general' WHERE key = 'ledger.chart' AND source_url = '';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/jorf/id/JORFTEXT000047867011' WHERE key = 'maintenance.chimney' AND source_url = '';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/loda/id/JORFTEXT000020722484' WHERE key = 'maintenance.recurring' AND source_url = '';
UPDATE legal_params SET source_url = 'https://www.legifrance.gouv.fr/codes/article_lc/LEGIARTI000041464101' WHERE key = 'tax.improvement_deductible' AND source_url = 'https://www.legifrance.gouv.fr/codes/texte_lc/LEGITEXT000006069577/';
