-- 000052_params_sources_fr — the five legal parameter sources still written in
-- English are translated (ANO-03, #409): every text shown to the owner is in
-- French. Only the source text changes; the values, dates and links stay. The
-- seed blocks of the earlier migrations keep their English text, and
-- migrations/seed_test.go applies these updates before comparing them with
-- testdata/params.

-- +goose Up
UPDATE legal_params SET source = 'RENT-SPEC-003 (règle produit, sans base légale)' WHERE source = 'RENT-SPEC-003 (product rule, not statutory)';
UPDATE legal_params SET source = 'Loi 2022-1158 art. 12 : plafonnement appliqué aux seuls indices du 3e trimestre 2022 au 1er trimestre 2024' WHERE source = 'Loi 2022-1158 art. 12: cap applied to indices Q3 2022–Q1 2024 only';
UPDATE legal_params SET source = 'Loi 89-462 art. 18 et décret annuel d’encadrement des loyers à la relocation (décret 2017-1198, reconduit chaque année)' WHERE source = 'Loi 89-462 art. 18 and the annual relocation decree (décret 2017-1198, renewed each year)';
UPDATE legal_params SET source = 'Loi 89-462 art. 17 et loi ELAN art. 140 : les valeurs par zone viennent de chaque arrêté préfectoral et sont ajoutées lorsqu’un bien se trouve dans la zone (aucune pour l’instant)' WHERE source = 'Loi 89-462 art. 17 and loi ELAN art. 140; per-zone values come from each prefectoral arrêté and are added when an asset is in that zone (none yet)';
UPDATE legal_params SET source = 'Notice 2044, revenus 2025 (millésime 2026)' WHERE source = 'Notice 2044, income year 2025 (millésime 2026)';

-- +goose Down
UPDATE legal_params SET source = 'RENT-SPEC-003 (product rule, not statutory)' WHERE source = 'RENT-SPEC-003 (règle produit, sans base légale)';
UPDATE legal_params SET source = 'Loi 2022-1158 art. 12: cap applied to indices Q3 2022–Q1 2024 only' WHERE source = 'Loi 2022-1158 art. 12 : plafonnement appliqué aux seuls indices du 3e trimestre 2022 au 1er trimestre 2024';
UPDATE legal_params SET source = 'Loi 89-462 art. 18 and the annual relocation decree (décret 2017-1198, renewed each year)' WHERE source = 'Loi 89-462 art. 18 et décret annuel d’encadrement des loyers à la relocation (décret 2017-1198, reconduit chaque année)';
UPDATE legal_params SET source = 'Loi 89-462 art. 17 and loi ELAN art. 140; per-zone values come from each prefectoral arrêté and are added when an asset is in that zone (none yet)' WHERE source = 'Loi 89-462 art. 17 et loi ELAN art. 140 : les valeurs par zone viennent de chaque arrêté préfectoral et sont ajoutées lorsqu’un bien se trouve dans la zone (aucune pour l’instant)';
UPDATE legal_params SET source = 'Notice 2044, income year 2025 (millésime 2026)' WHERE source = 'Notice 2044, revenus 2025 (millésime 2026)';
