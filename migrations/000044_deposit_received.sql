-- 000044_deposit_received — the deposit's receipt as a dated fact on the
-- deposit guarantee (Q-143): received_on and received_method. The journal
-- books a deposit on its received_on only.
--
-- Existing guarantees keep the reading the journal already had, so no entry
-- moves: received_legacy is written true into every existing row by the DDL
-- (tenure_migrate sees no owner's rows, so no UPDATE could, as in 000011),
-- then its default becomes false so a new guarantee must state its receipt.
-- A legacy deposit counts as received on coalesce(valid_from, start_on) once
-- its lease is past its draft; recording received_on clears the flag.

-- +goose Up
ALTER TABLE guarantees
    ADD COLUMN received_on     date,
    ADD COLUMN received_method payment_method,
    ADD COLUMN received_legacy boolean NOT NULL DEFAULT true,
    ADD CONSTRAINT guarantees_received_deposit CHECK (received_on IS NULL OR kind = 'deposit'),
    ADD CONSTRAINT guarantees_received_method CHECK (received_method IS NULL OR received_on IS NOT NULL),
    ADD CONSTRAINT guarantees_received_once CHECK (received_on IS NULL OR NOT received_legacy);
ALTER TABLE guarantees ALTER COLUMN received_legacy SET DEFAULT false;

-- +goose Down
ALTER TABLE guarantees
    DROP CONSTRAINT guarantees_received_once,
    DROP CONSTRAINT guarantees_received_method,
    DROP CONSTRAINT guarantees_received_deposit,
    DROP COLUMN received_legacy,
    DROP COLUMN received_method,
    DROP COLUMN received_on;
