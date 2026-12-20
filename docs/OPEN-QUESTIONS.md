# Open questions

Spec gaps and ambiguities found while implementing phase 1. Each entry gives the provisional
reading in force until the owner answers. That reading is the most conservative one: fail closed,
and never overstate a tenant's debt or an owner's deduction. When an answer arrives, update the
spec in the same PR and mark the entry **Answered**, with the date.

Status: **Open** (provisional reading applies), **Needs answer** (blocks the slice named),
**Answered**.

## Triage for the 1.0 gate (2026-11-29)

The 120 entries still Open (or Needs answer) on 2026-11-29, sorted for the phase 1 gate
(`docs/gates/phase-1.md`). Their provisional readings are built and tested; a status changes only
when the owner answers. One stale entry, Q-01, is marked Answered: the owner confirmed it on
2026-11-01.

**A. For the owner before 1.0: phase 1 rules that move an amount or a legal duty (18).** Read
each provisional reading below and answer « oui » or the change. The others can stay as they are.

| Entry | What to confirm |
| --- | --- |
| Q-11 | A month's rent is prorated over the actual days of the calendar month, the start and end days both counted, rent and provision each rounded to the cent |
| Q-13, Q-52 | An IRL revision never creates arrears for past months; when it is due, from which period it applies |
| Q-15 | Charges are allocated by days of occupation; the vacancy keeps the rounding remainder as non-recoverable |
| Q-16 | A late regularisation is spread automatically in 12 instalments (the spec), where the law gives them on the tenant's request |
| Q-26 | A box let alone has no legal deposit cap; a warning shows above 2 months |
| Q-33, Q-34 | The rent-control ceiling: keyed by the asset's zone and category; a rent already above it is not raised by a revision |
| Q-37 | A co-owner does not read the audit trail (RENT-BE-001), though RENT-FE-001 lets them |
| Q-45 | Tenants receive their documents as PDF attachments, never as a link, until the tenant portal |
| Q-54 | The 10-year retention: its legal source (`source_url`) is still to be given |
| Q-65 | A payment is split between rent and provision in proportion to the rent call's lines for the 2044 |
| Q-73 | Required diagnostics: every kind for a dwelling unless declared not required, the ERP for a box; validity periods; legal review still due |
| Q-10, Q-89 | Deficits: carried forward oldest first, expired ones dropped; micro-foncier keeps the prior deficits unused |
| Q-87 | A co-owned asset's figures: each owner's summary on their own share, no summary across scopes |
| Q-88 | The tax summary counts payments by date received and charges by date paid; a year issued is final |
| Q-136 | Two 2026 tax measures not modelled (the doubled deficit cap for energy renovation, the statut du bailleur privé): the owner adds them on the form |

**B. Phase 1, built and tested, no decision needed (71).** Technical choices (migrations,
logging, roles, numbering, archive, deploy, backups) and readings applied since their slice:
Q-04, Q-06, Q-14, Q-17, Q-18, Q-19, Q-20, Q-21, Q-22, Q-23, Q-24, Q-25, Q-30, Q-35, Q-36, Q-39,
Q-40, Q-41, Q-42, Q-43, Q-44, Q-46, Q-47, Q-48, Q-49, Q-50, Q-51, Q-53, Q-55, Q-56, Q-57, Q-58,
Q-59, Q-60, Q-61, Q-62, Q-63, Q-64, Q-66, Q-67, Q-68, Q-69, Q-70, Q-71, Q-72, Q-74, Q-75, Q-76,
Q-77, Q-78, Q-79, Q-80, Q-81, Q-82, Q-83, Q-84, Q-86, Q-90, Q-91, Q-92, Q-93, Q-94, Q-95, Q-96,
Q-97, Q-98, Q-100, Q-103, Q-104, Q-105, Q-106. The owner may reopen any of them. Q-20's real
golden cases are added at the gate, anonymised.

**C. Later phases (29).** Inventories, lease end, recovery, bank, loans, dashboard, maintenance,
LMNP and SCI: Q-107 to Q-135. They wait for their own phase's gate.

**D. Not blocking.** Q-38 (RustFS in development and tests while no MinIO image can be pulled)
concerns only the dev stack; production uses Scaleway's S3 (OD-04).

## Identity and security

**Q-01 Socrate dev values — Answered 2026-11-01 (renamed by Q-99, 2026-11-03).** The issuer URL, API audience, role claim and step-up
value were not supplied. Provisional: `TENURE_SOCRATE_ISSUER`, `TENURE_SOCRATE_JWKS_URL`,
`TENURE_SOCRATE_AUDIENCE` and `TENURE_SOCRATE_ADMIN_ROLE` are required and have no default, so
`tenure serve` refuses to start without them. `.env.example` holds obvious placeholders. The
admin role is read from backendkit's `role` claim (`ctxutil.GetUserRole`).
2026-11-01: the owner confirmed the reading. The four settings stay required, with no default.
Slice 2: `tenure serve` refuses to start without them; `.env.example` holds placeholders and the integration suite signs its own tokens with a local JWKS.
2026-11-03: renamed to Socrate's own names (Q-99); the audience now defaults to the client id.

**Q-02 Step-up freshness — Answered 2026-11-01.** The owner adopted the reading. A `step_up`
route requires `auth_time` at most 5 minutes old and `mfa` in `amr`; a missing `auth_time` is
refused. backendkit v1.27.0 already exposes both claims (`ctxutil.GetAuthTime`,
`ctxutil.GetAMR`), so no backendkit issue is needed. Only `internal/auth` reads them, through an
exported accessor; nothing else parses the JWT. The window is `TENURE_STEP_UP_MAX_AGE`, at most
5m. Spec: RENT-BE-001 §4, §8b.

**Q-03 Database role names — Answered 2026-11-01.** `tenure_api`, `tenure_migrate` and
`tenure_jobs`. Spec: RENT-BE-001 §8b corrected.

**Q-04 Subject format — Open (slice 2).** backendkit documents Socrate's `sub` as a numeric
string, not a UUID. Provisional: `owners.socrate_sub` is `text`, unique, and is read with
`ctxutil.GetUserSub`, never `GetUserID`.

**Q-05 Grants in RLS — Answered 2026-11-01.** `owner_grants (id, owner_id, grantee_sub,
role, granted_at, revoked_at)` is created in migration 000001 and is part of the data model.
Only rows with `revoked_at` null grant access. Every change is audited. The policy is
`owner_id = app.owner_id AND tenure_scope_allowed(owner_id)`, where the function checks either
`owners.socrate_sub = app.actor_sub` or a live grant. Write policies require the owner, so
co-owners and accountants are read-only in the database too. The grant endpoints come in
slice 8: `GET/POST /grants` and `DELETE /grants/{id}` (which sets `revoked_at`), all `step_up`.
Spec: RENT-BE-001 §2.

**Q-06 `PUT /me` — Open (slice 2).** RENT-FE-001 §7 persists the language with `PUT /me`, but
BE-001 §3 lists only `GET /me`. Provisional: add `PUT /me` (language only) in slice 2, and amend
§3.

## Calculation engine (slice 1)

**Q-07 2044 line numbers — Answered 2026-11-01.** Use the real form 2044 map:
- income: 211 gross rents, 212 owner expenses charged to the tenant, 213 subsidies and
  insurance indemnities;
- expenses: 221 administration and management, 222 flat amount per property, 223 insurance,
  224 repairs, maintenance and improvement, 225 recoverable charges not recovered at lease
  close, 227 taxe foncière excluding TEOM, 229 copropriété provisions paid in N, 230
  regularisation of N−1 provisions, 250 loan interest and insurance.

The map is the parameter `form_2044_line_map`, keyed by millésime (the form's year, i.e. income
year + 1). `tax.Lines` returns an error when the target millésime has no map, and `tax.annual`
runs the same pre-check before drafting (slice 7). Fixtures and golden files follow the map.
Spec: RENT-SPEC-004, RENT-BE-001 §5 and §7.

**Q-08 Recoverable charges on line 211 — Answered 2026-11-01.** Excluded. Provisional
charges received are not income, and recoverable expenses are not deducted. The only exception
is line 225, at lease close. `tax.Lines` takes rent income only from payment amounts matched to
rent lines. Spec: RENT-SPEC-004.

**Q-09 Missing legal parameters — Answered 2026-11-01.** Approved, effective 2025-01-01:
`micro_foncier_allowance_pct` 30, `forfait_222_cents` 2000, `deficit_global_cap_cents` 1070000,
`deficit_carryforward_years` 10. They are in the params fixtures and will be in the 000001 seed.
Spec: RENT-BE-001 §7.

**Q-10 Deficit carry-forward — Open (slice 1).** The spec only says "deficit carry-forward".
Provisional: `tax.Lines` takes prior-year deficits as input. It applies them, oldest first,
against a positive net and drops any that have expired after `deficit_carry_forward_years`. It
reports a current-year deficit in two parts: the share that can be set against global income
(up to the cap, loan interest excluded) and the share carried forward. The output is advisory;
the owner declares.

**Q-11 Proration basis — Open (slice 1).** "Prorated by days" does not say how many days a month
has. Provisional: the actual number of days in the calendar month. Occupied days count both the
start date and the end date. Rent and provision are prorated separately, each rounded half-up to
the cent.

**Q-12 IRL cap source — Answered 2026-11-01.** Two dated parameters in `legal_params`:
`irl_cap` (national, applies to every lease) and `rent_control.zone_rules`, which applies only
when `assets.controlled_zone` is set. That boolean column is added to `assets` in migration
000001. Spec: RENT-SPEC-003, RENT-BE-001 §2 and §7. `rent_control.zone_rules` was replaced by two rules on 2026-11-01 (Q-28).

**Q-13 IRL retroactivity — Open (slice 1).** RENT-SPEC-003 says "A revision older than 12 months
is not applied retroactively." Provisional: a revision never creates arrears for past months. It
takes effect from the first period the run applies it to. If the anniversary date is more than
12 months before that period, the revision for that anniversary is forfeited. "Current IRL" means
the latest published index of the lease's reference quarter. The lease carries the revised rent
from the day the notice is issued, so a rent call of an earlier period cancelled and reissued
afterwards is reissued at the rent its period was billed at, the revision's old rent (#258,
found by the e2e once the IRL was cached at start).

**Q-14 Index and share scales — Open (slice 1).** Provisional: IRL values are stored as integer
hundredths (e.g. 145,47 → 14547). Ownership shares are integer basis points in Go
(10000 = 100 %) and `numeric(5,2)` in SQL. Co-ownership splits use the largest remainder, so the
parts always add up to the total.

**Q-15 Allocation rounding and vacancy — Open (slice 1).** Provisional: an exercise is a date
range (it may differ from the calendar year). A lease's share is
`recoverable × lease days ÷ exercise days`. When the exercise has days with no lease, each share
is rounded down, and the vacancy keeps the remainder as non-recovered, so a tenant is never
charged a rounding cent. When there is no vacancy, the total is split by largest remainder, so
the shares add up exactly. A box on a dwelling lease shares that lease. The proposed provision is
the asset's recoverable total ÷ 12, rounded up to the euro, for every lease still running after
the exercise.

**Q-16 Late regularisation spread — Open (slice 1).** The law gives the 12 monthly instalments on
the tenant's request; RENT-SPEC-007 makes them automatic. Provisional: follow the spec. The flag
is set when the issue date is more than `regularisation_spread_after_months` after the exercise
end, the months counted to the same day or the month's last day (an exercise ending on
29 February is late from 28 February). A positive balance is split into
`regularisation_spread_instalments` (12) equal instalments, rounded down to the cent, with the
remainder on the last one. Credits are never spread.

**Q-17 Credit larger than a fee — Open (slice 1).** Provisional: `ComputeFee` caps a credit line
at the month's fee, so a fee never goes negative, and returns the remainder to carry to the
next period.

**Q-18 Rounding of negatives — Open (slice 1).** Provisional: half away from zero, so a credit of
x,xx5 rounds the same way, in absolute value, as a debit.

**Q-19 Shared helpers — Open (slice 1).** RENT-BE-001 §1 has no package for money and periods.
Provisional: add the leaf packages `internal/money` (cents, rounding) and `internal/period`
(`YYYY-MM`, days), with no dependencies, and amend §1.
Slice 1 also adds the leaf `internal/invariant` (`Error{Type, Detail}`, RENT-BE-001 §8's `ErrInvariant`), so that every module returns the same typed rule error.

**Q-20 "Two real assets" — Open (slice 1).** The roadmap asks for golden tests on two real
assets, but no real data is in the repository (and none may be committed). Provisional: synthetic
golden cases shaped like the real assets. Cases with real figures, anonymised, are added at the
phase 1 gate.

## Platform

**Q-21 Migration tool — Open (slice 2).** The spec fixes the file naming (`000001_init.sql`) and
reversibility, but not the tool. Provisional: pressly/goose v3 with `-- +goose Up` and
`-- +goose Down` sections in one file, embedded in the binary. A migration that cannot be
reversed says so in its Down section and fails it on purpose.
Slice 2: goose v3 `Provider` over the embedded `migrations` package; `tenure migrate up|down|status`; CI runs up, down, up.

**Q-22 Activation blockers before slice 5 — Open (slice 2).** Activation needs the signed contract
and the entry inventory (RENT-SPEC-008), which only exist from slice 5. Provisional: slice 2
builds the state machine with a blocker interface and implements the blockers that need no
documents. Slice 5 adds the document blockers. No release reaches real data before the phase 1
gate.
Slice 2: activation checks one current lease per asset (assets locked `FOR UPDATE`) and every lease rule; closing requires every deposit settled.
Slice 5: activation also requires every contract-generation blocker cleared as of the activation date, a
contract generated from the current lease version and guarantees (Q-69), its signed copy uploaded,
and the entry inventory recorded (Q-70).

**Q-23 Diagnostics — Open (slice 5).** Generation is blocked by "a diagnostic past its validity,
no DPE", but the data model only has `assets.dpe_class`. Provisional: an `asset_diagnostics`
table (kind, done_on, valid_until, document_id), with validity periods in `legal_params`.
Slice 5: implemented, with the required set and the rules of Q-73.

**Q-24 Delivery status — Open (slice 3).** "Delivery status stored per document" has no table.
Provisional: a `document_deliveries` table (document_id, recipient, channel, status, at), under
RLS.

**Q-25 Logging library — Open (slice 2).** RENT-BE-001 §8 asks for slog; backendkit takes a
`*logrus.Entry`. Provisional: slog JSON for the service; the logrus entry passed to backendkit
uses a JSON formatter with the same field names.

**Q-26 Box-only lease deposit — Open (slice 5).** A box let on its own is not governed by the loi
de 1989, so `deposit_max_months` does not apply to it. Provisional: there is no legal cap. A
warning is shown above 2 months of rent.
Slice 5: the 2 months are `deposit_warning_months.box` in `legal_params` (a product rule, marked so
in its source); `GET /leases/{id}/blockers` lists the warning, which never blocks.

## Raised by the 2026-11-01 decisions

**Q-27 What counts as a property for line 222 — Answered 2026-11-01.** One flat amount per
*local* that earned rent under its own lease: count = the number of leases of unfurnished assets
that produced rent in the income year. A box let with the apartment is one local with it; a box
on its own lease is another. Furnished assets (BIC) never count. `tax.Lines` puts each amount on
the lease's principal asset. Spec: RENT-SPEC-004.

**Q-28 Rent control — Answered 2026-11-01.** Three distinct rules, all dated in `legal_params`;
they replace `rent_control.zone_rules`:
1. `irl_cap` caps the IRL variation itself when a cap is in force (the 2022–2024 bouclier, 3.5 %),
   in the revision formula, for every asset (`billing.Revise`).
2. `rent_control.zone_ceiling`: for assets with `controlled_zone` set, the rent may not exceed
   the loyer de référence majoré × surface for the asset's zone and category. It is applied in
   `billing.Revise` as a cap, and checked by `lease.Validate` at lease creation and renewal.
3. `rent_control.relocation_rule`: for a new lease in a zone tendue (Q-102), the rent may not exceed
   the previous lease's rent revised by IRL, unless an exemption (`works`, `under_valued`) is
   recorded on the lease (`lease.Validate`).

The fixtures carry an empty ceiling table, filled from the prefectoral arrêté when an asset is in
a zone, and the relocation rule in force. The golden case uses a synthetic table: one controlled
asset where the ceiling bites, one asset outside any zone. Spec: RENT-SPEC-003, RENT-BE-001 §2
and §7. Q-33 and Q-34 follow from this.

**Q-29 Copropriété provisions on line 229 — Answered 2026-11-01.** Confirmed: line 229 takes only
the non-recoverable share of the syndic provisions paid in year N. Line 230 carries the
regularisation of year N−1's non-recoverable share, **signed** (category
`copro_regularisation_prior`): positive reduces the expenses, negative adds to them. A negative
amount on any other line is refused. Spec: RENT-SPEC-004.

**Q-30 `tax.Lines` inputs — Open (slice 1).** The signature `Lines(payments, charges, shares,
year, params)` does not carry the prior-year deficits, nor the furnished flag and the
dwelling/box kind that line 222 needs. Provisional: `shares` is a list of assets, each with its
owners' shares, `Furnished` and `Kind`, and a final argument takes the prior deficits per owner.

**Q-31 Which year a millésime names — Answered 2026-11-01.** Millésime = income year + 1. The 2044
map and every tax parameter are keyed by income year (`tax_year`, read on 31 December of that
year with `params.TaxYearEnd`); the millésime is stored as a label only. The fixture holds the
income-year 2025 map, labelled millésime 2026. Spec: RENT-SPEC-004 header ("income year 2025,
form millésime 2026"), RENT-BE-001 §5 and §7.

**Q-32 Rent of a lease over several assets — Answered 2026-11-01.** A lease whose assets have
different ownership shares is invalid: `lease.Validate` returns
`lease/consistent-ownership-shares` (422 at save, slice 2), so the case never reaches tax. Rent
goes to the lease's dwelling (`lease.PrincipalAsset`). An optional per-asset rent breakdown
(`leases.rent_breakdown` jsonb) is kept for phase 3 reporting; it must add up to the rent, and
tax ignores it. Spec: RENT-SPEC-004, RENT-BE-001 §2.

**Q-33 Zone ceiling inputs — Open (slice 1).** Q-28 keys the ceiling "by zone and category", but
the data model has no zone or category on the asset, and stores the surface as `surface_m2`.
Provisional:
- `assets.rent_control_zone` and `assets.rent_control_category` (text) key the
  `rent_control.zone_ceiling` table, which holds cents per m² per month.
- The surface is read in hundredths of a m².
- The ceiling of each controlled dwelling is rounded down to the cent. Boxes are never under the
  ceiling.
- The rent compared with the ceiling is the breakdown share of the controlled dwellings when the
  lease has a breakdown, and otherwise the whole rent (the stricter reading).
- A controlled asset with no zone, no category, no surface or no table value is refused
  (`lease/zone-ceiling-unknown`), never let through.

**Q-34 Rent already above the ceiling at revision — Open (slice 1).** Q-28 says the revised rent
may not exceed the ceiling, but not what happens when the current rent is already above it.
Provisional: the revision does not raise the rent (`above_ceiling` is set so the owner is told),
a falling index still lowers it, and the rent is never cut down to the ceiling automatically,
because that is a separate procedure.

## Raised by slice 2

**Q-35 Creating the owner profile — Open (slice 2).** Nothing in the spec says how an owners row
is created. Provisional: `PUT /me` without `If-Match` creates the caller's profile, linked to
their Socrate subject. It holds no credential and is not an account, so RENT-SPEC-006 still
holds. It is audited as `owner.create` and starts the owner's audit chain. With `If-Match`, the
same route updates the profile. A grantee who has no profile of their own gets no default scope.

**Q-36 Platform audit chain — Open (slice 2).** Admin parameter changes (`PUT /params/{key}`)
belong to no owner. Provisional: `audit_events.owner_id` is nullable, and NULL is a separate
platform chain, hashed, locked and verified like the owner chains. Events are appended with a
plain `INSERT`, because `RETURNING` would require read access to the chain.

**Q-37 Who reads the audit trail — Open (slice 2).** RENT-BE-001 §3 says the owner and the
accountant; RENT-FE-001 §5 also lets the co-owner read the audit tabs. Provisional: follow the
backend spec. A co-owner gets 403, enforced both in the API and in row-level security.

**Q-38 Object store in development and tests — Needs answer (OD-04).** OD-04 puts MinIO in
docker-compose, but no MinIO image can be pulled (`minio/minio` is not on Docker Hub, and
neither quay.io nor bitnami has one). Provisional: RustFS 1.0.3, an S3-compatible store whose
versioning, compliance object lock and presigned URLs were checked with minio-go. The code
speaks plain S3 through minio-go (BE-OD-03), so production on Scaleway is unchanged. RustFS
backs the `archive` service of docker-compose and the integration suite. OD-04 is a decided
item, so the owner should confirm this substitute or name another.

**Q-39 Parameter changes with a past date — Open (slice 2).** RENT-SPEC-021 makes a parameter
change a reviewed entry, but does not say whether it may be backdated. Provisional: `PUT
/params/{key}` appends an entry effective today or later (Europe/Paris), and only for a key that
already exists. Backdating would change past results; it is done through a reviewed migration
instead.

**Q-40 Versions on every mutable resource — Open (slice 2).** RENT-BE-001 §3 requires ETag and
`If-Match` on every PUT, but §2 gives only `leases` a `version` column. Provisional: owners,
assets, tenants and guarantees carry `version` too, and the ETag is `W/"<version>"`. A missing
`If-Match` is 428; a stale one is 412.

**Q-41 Database roles beyond the three — Open (slice 2).** The policies of `owners` and
`owner_grants` would recurse into each other. Provisional: a fourth role, `tenure_rls` (NOLOGIN,
BYPASSRLS), owns only the SECURITY DEFINER functions `tenure_scope_role()` and
`audit_last_hash()`. Only `tenure_migrate` is a member of it, so that migrations can assign
those functions to it. The three login roles are unchanged.

**Q-42 Editing a lease after draft — Open (slice 2).** Provisional: `PUT /leases/{id}` changes
only a draft (`lease/not-editable` otherwise). After activation, terms change through
transitions, revisions (slice 3) and amendments (slice 5).

**Q-43 Row-level security on link tables — Open (slice 2).** Provisional: `lease_assets`,
`lease_tenants` and `guarantees` carry `owner_id`, with composite foreign keys to their parent's
`(id, owner_id)`, so nothing can link rows of two owners. `asset_shares.owner_id` is the co-owner
holding the share (RENT-BE-001 §2), so that table's policy follows the asset instead.

**Q-44 Step-up on the audit export — Open (slice 2).** RENT-BE-001 §8b puts "exports" under
`step_up`. Provisional: `GET /audit/events.csv` is step-up, and the export itself is recorded as
an `audit.export` event. `GET /openapi.json` requires a token like every route except the health
checks.

## Raised by slice 3

**Q-45 Download link in e-mails — Open (slice 3).** RENT-BE-001 §6 sends "a signed download link
valid 30 days"; §8b limits signed URLs to 10 minutes, bound to the caller. In phase 1 a tenant
has no Socrate login, so a 30-day link would be an unauthenticated way into the archive.
Provisional: the e-mail carries the PDF as an attachment and no link. Links for tenants come
with the portal (phase 4).

**Q-46 Hash in the footer — Open (slice 3).** "A visible document number and hash footer", but a
PDF cannot contain its own hash. Provisional: the footer prints the number and the first 16
hex digits of the SHA-256 of the input snapshot. `documents.sha256` is the hash of the PDF
itself, verified after upload.

**Q-47 An object written before the commit — Open (slice 3).** The PDF is written under
compliance lock before the metadata commits. If the commit then fails, the object stays in the
bucket, locked and unreferenced, and its number is given back. Provisional: the next document
reuses the number and is written as a new version of the same key; `documents.object_version`
records which version is the document. `archive.verify` (slice 8) reports unreferenced
versions.

**Q-48 Document numbers — Open (slice 3).** `<prefix>-<asset>-<YYYY>-<seq>` does not say what
`<asset>` is. Provisional: the first eight hex digits of the lease's principal asset id, in
upper case. YYYY is the year of issue (Europe/Paris), and the sequence has four digits.

**Q-49 Numbering a cancellation — Open (slice 3).** RENT-BE-001 §6 has no prefix for a cancelling
document. Provisional: it takes the next number in the class of the document it cancels (AL),
is archived in that class, and is rendered from the `cancellation` template.

**Q-50 Binding a download link to the caller — Open (slice 3).** An S3 presigned URL cannot check
who uses it: it is a bearer link, and whoever holds it can download the document until it
expires. "Bound to the caller" means no more than the following (wording corrected after the
code audit of 2026-11-26):
- a link is issued only to a caller who may read the document;
- its signature covers `x-tenure-sub` and `x-tenure-document`, so changing either makes the
  store answer 403, and the store's access logs name the subject it was issued to; nothing
  checks them when the link is used;
- it lasts 10 minutes and is recorded as `document.download`;
- an accountant gets links for financial classes only.

A link checked on use would need tenure to stream the object itself, behind the session.
Needs answer before the phase 4 tenant portal, where links leave the owner's browser.

**Q-51 One bucket or one per owner — Open (slice 3).** RENT-SPEC-005 says "bucket per owner";
RENT-BE-001 §6 keys objects `<owner_id>/…` in one bucket. Provisional: follow the backend spec,
with one bucket and an owner prefix.

**Q-52 When a revision is due — Open (slice 3).** The rules, as implemented in
`billing.DueRevision`:
- **Index:** the reference quarter one year later.
- **Anniversary:** in the revision month, on the lease's start day, at least 12 months after
  the start.
- **Effective from:** the first billing period starting on or after the anniversary, the
  index's publication and today.

`billing.monthly` applies a due revision before computing the fee; `irl.fetch` applies those
that become due when INSEE publishes; `POST /leases/{id}/revision` applies one on demand. A
revision more than 12 months late is forfeited (Q-13).

**Q-53 Correcting an IRL value — Open (slice 3).** Provisional: the IRL cache is insert-only.
`irl.fetch` adds only new quarters, and `PUT /params/irl/{quarter}` (admin, step-up) records a
missing quarter by hand. A wrong recorded value is corrected by a reviewed migration.

**Q-54 Retention period — Open (slice 3).** RENT-SPEC-005's 10 years is a legal constant.
Provisional: `archive_retention_years` = 10 in `legal_params`, effective 2025-01-01. Its
`source_url` is still to be filled.

**Q-55 IRL publication date — Open (slice 3).** INSEE's SDMX series gives no publication date,
and revisions must not apply before the index was known. Provisional: a fetched value is
recorded as published on the 15th of the month after its quarter, INSEE's usual calendar, and
never after the day it was fetched.

**Q-56 Cancel and reissue — Open (slice 3).** Provisional: `POST /billing/documents/{id}/cancel`
cancels a live rent call and, when the lease is still billed for that period, reissues it as
the next generation in the same transaction (RENT-FE-001 flow 5). Revision notices are not
cancelled; a wrong revision is corrected by an amendment (slice 5).

**Q-57 Audit events of jobs and runs — Open (slice 3).** RENT-SPEC-022 audits "job runs".
Provisional: every owner unit of a non-dry run records `job.<name>` in that owner's chain, and
the platform unit in the platform chain. Routes that issue documents and e-mails emit one or
more events; they are marked `+` in `testdata/audited_routes.txt`.

**Q-58 Failed e-mails — Open (slice 3).** Provisional: a failed send is recorded on its delivery
(`failed`, with the error) and audited. It neither fails the run nor rolls back the document.
Automatic retry is not built yet.

**Q-59 Atomicity of a monthly run — Open (slice 3).** RENT-BE-001 §5 makes failures per owner.
Provisional: one owner's month is one transaction, so a lease that fails rolls back that
owner's documents of the run (their numbers are given back; written objects follow Q-47). The
run ends `partial`, and the other owners are unaffected.

## Raised by slice 4

**Q-60 Matching rules — Open (slice 4).** RENT-BE-001 §3 leaves the matching rules to the
service. Provisional:
- a payment applies only to a live rent call of its own lease;
- each match is at most what remains due on that rent call, and all matches together at most
  the payment;
- `auto` (or `auto_match` at entry) applies the unapplied part to the oldest unpaid rent calls
  first;
- an overpayment stays unapplied on the payment, as a credit, and is never matched forward on
  its own.

Matching on one lease is serialised by a transaction lock.

**Q-61 Partial receipts — Open (slice 4).** "A partial payment produces a reçu partiel": the spec
does not say when or how many. Provisional:
- `billing.receipts` issues, per rent call and per run, one partial receipt (kind
  `partial_receipt`, numbered QL) for the matches no receipt covers yet;
- the quittance (kind `receipt`) is issued once matched payments reach the rent call's total;
  it lists every payment of the period and states rent and charges separately;
- a rent call never gets a quittance before it is fully paid.

**Q-62 Reminders — Open (slice 4).** Provisional:
- one reminder per rent call (`billing_reminders`), sent by `billing.reminders` once the due
  day plus `receipt_due_days_before_reminder` has passed and something is still due;
- a day the job did not run is caught up the next day;
- the e-mail carries no attachment, and the reminder is recorded after sending, with its audit
  event;
- no penalty (RENT-SPEC-003).

**Q-63 Cancelling a paid rent call — Open (slice 4).** Provisional: a rent call that has a
quittance cannot be cancelled (`billing/receipt-issued`). Otherwise, a cancel and reissue moves
its matches to the reissued rent call, up to the new total; the remainder becomes unapplied on
the payments again.

**Q-64 Editing a payment — Open (slice 4).** Provisional:
- a payment's amount and date are frozen once a receipt covers it, while method and reference
  stay editable;
- a payment never changes lease;
- the amount cannot drop below what is already applied;
- a payment date in the future is refused.

**Q-65 Splitting a payment between rent and charges for tax — Open (slice 7).** Matches are per
rent call, but `tax.Lines` counts only the rent lines (Q-08). Provisional, to be confirmed
before slice 7: a matched amount is split between the rent call's lines in proportion to their
amounts. This neither overstates nor understates line 211.
Slice 7: implemented as `tax.SplitMatch`. The rent part is the matched amount × rent ÷ the rent call's
total, rounded half-up and never above the rent line, and the provision part likewise. The rest
goes to regularisation, so a credit line never reduces the rent received.

**Q-66 Reading payments — Open (slice 4).** Provisional: owner, co-owner and accountant read
payments, arrears and receipts (RENT-FE-001 §5, "billing month, payments: read"). Only the owner
records, edits or matches a payment.

## Raised by slice 5

**Q-67 Upload pipeline — Open (slice 5).** RENT-BE-001 §8b names a quarantine prefix, a ClamAV
sidecar, server-side MIME sniffing and 25 MB. Provisional:
- the quarantine is the prefix `quarantine/<owner_id>/` of the archive bucket. Its objects carry no
  retention, so the bucket must have no default retention rule: every archived object sets its own
  compliance lock. Each quarantined object is deleted after the scan, whatever the outcome;
- the antivirus scans before the type check, so every infected file is logged: a warning log and a
  `document.reject` audit event in its own transaction. The upload is refused with
  `document/infected`;
- no answer from the scanner refuses the upload with 503 `document/scan-unavailable` (fail
  closed). `/readyz` pings the scanner, and `TENURE_CLAMAV_ADDR` is required to serve;
- accepted types, by content: PDF, JPEG, PNG. A text file is accepted only as `.csv` or `.ofx`.
  No HEIC, WebP or office formats in phase 1. The client's declared type is never used;
- uploads share the `documents` table: `source` = upload, no number, the sniffed `content_type`,
  the cleaned `original_name` (metadata only, never a key), and `signs_document_id` for a signed
  copy. The archive key is `<owner_id>/<class>/<YYYY>/<id>.<ext>`;
- the owner uploads the classes contract, amendment, deposit, surety, inventory, supporting and
  other. The generated billing and tax classes are refused (`document/class-not-uploadable`);
- the form fields come first and the file last, so the body streams without buffering. The
  upload route alone takes 25 MB plus 64 KiB; every other route keeps 1 MiB. The server's read
  and write timeouts rise to 2 and 3 minutes for that route's sake.

**Q-68 Retention clock of lease documents and uploads — Open (slice 8).** RENT-SPEC-005 starts the
10 years of leases, amendments, inventories and deposit documents at the lease end, and those of
supporting documents at the tax year of the charge; both are unknown when the file is archived.
Provisional: the object lock is set at issue or upload plus `archive_retention_years`, a floor;
`documents.retain_until` stays unset, so the document is never eligible for deletion. When the
clock starts, `archive.retention` (slice 8) sets `retain_until` and extends the lock; the
immutability trigger will then need an exception for that one column. The dates of billing
documents are unchanged.

**Q-69 Lease documents and the current contract — Open (slice 5).** The spec stores contracts,
amendments and guarantee documents only as archived documents. Provisional: a `lease_documents`
table, immutable like `billing_documents`, records each one with its number, kind, the lease
version it was generated from, its guarantee and its input snapshot. A contract is current while
the lease version and a fingerprint of the lease's guarantees match its snapshot. Editing the
draft or a guarantee therefore needs a new contract before activation. Attaching a generated DG
or CA to a guarantee does not. The signed copy is an upload whose `signs_document_id` points at
the generated contract.

**Q-70 Inventories — Open (slice 5).** Provisional:
- one entry and one exit inventory per lease, each recorded from an uploaded document of class
  inventory of that lease, once and never changed;
- the entry inventory is recorded on a draft or active lease, the exit one on a lease under
  notice or ended;
- `items` is free JSON until the structured inventory of phase 2 (RENT-SPEC-009);
- `GET /leases/{id}/inventories` is added for the lease page.

**Q-71 Amendments — Open (slice 5).** RENT-SPEC-008 lists a new tenant, a rent change outside IRL
and an added box. Provisional:
- an amendment applies only to an active lease or one under notice, and its effective date is
  not before the lease start;
- the lease rules are checked as for a renewal on the effective date (zone ceiling, consistent
  ownership shares);
- the change applies at once, so the next rent call issued uses it;
- a rent amendment never changes the deposit or the deposit guarantee, and the cap is not
  re-checked;
- an added asset must be a box of the portfolio, under no other current lease;
- the amendment AV-… is numbered on the principal asset, and its signed copy may be uploaded but
  is not required.

**Q-72 Guarantee rules — Open (slice 5), one point Needs answer.** Provisional:
- a guarantee is in force while held or valid;
- a surety and a rent insurance in force together are refused unless every tenant of the lease
  is a student or an apprentice (`tenants.occupation`, loi 89-462 art. 22-1);
- Visale with a surety is refused (RENT-SPEC-008: Visale replaces a surety);
- the deposits in force together must not exceed `deposit_max_months` × the rent excluding
  charges. This is checked at the lease save, when a deposit guarantee is created and when it
  grows, but never after a rent change;
- a surety needs the guarantor's name and address. The guarantor object reads name, address,
  legal_person and solidary (default true) for a surety, visa_number for Visale, and insurer and
  policy for an insurance;
- a cover says who stands behind it (#348): a rent insurance saved as valid needs its insurer and
  policy, Visale saved as valid its visa number (422 on the write; one held, being arranged, may
  lack them), and a live cover that lacks them blocks the contract
  (`guarantee/cover-incomplete`), as a surety without name or address does.

**Needs answer:** Visale combined with a rent insurance is allowed for now. The spec is silent, and
Action Logement's conditions may forbid it.

The 2024 fixture holds only the lease keys a lease starting in 2024 reads (the deposit caps, the
mobility term and the box warning).

**Q-73 Required diagnostics — Open (slice 5), needs legal review.** Which diagnostics a let
dwelling needs depends on its construction year, its installations' age and its zone, none of
which Tenure records. Provisional, in `legal_params` `diagnostics`:
- a dwelling needs a DPE, an état des risques, electricity, gas, lead and asbestos, unless the
  owner declares a kind not required, with a reason;
- a box needs the état des risques, unless it is attached to a dwelling (`parent_asset_id`) let
  with it in the same lease: the dwelling's ERP, at the same address, covers it (owner decision
  2026-12-01, #360). The two addresses must read the same, case and spacing aside; otherwise,
  or for a box let alone or with a dwelling it is not attached to, the box needs its own. The
  checklist and an asset's next steps apply the same rule: an attached box is covered only while
  a draft, active or noticed lease holds it with its dwelling;
- a diagnostic is valid until the earlier of the date its report states and its legal validity
  (DPE 10 years, ERP 6 months, electricity and gas 6 years, lead 6 years, asbestos no expiry); a
  DPE made before 1 July 2021 is void;
- validity is checked on the day of generation and again on the day of activation;
- the DPE class used is the DPE's result, and a class worse than `rental_min_dpe_class` (F from
  2025, loi Climat et résilience) blocks. The class once entered on the asset
  (`assets.dpe_class`) is no longer read: an asset's `dpe_class` in the API is its DPE's class,
  and a class sent with the asset is ignored (owner decision 2026-12-19, #381; it used to be the
  worse of the two, which the asset list and sheet did not show). A missing DPE is one blocker,
  `diagnostic-missing`; `dpe-class-missing` is for a DPE recorded without a class (#389).

The lead diagnostic's unlimited validity when no lead is found is not modelled: the owner
re-records it or declares it not required.

**Q-74 Contract content and annexes — Open (slice 5), needs legal review.**
- The contract/v1 template follows the structure of the décret 2015-587 model for unfurnished,
  furnished and mobility leases, and a code-civil lease for a box let alone.
- The statutory annexes are listed by reference: the information notice of the arrêté of
  29 May 2015, and the décrets 87-712 and 87-713. Their verbatim texts are to be added in
  contract/v2 after legal review, before the phase 1 gate.
- The diagnostics file is listed from `asset_diagnostics`. The copropriété extract is listed for
  an apartment.
- The vetted special clauses are boiler_servicing, chimney_sweeping, garden_upkeep and
  insurance_certificate (`[{"code": …}]`); any other clause blocks generation.
- The surety act reproduces art. 22-1 and leaves room for the guarantor's own handwritten mention
  (C. civ. art. 2297).
- Signature stays wet or external (OD-08).
- contract/v4 (#395) only writes the first due day « le 1er ». Its article numbers still skip VI
  and IX (I–V, VII, VIII, X), unlike the décret model's own numbering: for the legal review.
  The shared page footer reads « N° … — empreinte des données … — page n / N » on one line.

**Q-75 Routes and numbers beyond RENT-BE-001 §3 — Open (slice 5).** Added for the owner view and
the guarantees:
- `GET /leases/{id}/blockers`, which lists the generation and activation blockers and the warnings,
  with their problem types and titles;
- `GET /leases/{id}/documents` and `GET /leases/{id}/inventories`;
- `POST /guarantees/{id}/document`, which issues a DG for a deposit held or a CA for a surety;
- `GET/POST /assets/{id}/diagnostics` and `PUT /diagnostics/{id}`.

The acte de cautionnement is numbered with a new prefix CA (class surety).

**Q-76 Mobility lease — Open (slice 5).** Provisional:
- `leases.mobility_reason` (the seven reasons of art. 25-12) is required to generate the contract;
- the term must be within `mobility_term_months` and the deposit must be zero, both checked at
  save;
- the contract states the charges as a monthly flat rate (art. 25-18), so slice 6 must keep
  mobility leases out of the regularisation.

## Raised by slice 6

**Q-77 Charges ledger and syndic import — Open (slice 6).** Provisional:
- a charge stores its recoverable part in cents, so no rounding is introduced. An imported line
  also keeps `syndic_recoverable_cents`, the syndic's own split, so the owner's override stays
  visible; the audit trail records the split before and after;
- imported lines are drafts until the owner confirms them, and a draft charge in the exercise
  blocks the allocation (`reconciliation/draft-charges`);
- the import reads a CSV uploaded first through `POST /documents`, so it is scanned and archived,
  with a JSON column mapping. The default delimiter is `;`; amounts read `1 234,56` (or
  `1,234.56` with `decimal_point`);
- every line becomes `copro_statement`. A negative line is refused (a correction is entered by
  hand), and so is a recoverable part above the amount; a statement the mapping cannot read whole
  imports nothing;
- one `charge.import` audit event lists the charges created;
- a charge used by an issued reconciliation is frozen (`charge/reconciled`), and released when
  that reconciliation is cancelled.

**Q-78 Exercise and provisions collected — Open (slice 6).** Provisional:
- an exercise runs from the 1st of a month to the last day of a month, so rent-call periods fall
  wholly inside it;
- the provisions collected are taken from the live rent calls of the exercise's periods. For each
  call, the payments matched to it are split between its lines in proportion to their amounts
  (Q-65), and the provision part is rounded up to the cent, so the tenant's balance is never
  overstated;
- an unpaid call contributes nothing;
- a mobility lease is left out (Q-76): its share of the days stays with the owner, with no
  statement and no provision.

**Q-79 Carrying the balance — Open (slice 6).** Provisional:
- `regularisation_postings` holds what the next fees carry: one posting per balance, or per
  instalment of a late statement;
- a posting is due from the month after the statement is issued;
- `billing.monthly`, and the reissue after a cancel, apply the oldest posting due, one per fee,
  and record the rent call that carried it;
- a credit larger than the fee leaves a carry-over posting for the next month (Q-17). A posting
  whose rent call is cancelled is carried again by the reissue, and the carry-over of the
  earlier carry is voided;
- a reconciliation is settled once every posting is carried by a live rent call. Its payment is
  then followed as arrears (RENT-SPEC-003).

**Q-80 Statements — Open (slice 6).** Provisional:
- one statement RG-… per lease that covered the asset, even with a zero balance, e-mailed to its
  tenants with the PDF;
- the allocation is computed again when the statement is issued, as of the issue date (payments
  received since count), and the owner's choices on the lines are kept;
- the new provision applies only when the owner validated it (`apply_provision`) and the lease is
  still billed, from the next rent call;
- the supporting documents stay available until the issue date plus
  `regularisation_supporting_docs_months` (art. 23).

**Q-81 Tenant who left — Open (slice 6).** Provisional:
- a lease no longer billed settles against its deposit while one is held, otherwise directly;
- the line records the mode, with no posting;
- the deposit settlement statement itself comes with the exit flow of phase 2 (RENT-SPEC-009).

**Q-82 Correction — Open (slice 6).** Provisional:
- cancelling an issued or settled reconciliation issues a cancelling document per statement
  (class regularisation, RG number, template cancellation);
- it voids the postings not yet carried and reverses the carried ones with a negative posting
  due next month;
- it releases the charges;
- a provision already applied stays: the owner amends it if needed;
- the next reconciliation of the same exercise records `corrects_id`.

**Q-83 charges.reconcile — Open (slice 6).** Provisional: on demand only, never scheduled; its
period key is `<asset id>/<year>`. It allocates the asset's reconciliation of that exercise year
when in draft or allocated (dry run: computes only), and issuing stays an owner action.

**Q-84 Lines per lease — Open (slice 6).** RENT-BE-001 §2 gave `reconciliation_lines` a
`charge_id`. Provisional: one line per lease, with its days, share, provisions, balance,
instalments, provision proposal and settlement, while the charges used are listed on the
reconciliation (`charge_ids`) and in each statement.

## Raised by the BFF

**Q-85 Step-up through the BFF — Resolved (Socrate v1.16.2, backendkit v1.29.0).** The step_up
routes need `auth_time` at most 5 minutes old and `mfa` in `amr` (Q-02). With the BFF, the
browser cannot ask Socrate for that itself:
- `/bff/login?step_up=1` adds backendkit's `bff.StepUp{RequireMFA: true}` parameters,
  `prompt=login&max_age=0&acr_values=mfa`, and the new session replaces the old one;
  `auth.Fresh` checks the token with the same `StepUp` (at most `TENURE_STEP_UP_MAX_AGE` old,
  `mfa` in `amr`). The token, not the request, proves the sign-in: `acr_values` passes through
  the browser.
- Socrate: `max_age=0` failed before v1.16.2 (it was checked when the user allowed the consent
  page), so tenure sent `prompt=login` alone from v0.1.41 (#252). **This version needs Socrate
  v1.16.2 or later** (in production since 2026-11-27): with an older Socrate every step-up
  comes back as `login_required`.
- The tokens carry that sign-in's `auth_time`, `amr` (`["pwd","otp","mfa"]` with a second
  factor) and `acr`. Socrate refuses a sign-in without a second factor
  (`unmet_authentication_requirements`) only under `ACR_VALUES_MODE=enforce`, which is `off`
  for now; an account without MFA then gets no `mfa`, and the API answers 403
  `auth/mfa-required` rather than another `auth/step-up-required`, since signing in again
  changes nothing (#262). Either way the route fails closed.
- A user turns their second factor on at Socrate's `/account/security`. `GET /bff/session` gives
  that address, built from `SOCRATE_ISSUER`, as `account_security_url`, and the web links to it
  from its settings and from `auth/mfa-required` (#270).

**Q-86 Session storage and logins — Open (BFF).** Provisional:
- sessions and pending logins are kept by backendkit's PostgreSQL stores in two tables of
  migration 000006, encrypted with AES-256-GCM under `TENURE_SESSION_KEY`, and created by the
  migration so the stores run no DDL;
- the tables have no `owner_id` and no RLS: a session belongs to a Socrate identity before any
  scope is chosen. Only `tenure_api` holds rights on them, and `tenure_jobs` none;
- a session ends after 30 minutes idle and 8 hours at most (RENT-SPEC-022: refresh 8 h);
- logins and logouts are logged (slog, subject only), not audit events: Socrate audits sign-ins,
  and the owner audit chain starts with a scope;
- logout revokes the refresh token and ends the tenure session; it does not end the user's
  Socrate SSO session, so the next login may not ask for a password;
- the session cookie is SameSite=Lax, no longer Strict (owner decision 2026-12-17, #375): with
  Strict, a link opened from a webmail or another site arrived without it, and Tenure looked
  signed out (browser test of 1 December). Lax still keeps the cookie off cross-site unsafe
  requests, and X-CSRF-Token stays required on every unsafe one.

## Raised by slice 7

**Q-87 Co-owned assets — Open (slice 7).** The data of an asset lives in its managing owner's
scope, while its income splits between every owner by share. Provisional:
- the summary computed in a scope holds every share-holder's figures (`summary.owners`);
- the PDF and the issue are for the scope's owner, on their own share;
- a co-owner whose share sits in another owner's portfolio reads it through their grant;
- no summary aggregates several scopes in phase 1.

**Q-88 What a summary counts — Open (slice 7).** Provisional:
- payments by the date they were received;
- charges by the date they were paid; a charge with no payment date is not counted;
- a draft charge is flagged (`draft_charge`), never deducted;
- an asset counts as furnished (gross receipts only, OD-01) when it is marked furnished or a
  furnished or mobility lease covered it during the year;
- the draft is recomputed by `tax.annual` and on every `POST /tax/summaries`;
- a year is issued once and is final in phase 1: correcting a filed declaration is out of scope.

**Q-89 Deficits carried — Open (slice 7).** Provisional:
- the prior deficits are those the latest issued earlier year left;
- issuing the réel keeps its carry-forward;
- issuing micro-foncier keeps the prior deficits, which micro does not use, less those that
  expired. The result is stored with the summary (`deficits_after`).

**Q-90 Outputs and access — Open (slice 7).** Provisional:
- the PDF is numbered `RF-<owner 8 hex>-<YYYY>-<seq>` like every document, the spec's
  `RF-<owner>-<YYYY>` with the sequence added;
- the CSV of the lines (one row per owner, asset and line with its source ids, then the flags and
  the supporting documents) is archived beside it, class tax_summary, retained from the issue
  date; the supporting documents are listed in both;
- `POST /tax/summaries` is a step_up route whether it drafts or issues;
- `GET …/lines.csv` is a step_up export, recorded as `tax.export`;
- the labels of the 2044 lines are in the versioned template, as French text;
- the réel option's lock-in is `reel_option_lock_years` (3, CGI art. 32-4).

## Raised by slice 8

**Q-91 Exports — Open (slice 8).** RENT-BE-001 says "async" but not where the state lives. Provisional:
- the state is a table, `export_jobs`, not `job_runs`: an export belongs to a person, not a period;
- `POST /documents/export` takes a year or an asset (both or neither is 422), records the
  request (`document.export`), answers 202 and builds the ZIP after the commit;
- the ZIP holds `index.csv` (file, id, class, source, links, period, issued\_at, sha256, size,
  retain\_until) and every document of the scope the caller may read; each object is re-hashed
  on the way and a mismatch fails the export;
- an accountant's export holds the financial classes only (no contracts, guarantees or IDs);
- the ZIP is stored at `<owner_id>/exports/<id>.zip` without an object lock: it is a copy, not
  an archive; the outcome is audited (`document.export.ready` or `.failed`);
- `GET /documents/exports/{id}` gives the state, then a 10-minute signed link (`document.download`);
  the requester and the scope's owner may read it.

**Q-92 Grants — Open (slice 8).** Provisional:
- the owner grants by the grantee's Socrate subject, which the grantee reads on their `/me`;
  no invitation by e-mail in phase 1 (it would need a Socrate lookup);
- one live grant per grantee and owner; granting oneself is refused;
- `POST /grants` and `DELETE /grants/{id}` are step\_up; a revoke sets `revoked_at` and the
  grantee's next request is 403.

**Q-93 RGPD export — Open (slice 8).** Provisional: `GET /me/export` (step\_up) returns, as JSON,
the caller's owner profile, the grants they gave and the grants they received; it is audited as
`me.export` in their chain when they own a profile. A tenant's data is exported on request
through their owner, not by this route; the business data of a portfolio is the ZIP export.

**Q-94 archive.verify sample — Open (slice 8).** The spec says "a sample". Provisional: 50
documents chosen at random each week across owners (an operational value, not a legal
constant, so it stays in code); any mismatch fails the run, which raises the alert.

**Q-95 When retention starts — Open (slice 8).** RENT-SPEC-005 starts the 10 years of lease
documents at the end of the lease, and of supporting documents at the end of the exercise.
Provisional:
- `archive.retention` sets `retain_until` once (the only change the documents trigger allows) for
  lease-bound documents of ended or closed leases, from `end_on`, and for supporting documents of
  charges, from 31 December of the latest exercise year;
- the object lock set at issue (from the issue date) is extended to that date, never shortened:
  when the lock already runs later, `retain_until` takes the lock's date;
- documents past `retain_until` are listed for review; nothing is deleted in phase 1.

**Q-96 Web bundle — Open (slice 8).** tenure-web has published no release yet. Provisional:
- `web/VERSION` holds `<tag> <sha256>` of the asset `tenure-web-<tag>.tar.gz`, or `none`;
- the committed `web/dist` is a French placeholder page;
- a release build fetches and verifies the asset (`scripts/fetch-web.sh`, which refuses `none`,
  a bad checksum or an unsafe path), so no release ships the placeholder;
- the release workflow reads tenure-web with a `TENURE_WEB_TOKEN` secret (fine-grained,
  read-only Contents);
- tenure serves the bundle for GET and HEAD outside `/api` and `/bff`; any other path gets
  `index.html`, and a missing file with an extension is a 404 problem;
- the CSP is set by tenure per surface (`'self'`, no inline script, for the app;
  `default-src 'none'` for the API); Caddy adds headers only where missing;
- `index.html` gets a fresh nonce on every response, written over its `__CSP_NONCE__`
  placeholder and allowed in `style-src`: PrimeVue writes its theme into `<style>` elements at
  run time (tenure-web Q-W1); scripts stay `'self'` and `'unsafe-inline'` is used nowhere;
- hashed `assets/` are cached for a year and `index.html` is `no-cache`.
- the first pin is tenure-web v0.1.0 (the app shell), whose archive a rebuild from its tag
  reproduces byte for byte.

**Q-97 Backups — Open (slice 8).** RENT-BE-001 says "encrypted with a provider KMS key".
Provisional, stricter:
- the dump is encrypted on the host with age to a public key whose identity is kept offline,
  and the bucket adds SSE, so neither the host nor the provider can read a backup alone;
- nightly at 01:30 Europe/Paris, kept 35 days by the bucket's lifecycle rule;
- the dump keeps owners and grants, since the RLS helper must stay owned by `tenure_rls`;
- the dump role is `tenure_backup`: `pg_read_all_data`, `BYPASSRLS` (pg_dump refuses
  filtered tables) and read-only by default (`deploy/sql/backup-role.sql`);
- a restore goes into a fresh database only. The round trip was tested on PostgreSQL 17 with
  the RLS helper still owned by `tenure_rls`.

**Q-98 Deploy — Open (slice 8).** Provisional:
- one VPS: Caddy, `tenure` under a hardened systemd unit, PostgreSQL 17 on the host, and
  gotenberg and ClamAV as loopback containers at the integration suite's versions;
- `deploy.sh` migrates with the new binary while the old one serves, then swaps the symlink;
  this needs the migrations of a release to be additive, so a rollback is the previous binary;
- a migration that is not reversible needs a backup just before the deploy;
- tenure ships no container image, so the spec's "container image scanned" applies to the
  sidecars' upstream images and is left as a follow-up in `docs/security/asvs-l2.md`.

## Raised during setup

**Q-99 Socrate variable names — Answered 2026-11-03.** The owner asked that the block Socrate's
console gives for a registered application paste into tenure's env file unchanged. Decided:
- tenure reads `SOCRATE_ISSUER`, `SOCRATE_JWKS_URL`, `SOCRATE_CLIENT_ID` and
  `SOCRATE_CLIENT_SECRET`, the names backendkit's `docs/CLIENT-INTEGRATION.md` §3 and the console
  use; all four are required and have no default;
- the audience is `SOCRATE_CLIENT_ID`, as in backendkit's example
  (`jwtauth.WithAudience(client id)`), unless `SOCRATE_AUDIENCE` is set; the application's token
  settings must list that audience;
- the console's `SOCRATE_BASE_URL`, `SOCRATE_ADMIN_BASE_URL` and `SOCRATE_APP_ID` are accepted
  and unused: tenure calls neither the admin API nor a service-account method;
- `TENURE_SOCRATE_ADMIN_ROLE` keeps its name: it is tenure's choice of role, not a client setting;
- the former `TENURE_SOCRATE_{ISSUER,JWKS_URL,AUDIENCE,CLIENT_ID,CLIENT_SECRET}` refuse to
  start, naming the new variable, so that a stale file is never half read.

**Q-100 Standard lease terms — Open (setup).** The owner asked for default values on every
input. A lease's term is set by law, and no term may be written in code. Provisional:
- `lease_term_months` holds the standard terms of loi 89-462: unfurnished 36 months, or 72
  when the lessor is a legal person (art. 10); furnished 12, or 9 for a student (art. 25-7);
- the web form proposes the term for the lease's kind; the mobility lease keeps
  `mobility_term_months`;
- the API does not yet refuse a shorter term: the parties may agree a longer one, and a
  shorter unfurnished term (art. 11) needs a stated reason that the model does not carry yet.

**Q-101 PDF engine unavailable — Answered 2026-11-03.** CI on #44 got a 500 from a document
route: gotenberg 8.21 starts Chromium and LibreOffice on the first conversion (7 s for PDF/A),
restarts them every 10 conversions, reports `/health` up before either has started, and answers
503 after its 30 s request limit. RENT-BE-001 §6 says a failure rolls the number back, not which
status the client gets. Decided:
- gotenberg runs with `--chromium-auto-start=true --libreoffice-auto-start=true
  --api-timeout=50s` everywhere (`document.GotenbergFlags`, both compose files), so its own limit
  ends a slow conversion before tenure's 60 s client does;
- tenure retries a 503 once after a second; 502, 503, 504, no answer and a client timeout map to
  `document/pdf-unavailable`, 503, « Le moteur PDF est indisponible ; réessayez plus tard. »; the
  document number is rolled back as for any failure; a 4xx from the engine stays a 500 (a bug);
- the integration suite waits for one real PDF/A conversion before its tests start.

**Q-102 Zone tendue and rent ceiling — Answered 2026-11-03.** The owner asked about a flat in
Baillargues: it is in a zone tendue (the Montpellier area, décret 2013-392) but outside the rent
ceiling, which covers only the commune of Montpellier (loi ELAN art. 140, arrêté préfectoral).
`assets.controlled_zone` drove both regimes, so that flat could be modelled neither way: set, it
needed a ceiling zone and the lease was refused; unset, the relocation rule was never checked.
Decided:
- `assets.tense_zone` (migration 000010) is the zone tendue: `rent_control.relocation_rule`
  applies to a new lease on a tense asset let before, and the contract (template v2) states the
  previous tenant's rent;
- `controlled_zone` keeps the ceiling (`rent_control.zone_ceiling`) and implies `tense_zone`: the
  service writes and returns `tense_zone` as true with it, and reads an asset as tense when either
  column is set, so existing assets need no backfill (the migrate role sees no owner's rows);
- the owner sets the flag; the list of communes is not encoded, and the help text points to
  service-public.fr's simulator. The one-month notice of a tenant in a zone tendue is not computed
  by tenure (no notice dates are), so it is not modelled yet;
- a previous lease outside Tenure (owner decision 2026-12-01, #364): the owner gives the
  previous tenant's last rent on the lease (`previous_rent_cents`), or declares no tenant over the
  vacancy of `rent_control.previous_rent` (`no_recent_tenant`); until then a lease other than a
  box cannot generate its contract (`lease/relocation-previous-rent-unknown`), a draft can still
  be saved. The declared rent is the limit as it is, without an IRL revision, since the date of
  its last revision is not recorded (the conservative reading); the exemptions still lift it, and
  the contract states it. A listing of an asset with no previous lease in Tenure gives no
  relocation warning, having no lease to read it from. A previous lease in Tenure decides by
  its own dates, whatever is declared: one that ended longer ago than that vacancy caps nothing,
  on the lease, the contract and the listing alike (Graphify on #365). The parameter's source cites the loi; the
  décret's own reference is due at the legal review;
- fixing it exposed a 500 on every relocation check with a previous lease:
  `LatestIRLOfQuarter` compared a text column with an integer. The integration suite now covers
  the check on a tense asset.

**Q-103 gotenberg start timeouts — Open (#53).** With Q-101's auto-start, each engine must start
within gotenberg's `--chromium-start-timeout` and `--libreoffice-start-timeout` (20 s by default)
and the API within `--api-start-timeout` (30 s); past them gotenberg 8.21 exits at boot
(`waiting for modules readiness: … context deadline exceeded`), reproduced at `--cpus=0.15`
after 21 s and 23 s. Provisional:
- `document.GotenbergFlags` and both compose files add `--chromium-start-timeout=60s
  --libreoffice-start-timeout=60s --api-start-timeout=90s`; at `--cpus=0.15` gotenberg then
  boots in 30 to 50 s and renders on the first attempt, and an unthrottled boot is unchanged;
- a unit test keeps both compose files' `command` equal to `document.GotenbergFlags`;
- the integration suite polls `/health` once a second instead of every 100 ms: at `--cpus=0.15`
  Chromium's health check timed out on every one of 333 polls in a row while the API was up,
  and the 120 s wait expired; at one poll a second the same run passes. Production's compose
  healthcheck polls every 30 s.

**Q-104 End-to-end flows in CI — Open (tenure-web slice 7b).** RENT-FE-001 §7 asks for
Playwright on the key flows against a seeded backend in CI. tenure-api runs them, because it holds
both the backend and the pinned web bundle. Provisional:
- **Where:** `e2e/` in tenure-api. `e2e/run.sh` starts the services of docker-compose.dev.yml
  under their own compose project with fresh volumes, then the test fakes, then
  `tenure migrate up` and `tenure serve` built from the tree with `web/dist`. It then runs
  `e2e/flows`. The `ci` job runs it after the integration suite, on the bundle pinned in
  `web/VERSION` (`fetch-web.sh` with `TENURE_WEB_TOKEN`, as release.yml does). A web change is
  therefore checked end to end when its release is pinned, not on its own PR, where tenure-web's
  mocks run.
- **Fakes:** `e2e/fakes` is built only with the `e2e` tag and never ships. It listens on the
  loopback only. It provides:
  - Socrate's authorize, token, userinfo, revoke and JWKS endpoints. Authorize signs the browser
    in at once as one owner with a fresh MFA authentication, so the step-up routes pass. It checks
    the client, its secret, the redirect URI and the PKCE S256 challenge;
  - an SMTP sink (`notify/smtptest`), read through `GET /__e2e/mail`, because Mailpit's image
    cannot always be pulled;
  - the INSEE IRL series, with sample values.

  None of this is a local login: tenure still only trusts Socrate's tokens through its JWKS.
- **Seed:** none beyond the migrations and their legal parameters. The flows create everything
  through the UI, in order:
  1. the profile;
  2. flow 1 (asset with its six diagnostics, draft lease, deposit, contract, signed copy, entry
     inventory, activation);
  3. flows 2 and 5 (dry run, issue and its e-mail, cancel and reissue from the archive, payment,
     receipt);
  4. flow 3 (syndic CSV, reconciliation, RG, new provision);
  5. flow 4 (a property tax without its notice, the 2044 lines, issue with PDF and CSV).
- **Years:** the income year is the latest one with a published `form_2044_line_map`, read from
  `/params`. The lease starts on its 1st of January and the current month is billed, so the
  tests need no year written in them.
- **Findings while writing them**, recorded and left as they are:
  - the tax summary is cash basis, so imported syndic lines count only once their payment date
    is set;
  - syndic statement lines carry `copro_statement`, a category on no 2044 line;
  - a cancellation is archived in the class of what it cancels (Q-49);
  - a blocker's detail names an asset by its id.
- **Cost:** about 40 s for the flows, after the services start. ClamAV's signatures and
  gotenberg's boot dominate. gotenberg starts before ClamAV and gets one restart, because
  LibreOffice can miss its start timeout while the host loads the signatures (Q-103).
- A pull request whose workflow cannot read `TENURE_WEB_TOKEN`, such as Dependabot's, fails at
  `fetch-web.sh`. Its secret is set separately (Dependabot secrets).

**Q-105 What a lease blocker is about — Open (#71).** The end-to-end flows (Q-104) showed blockers
naming their asset only inside `detail`, as an id. The web app displayed that as it was, for
example « (asset 01a1…: dpe) ». Provisional:
- `lease.Blocker` gains three optional fields. Nothing is removed, and `type`, `title` and
  `detail` keep their values; `detail` stays the English technical text of RENT-BE-001 §8:
  - `asset_id`;
  - `diagnostic`, the kind;
  - `valid_until`, for an expired diagnostic.
- They are set on `diagnostic-missing`, `diagnostic-expired`, `dpe-class-missing`,
  `dpe-class-forbidden` and `zone-ceiling-unknown`. The other blockers concern the lease
  itself (contract, guarantees, inventory) and carry none.
- The fields travel in `invariant.Error.Subject`, which is never part of a problem body. A
  refused `POST /leases/{id}/contract` therefore answers exactly as before.
- The web app shows the asset's label and the diagnostic's French name, and links to the asset
  where the diagnostic is recorded.

**Q-106 Document templates in S14 — Open (#83).** RENT-FE-001 S14 lists « templates and versions »,
and RENT-BE-001 §6 said « one set per owner overridable ». No route served the templates, and
nothing let an owner override one. Provisional:
- `GET /templates` lists the templates embedded in the release. For each one it gives:
  - its name (the directory) and the class it renders (`deposit_receipt` renders `deposit`);
  - its versions, oldest first, each with the SHA-256 of its `document.html`;
  - which version is current: the latest, since a template change only ever adds a version.
    A unit test in `internal/app` fails if a module renders a version other than the latest
    embedded one;
  - how many of the scope's generated documents each version rendered, with the first and last
    issue times, read under RLS.
- `shared/v1` (style and footer of every document) is not listed as a template.
- An accountant lists only the templates of financial classes, and cancellation, which only
  cancels billing documents (Q-49). This matches their documents (Q-91).
- The route is read only, so it needs no audit event.
- Not built, conservatively:
  - a per-owner override set. Editing the French model contract or a receipt is a legal and
    security matter: templates are code, reviewed and released, and an uploaded template would
    run in the renderer;
  - a specimen preview, which needs sample data in production code and a render on every look.
  §6 now says the override is deferred. Both wait for an owner's request and its review.

**Q-107 Inventory engine, slice 1 — Open (#89).** RENT-INV-001 slice 1 builds the pure functions
before INV-OD-04 and INV-OD-13 are decided, and leaves a few points to the implementation.
Provisional, each the conservative reading:
- **Condition scale (INV-OD-04, decided 2026-11-05 as proposed).** The code follows the proposal: five levels, `new`,
  `good`, `fair`, `poor`, `broken`, with `works` (ok, ko, n/a) recorded apart. `works` going
  from ok to ko is « worse » even when the condition stays the same.
- **Restitution delay (INV-OD-13, decided 2026-11-05 as proposed).** The code follows the proposal: the shorter delay
  applies whenever no deduction is retained, even when the exit differs from the entry. This can
  only bring the date closer for the tenant.
- **Months.** A legal delay in months ends on the same day of the month, or on the month's last
  day when there is none (`period.Date.AddMonthsClamped`; code de procédure civile art. 641).
  `AddMonths`, which would turn 31 January + 1 month into 3 March, is not used for deadlines.
- **Started months of delay.** One day after the deadline starts the first month. The m-th month
  starts the day after the deadline + (m − 1) months.
- **Vétusté.** Age is counted in full years. At the line's lifetime, the share is the floor even
  if the yearly formula gives more. A grid with no line for the item's category refuses the
  deduction (`ErrNoGridLine`) rather than charging the whole cost. Without a grid, the whole
  cost is charged and must be justified item by item, as §6 says.
- **Holdback.** The share of the deposit held back in a collective building is rounded down, so
  it never exceeds the allowed share.
- **Coverings.** Outdoor parts (room kind `outside`: garden, façades, gate) are not rooms. The
  floor, walls and ceiling are required in every other room.
- **Furnished.** A furniture element of décret 2015-981 replaces its unfurnished equivalent (the
  kitchen hob, the oven) instead of being added twice. The furniture of a room kind the asset
  lacks, such as a studio's bedroom, is seeded in the living room. A furniture item with
  quantity 0 or `broken` at entry warns, and never blocks.
- **Parameters.** The restitution keys of RENT-INV-001 §7 are named in `internal/params`
  (`DepositReturn`). Slice 1 left them unseeded; slice 2 seeded them (Q-108), and the
  settlement golden case now reads the legal fixtures instead of synthetic values.
- **Templates.** The system templates are data in `testdata/inventory/templates.json`, in French,
  which slice 2 seeds as `inventory_templates` rows. The furniture list is to be checked against
  Légifrance before inventory slice 6, with the other points RENT-INV-001 §12 lists.
- **Golden cases.** They use made-up assets, never real tenant data.

**Q-108 Inventory schema, slice 2 — Open (#91).** Migration 000011 builds RENT-INV-001 §3.
INV-OD-01 (normalised items), INV-OD-04 (the scale) and INV-OD-13 (the delay) were decided on
2026-11-05 as proposed. Provisional readings:
- **Phase 1 rows.** `tenure_migrate` reads no owner's rows (FORCE ROW LEVEL SECURITY), so the
  migration cannot UPDATE them. `state` and `mode` are therefore added with the defaults
  `issued` and `upload`, which DDL writes into every existing row, and the defaults are then
  dropped so a new row must state both. `items` is renamed `legacy_items`, its content
  unchanged. The integration suite proves this on a database stood at 000010 with a phase 1
  row; the row is not turned into `inventory_items`, since it has no link to a layout.
- **Items retired.** `POST /leases/{id}/inventories` now refuses a non-empty `items` (422
  `inventory/items-field-retired`). An uploaded inventory is recorded `issued`, `mode upload`,
  and only an issued entry clears `lease/entry-inventory-missing`. The view shows `mode`,
  `state` and, when not empty, `legacy_items`; the former `items` field is no longer
  returned.
- **Immutable once issued.** A trigger refuses to UPDATE or DELETE an issued `inventories`
  row, and to INSERT, UPDATE or DELETE an item, meter, key, photo or signature of one, even as
  superuser. If the parent cannot be read, the trigger refuses (fail closed). A completion
  belongs to an issued entry by nature, so it is not under that rule: it has its own decision.
  Other checks: an issued inventory has its document; a completed or later one has its date;
  an upload goes from draft to issued only.
- **Dates.** `done_on` stays a date, nullable until the inventory is completed, rather than the
  `done_at` timestamp of §3: an inventory is dated by its day, as the décret asks.
- **Templates.** `inventory_templates` has no `furnished` column: one structure per asset kind
  carries the furniture a furnished dwelling adds (`internal/inventory.Template`). System rows
  (`owner_id` null) are seeded from `testdata/inventory/templates.json` with an id derived from
  the asset kind and the version. They are checked by `go test ./migrations`: a changed
  template is a new version, never an edited row. Every scope and job reads them; only
  `tenure_migrate` writes them (its own policy, limited to system rows).
- **Deductions.** `deposit_deductions.document_id` is required: a vétusté grid sets the
  tenant's share, never the cost, which always comes from a quote or an invoice (art. 22).
  `amount_cents` is at most `cost_cents`, and the share is 0 to 10 000 bp.
- **Meters.** A reading is a decimal string as read (`123,45`), checked by a pattern, never a
  float.
- **Parameters.** The five restitution keys (loi 89-462 art. 22) and the two completion windows
  (art. 3-2) are seeded with their legal values and sources. `heating_season.start_month` and
  `.end_month` are a product rule (INV-OD-07: the law fixes no heating season) and say so in
  their source. All are dated 2024-01-01, like the other deposit fixtures; the legal texts date
  from loi 2014-366.
- **Policies.** Rows that may be removed before issue (layout edits, replaced meter and key
  lists, a photo, a deduction) have a delete policy for the owner. The signatures, the
  completions and the grids have none.
- **Reversibility.** Down restores the phase 1 schema while no phase 2 row exists. It fails,
  deliberately, on a draft without a date or a document.

**Q-109 Asset layout API, slice 3 — Open (#93).** RENT-INV-001 §7 names the routes, not how a
layout is versioned or edited. Provisional:
- **Version.** An asset's layout has its own version in `asset_layouts` (migration 000012),
  apart from `assets.version`, so an asset edit and a layout edit never overwrite each other.
  Version 0 means nothing has been seeded or saved yet: `GET` answers W/"0", and the first
  `PUT` sends `If-Match: W/"0"`.
- **Edit.** `PUT` replaces the whole layout in its new order, the positions following the array.
  A room or element with an `id` keeps it, so the items of past inventories stay linked
  (`element_id`); an id that is not of this asset is a field error. Rooms and elements left out
  are removed: a removed room takes its remaining elements, while an element moved to another
  room is moved first. An inventory keeps its copied label whatever happens to the layout. A
  room or element changes version only when it actually changes.
- **Seed.** `POST …/seed` uses the latest template of the asset's kind (the owner's own first,
  else the system's) with the bedroom count, the features (cellar, garage, garden) and the
  furnished flag (the asset's own unless the body says otherwise). It is refused with
  `inventory/layout-exists` once the asset has rooms: a seeded layout is edited, never seeded
  again. No migration seeds the owners' real assets: each owner seeds from screen S15a.
- **Limits.** At most 60 rooms and 80 elements per room: product limits, not legal values.
  `installed_on` cannot be in the future (Europe/Paris).
- **Roles.** The owner writes and the co-owner reads. The accountant is refused (403), as for
  inventories and photos (RENT-INV-001 §8).
- **Audit.** `layout.seed` and `layout.update`, on the asset, with the layouts before and after.

**Q-110 Inventory photo pipeline, slice 4 — Open (#97).** RENT-INV-001 §3 and §7 name the
pipeline and the routes, not the limits, the orientation or the retention before lease end.
Provisional:
- **Upload.** `POST /inventories/{id}/photos`, multipart, `item_id` or `meter_id` (exactly one)
  before the file. The upload is capped like a document (25 MB) and waits in quarantine while
  ClamAV scans it; an infected file is refused with `document/infected` and leaves an
  `inventory.photo.reject` event, a scanner failure is `document/scan-unavailable` (fail closed).
- **Cleaning.** Only JPEG and PNG are accepted, at most 8 192 px a side and 40 megapixels,
  checked from the header before decoding (product limits, not legal values); anything else is
  `inventory/photo-not-image`. The EXIF orientation of a JPEG is applied to the pixels, then
  the image is re-encoded to JPEG (quality 85) from its pixels alone, so no EXIF, location,
  maker note, XMP, ICC profile or comment survives. `sha256` is the cleaned file's,
  `original_sha256` the upload's; the audit event `inventory.photo.add` holds both. `taken_at`
  stays empty: it would come from the metadata that is stripped.
- **Retention.** The photo is locked for `archive_retention_years` from its upload: the clock
  RENT-SPEC-005 starts at lease end is not known yet. `archive.retention` extends only
  `documents` today; extending it to `inventory_photos` at lease end (never shortening a lock)
  is deferred to slice 7, which issues the exit; until then a photo is locked from its upload.
- **Issued inventory.** A photo is refused with `inventory/issued-immutable` (409) once the
  inventory is issued; the database trigger refuses it too.
- **Viewing.** `GET …/photos/{photoId}/content` gives a 10-minute signed link, shown inline,
  audited as `inventory.photo.view`. The owner and the co-owner may view; the accountant is
  refused (403), as for the layout (Q-109).
- **CSP.** The web app's `img-src` is `'self' data: blob:` plus the archive origin, taken at
  start from a link the store signs (INV-OD-12); no other directive changes. Caddy keeps its
  fallback policy for the API only. tenure-web mirrors the policy in its dev server with the
  capture screen (slice 5).

**Q-111 Entry inventory captured in Tenure, slice 5 — Open (#99).** RENT-INV-001 §5 and §7
give the lifecycle and the routes, not the creation body, what each state lets change, or how
an inventory is issued before the signatures exist. Provisional:
- **Creation.** `POST /leases/{id}/inventories` takes `mode: amicable` (the default stays
  `upload`) with no date and no document: the entry is created as a draft, one item per element
  of every room of each asset's layout, in the lease's asset order. Each item copies its room's
  label and kind (`inventory_items.room_kind`, migration 000013), so a later layout edit never
  changes the inventory or its checks. An asset without a layout is refused with
  `inventory/layout-missing`. The exit capture waits for slice 8, and `bailiff` keeps the upload
  path. One entry per lease remains (Q-70): a draft entry stands in for the upload.
- **Edits per state.** The header (date, appointment, place, observations), the meters and the
  keys change in draft, scheduled and in progress; the items and the photos change in draft and
  in progress only. Anything else is `inventory/not-editable` (409), and an issued inventory
  answers `inventory/issued-immutable`. The header, meters and keys use If-Match on the
  inventory's version; an item uses its own version. A meter with photos cannot be removed
  (`inventory/meter-has-photos`). Product limits: 5 000 items, 30 meters, 50 key lines,
  1 500-character comments.
- **Transitions.**
  - `schedule` needs `scheduled_at` and `place` (in the body or the header).
  - `start` sets the date to today (Europe/Paris) unless one is set.
  - `complete` runs `Validate` and refuses with `inventory/mandatory-mention-missing` while a
    complete-stage check blocks.
  - `reopen` takes a completed inventory back on site.
  - `issue` takes a signed inventory: it refuses with `inventory/signature-missing` while a
    party has not signed, then renders the EE document. A wrong starting state is
    `inventory/transition-invalid`. `dry_run` answers `{allowed, checks}` and writes nothing.
  - `sign` and the signatures come with slice 6. Until then no inventory reaches `signed`
    through the API.
- **Parties.** The owner (legal name) and each tenant of the lease (their names joined) sign. A
  party has signed when a signature of that party carries that name. Representatives and the
  e-mailing of the EE to each party come with slice 6.
- **EE document.** `templates/inventory/v1`, French only, with:
  - the mentions of décret 2016-382;
  - a 320 px thumbnail of each photo, re-encoded from the archived file;
  - an annex listing the photos by SHA-256.

  The tenant's completion windows are printed from `legal_params` as of the inventory's date.
  The number is `EE-<asset>-<YYYY>-<seq>` on a sequence of its own (`document_counters.series`,
  migration 000013). The document is of class `inventory`, so its retention clock starts at
  lease end.

**Q-112 Signatures of an inventory, slice 6 — Open (#102).** RENT-INV-001 §5 and §7 name the
`sign` step and `POST /inventories/{id}/signatures`. OD-08 (Yousign, external eIDAS provider)
and INV-OD-03 (signing on site, decided 2026-11-05) say who provides the signature. None says
what is signed, how the provider's state reaches Tenure, or what each party signs.
Provisional:
- **What is signed.** `GET /inventories/{id}/preview` renders the completed inventory as a PDF:
  unnumbered and not archived, under a « projet soumis à la signature » banner, with one
  signature block per party still to sign. It is printed to be signed by hand, or sent to the
  provider with an invisible anchor per signer (`{{s1|signature|180|60}}`) placing each
  signature field. The EE document stays the one Tenure issues once every party has signed. It
  lists each signature with its method, date, reservations and the SHA-256 of its evidence
  (template `inventory/v2`).
- **Parties.** The owner (legal name) and each co-tenant, one person at a time (RENT-INV-001
  §3), from the names of the lease's tenant records. A party has signed when a signature of that
  party carries that name. A representative signing for someone, and the e-mailing of the EE
  to each party, are left for later.
- **By hand (`wet_scan`).** The signed copy is uploaded through `POST /documents` (class
  inventory, this lease: scanned, archived) and named with the parties who signed it and their
  reservations. Parties may sign on separate copies, one request each.
- **Electronic (`esign`, when configured).**
  - One request covers every party still to sign, each with an e-mail, which Yousign requires.
    The owner has no e-mail in Tenure and types theirs; a tenant's comes from their record.
  - The request uses delivery mode none, simple electronic signature, no OTP. Each signer's
    link is shown to the owner only, while the request is pending, and opened on the tablet for
    each party in turn (INV-OD-03). The links are never logged and never in an audit event.
  - The state is pulled: `POST …/signatures/refresh`, called after each party signs. There is
    no public webhook, so deny-by-default (RENT-BE-001 §4) holds.
  - A party's signature is recorded once the whole request is done, with the provider's signed
    file archived as evidence (class inventory, on the lease, clock at lease end). Until then
    the request shows who has signed.
  - A request refused at the provider (declined, expired, cancelled) ends as `refused`; one
    cancelled in Tenure (`POST …/signatures/cancel`) as `cancelled`. Only one request is pending
    at a time (`inventory/signature-pending`). A provider error is
    `inventory/esign-failed` (503).
  - Without `TENURE_YOUSIGN_API_URL` and `TENURE_YOUSIGN_API_KEY` (both or neither, https),
    `esign` is refused with `inventory/esign-unavailable`.
- **Issue.** The last signature moves the inventory to `signed`, then issues `EE` in the same
  transaction (two `inventory.transition` events). If the PDF engine fails, nothing is
  recorded and the signature or refresh is retried.
- **Reopen.** Refused once a party has signed (`inventory/signature-started`) or while a request
  is pending: the parties signed that content.
- **Not verified yet.** The Yousign client follows the v3 API as documented and is tested
  against a fake of the routes it calls. Before production, it must be checked against the
  sandbox:
  - anchors parsed from a Chromium PDF;
  - in-person signing with delivery mode none;
  - the signer and request statuses;
  - the download of a single signed file.

**Q-113 Exit inventory captured in Tenure, slice 8 — Open (#105).** RENT-INV-001 §5 and §6 say
the exit is pre-filled from the entry and compared with it. They do not say what an exit needs,
what « to check » demands, or what the comparison returns before the deposit settlement.
Provisional:
- **Creation.** `POST /leases/{id}/inventories` with `kind: exit, mode: amicable`, on a lease
  under notice or ended (Q-70). It needs the lease's issued entry; otherwise it is refused with
  `inventory/exit-without-entry` (409). `Prefill` gives the items:
  - each entry item, its condition, works, quantity and comment corrected by the decided
    completion lines, linked by `entry_item_id`, marked to check;
  - the keys as handed over;
  - the meters with their kind, number and unit, without a reading.

  An entry recorded from its PDF has no items: the exit is then drafted from the layouts, as an
  entry is, with nothing linked, and every item compares as new. An uploaded exit still needs no
  entry (phase 1 path).
- **Header.** An exit also records `keys_returned_on`, which cannot be in the future, and the
  tenant's new address. An entry refuses both. The deposit's clock reads
  `keys_returned_on` (slice 9).
- **Complete.** An exit completes only once every pre-filled item has been looked at
  (`exit-item-to-check`: saving an item clears its mark), so an entry condition is never carried
  over unseen. The new address, the return of the keys and the entry's date also block
  completing: they are header mentions, and the header no longer changes once completed.
- **Comparison.** `GET /inventories/{id}/comparison`, for an exit with its entry, is `Compare`:
  - per exit item: same, better, worse, missing or new, with the entry and exit states and the
    steps down the scale;
  - per key line: entry and exit counts and a result;
  - `flagged`: the worse and missing results, for the owner to qualify before the settlement
    (slice 9).

  It reads at any state, issued included. Any other inventory answers
  `inventory/comparison-unavailable`. The capture view gives each exit item its entry state too,
  so the exit screen shows it under the item.
- **Document.** Template `inventory/v3` renders the entry and the exit. The exit document, in
  series `ES`, adds:
  - the tenant's new domicile;
  - the entry's date and the day the keys were returned;
  - an « à l'entrée » column per item;
  - « clés restituées ».

  It omits the completion window. Signing is as for the entry (Q-112).
- **Completions.** The exit reads the decided completion lines of `inventory_completions`
  (slice 7, Q-114).

**Q-114 Entry completions and the EC document, slice 7 — Open (#107).** RENT-INV-001 §5 step 5
and loi 89-462 art. 3-2 let the tenant ask, within ten days, to complete the entry, and, for the
heating, within the first month of the heating season. They do not say how Tenure records the
request, how the windows are counted, nor how the owner learns of a request. Provisional:
- **Windows.** `inventory.CompletionWindows`, a pure function golden-tested on the legal
  fixtures, counts both windows from the entry's `done_on`, both ends included:
  - the ten-day window ends `done_on + inventory.completion_window_days`; a day before the
    entry is outside it;
  - the heating window runs from the first day of the next `heating_season.start_month` for
    `inventory.heating_window_months`. It exists only when the entry was done outside the
    season (RENT-INV-001 §5 step 4). An entry done in season has the ten-day window only.

  The season is one parameter for every asset. Making it editable per asset (INV-OD-07) is left
  for later: the parameter is the default.
- **Request.** `POST /inventories/{id}/completions` records the request as the owner received
  it, on an issued entry captured in Tenure. An upload has no items to complete; the request is
  refused with `inventory/completion-unavailable`. The request holds:
  - the reason (`ten_day`, `heating`);
  - the day it was made, not in the future and within its window, otherwise
    `inventory/completion-window-closed`;
  - optionally the tenant's letter, uploaded through POST /documents (class inventory, this
    lease);
  - one line per entry item, once each, with the condition, works or a comment asked for. A
    heating request covers heating items only.

  The tenant files it themselves only with the portal (phase 4).
- **Decision.** `PUT /completions/{id}` (If-Match) accepts or refuses every line. The request
  becomes `accepted`, `refused` or `partial`, on `decided_on` (today when omitted, not before
  the request). The `EC` document (template `inventory_completion/v1`, French) is issued in
  the same transaction. It cites the EE number and the window, gives each line's entry state,
  the state asked for and the decision, and says the issued entry is not modified. It is not
  signed: it records the owner's decision.
- **Immutability.** Once decided, a request no longer changes, and none is ever deleted. A
  trigger enforces this (migration 000015). The accepted lines are the entry's state wherever
  the entry is read against an exit: the exit pre-fill (when the exit is created) and the
  comparison (always).
- **Owner reminder.** RENT-INV-001 §7 has `billing.reminders` e-mail the owner 7 days before
  each window ends. Owners have no e-mail address in Tenure (only tenants do), so this reminder
  is not sent. Instead:
  - a pending request is a lease warning, `inventory/completion-pending`, which the home lists
    as a to-do;
  - `GET /inventories/{id}/completions` gives the window end dates and which windows are open
    today, for the inventories tab.

  The e-mail waits for an owner contact address.
- **Roles.** The co-owner reads; the accountant gets 403, as for every inventory route.

**Q-115 Deposit deductions and the RD statement, slice 9 — Open (#110).** RENT-INV-001 §6 gives
the arithmetic (built and golden-tested in slice 1). It does not say where the arrears and the
regularisation come from, how a holdback is released, or how a deduction is tied to the exit.
Provisional:
- **Wear grids.**
  - `GET/POST /vetuste-grids` and `PUT /vetuste-grids/{id}` (If-Match). Each line gives a
    category, once, with a lifetime, a franchise, a yearly rate and a floor of at most
    10 000 bp. Name and source are required; none is shipped (INV-OD-08).
  - A grid is annexed with `PUT /leases/{id}/vetuste-grid` rather than `PUT /leases/{id}`:
    lease edits are draft only, and the grid may be agreed later. It can be annexed until the
    deposit is settled.
  - An RD statement keeps the grid as it was used (a snapshot).
- **Collective building.** `assets.collective_building` is now in the asset API (create and
  update).
- **Deductions.** `GET/POST /leases/{id}/deposit-deductions` and `DELETE
  /deposit-deductions/{id}`, once the exit is issued and compared with its entry. A deduction is
  either:
  - on an exit item whose result is `worse` or `missing`, once per item;
  - or on a key line `missing` at exit.

  Anything else is `inventory/deduction-unjustified`: Tenure never charges an unflagged item.
  The cost comes from a quote or invoice uploaded as class `supporting` on this lease. The
  tenant's share is `Deduct`, with the lease's grid line for the item's category. The age runs
  from the layout element's `installed_on`, or the lease start, to the exit's date. A missing
  grid line refuses the deduction (`inventory/grid-line-missing`). A key, or a lease without a
  grid, takes the whole cost.
- **First statement.** `POST /leases/{id}/deposit-settlement` (`dry_run` in the body, as the
  billing runs do), once the exit is issued with `keys_returned_on`:
  - the deposit is the lease's `deposit_cents`;
  - the arrears are what the lease's live rent calls still owe (billing, handed to the
    inventory module by `internal/app`; issued RG documents are in them);
  - in a collective building without `accounts_approved_on`, the holdback of
    `deposit.collective_holdback_bp`, rounded down;
  - otherwise, an optional regularisation not yet billed, backed by a `supporting` document of
    this lease.

  The deadline is the keys' day plus `with_deductions` months when a deduction is retained, or
  `conforming` months otherwise (INV-OD-13). The late penalty owed on the day of issue is added
  to the total: what is paid back, or, if negative, what the tenant still owes. It is issued as
  `RD` (class `restitution`, financial and lease-bound; INV-OD-11 makes it visible to the
  accountant).
- **Release.** `release: true` needs `accounts_approved_on`. It pays back the holdback, less
  the regularisation backed by its RG or `supporting` document. It is due
  `holdback_balance_months` after the approval, and it issues a second `RD` that cites the
  first.
- **Freeze.** Once the first statement exists, the deductions and the annexed grid no longer
  change. Triggers in migration 000016 also refuse any change to a statement row. One statement
  of each kind per lease.
- **Not built yet.** An uploaded exit (phase 1 path) has no `keys_returned_on`, so it cannot be
  settled in Tenure. The commissaire-de-justice half-cost (INV-OD-09) and posting a deduction as
  a charge (`charge_id`) are left for later.
- **Roles.** `GET /leases/{id}/deposit` is read by the co-owner; the accountant gets 403 and
  reads the RD documents.

**Q-116 Obligations calendar, computed base — Open (#115).** RENT-SPEC-012 lists the sources,
items, reminders and digest of the calendar. RENT-INV-001 slice 10 puts the completion windows
and deposit deadlines in it. Provisional, for a first version that only reads what Tenure
already holds:
- **Computed, not stored.** `calendar.Build(facts, from, to, today, params)` is a pure function
  with table tests and golden files. It derives each item when it is read. There is no table,
  no item entered by hand and no item marked done: an item goes away when its source changes
  (a new diagnostic, an issued RD, a revised lease).
- **Items.**
  - `diagnostic_expiry`: the latest diagnostic of each kind per asset. Its end is
    `lease.Expiry`, the same rule as the contract blockers: the earlier of the date the
    report states and the legal validity in `legal_params`.
  - `irl_revision`: the next anniversary as billing reckons it (`billing.DueRevision`), for
    an active lease.
  - `notice_end`: the end of a notice.
  - `term_end`: the end of the current term, renewed tacitly, except a mobility lease.
  - `insurance_certificate`: the lease's anniversary, a yearly reminder to ask the tenant for
    the home insurance certificate (loi 89-462 art. 7 g).
  - `completion_window`: the ten-day and heating windows of an issued entry captured in
    Tenure, while the lease runs.
  - `deposit_deadline`: the restitution deadline from the issued exit's keys date, until the
    first RD is issued.
- **Range and status.** From `from` to `to`, which default to today and today + 90 days, with
  three years at most. Past items that still call for action are always listed as `overdue`:
  an expired diagnostic, a passed deposit deadline. The other past dates are dropped.
- **Who reads.** The owner and the co-owner. The accountant gets 403, since the calendar
  carries inventory and deposit dates.
- **Not built yet** (RENT-SPEC-012, later):
  - items entered by hand: boiler, copropriété AG, taxe foncière, loans;
  - a reminder rule per item;
  - the weekly e-mail digest, which needs an owner e-mail address in Tenure (Q-114);
  - the regularisation due date;
  - the per-asset season for the heating window (INV-OD-07).

**Q-117 Phase 2 gate, inventory part — Open (#124).** RENT-INV-001 §9 slice 11 asks for « one real
lease run from entry to deposit settlement in the tool ». The roadmap's phase 2 gate runs « from
candidate to deposit settlement », and a gate is passed on real data. Provisional reading:

- **Two halves.** `e2e/flows/phase2.spec.ts` rehearses the run in a browser against a real tenure
  on every CI run: layout, entry captured and signed by hand (EE), activation, a ten-day
  completion (EC), notice, exit from the entry with the keys' date and new address (ES), the
  comparison, a wear grid, a deduction with its quote, the RD statement, and the four numbers in
  the archive. `docs/gates/phase-2-inventory.md` is the procedure and sign-off record for the
  real lease. Only the owner signs it off.
- **Scope.** That record covers the inventory and deposit part. Candidate onboarding
  (RENT-SPEC-009), arrears recovery (011) and bank reconciliation (013) are not built, so phase 2
  is not passed by it.
- **Legal checks first.** The points RENT-INV-001 lists as not checked against Légifrance are a
  prerequisite of the real run, checked or recorded as accepted.
- **What the rehearsal found** (each fixed in its own PR): a late checks refresh on S15b that
  overwrote a newer keys save (tenure-web#55); S13 showing no document number (tenure-web#57);
  `document.View` carrying no number (#122).
- **Dates.** The rehearsal runs on today in Europe/Paris, so the ten-day window is open and the
  restitution deadline is ahead. It does not wait out a real notice period.


**Q-118 Lease notices, part 12a — Open (#127).** RENT-SPEC-010 asks for the tenant's notice
computed from its reception, and for the owner's notice with its lead time, wording, attachments
and registered-letter tracking. The legal rules were written from secondary sources: Légifrance
and service-public.fr could not be reached from the session. They are dated `legal_params`
entries whose source says « à vérifier sur Légifrance », and checking them is a prerequisite of
the phase 2 gate. Provisional reading:

- **Tenant.**
  - The period runs from the day the notice is received. An unfurnished lease has 3 months. A
    furnished or mobility lease has 1 month.
  - An unfurnished lease has 1 month for a listed ground (`notice.reasons.tenant_reduced`), or
    whenever the asset is flagged in a zone tendue, even if the tenant names no ground. This is
    the reading that never overstates the tenant's debt.
  - A zone tendue ground on an asset not flagged so is accepted with a warning.
  - Tenure records the ground the tenant states, without checking the proof.
- **End date.** The lease ends on the day before the same day of the month the period later:
  received 15 March, 1 month, it ends 14 April. When that day does not exist in the end month,
  the lease ends on that month's last day (31 January, 1 month: 28 February). This is the
  shorter of the two common readings; the other ends on the same day. The rent call of the last
  month is prorated to that day, as billing already does from `end_on`.
- **Owner.**
  - Notice only for the end of a term, on an unfurnished lease (6 months before it) or a
    furnished one (3 months). A mobility lease cannot be ended by the owner.
  - The notice must be received at the latest on the term's last day plus one day, less the lead
    time, less one day: received by 30 June for a term ending 31 December. This is the stricter
    reading.
  - Later than that, the notice is refused (`lease/notice-too-late`). A letter prepared too late
    aims at the next term, renewed tacitly for the same duration.
- **Grounds.**
  - A sale needs its price; its conditions are optional.
  - A repossession needs its beneficiary: a name, an address and a relationship from
    `notice.reasons.repossession_beneficiaries`.
  - A legitimate ground needs its statement.
  - The owner must answer whether the tenant is protected (over 65 with resources under the
    ceiling, art. 15 III). « yes » is refused unless the answer is « rehousing_offered ». Tenure
    does not compute the age or the resources.
- **Letter.**
  - The CG letter, class `notice`, is generated before it is sent. It states the ground, the
    term and the last day of receipt.
  - For a sale or a repossession, it lists the attachments the owner must add: the notice of
    information of the arrêté of 13 December 2017, and for a sale the first five paragraphs of
    art. 15 II. Tenure does not reproduce these texts.
  - Tenure does not post the letter. The owner records the delivery (registered letter, bailiff,
    hand delivery), its reference, the sending date and the reception date.
- **Record.** One notice per lease, immutable, which moves the lease to `notice`.
  - The owner's notice takes its ground from the letter it names, so the recorded ground is the
    one the tenant received.
  - The tenant's letter can be uploaded as class `notice` and linked.
  - The accountant cannot read a notice, because it names a beneficiary.
  - The former notice transition with a typed end date stays, for a box lease (not under loi
    89-462) and for compatibility.
- **Not built yet.**
  - A notice withdrawn or contested.
  - The tenant leaving early with a replacement tenant.
  - Tacit renewal and renewal with re-evaluation (art. 17-2), and vacancy: part 12c.
  - The notice screen: part 12b.

**Q-119 Lease terms and vacancy, part 12c — Open (#130).** RENT-SPEC-010 asks for tacit renewal
« as dated events on the lease », and for vacancy « with its charges flagged non-recoverable and
the asset's vacancy days feeding reporting ». Provisional reading:

- **Computed, not stored.** Like the calendar (Q-116), `lease.Terms` and `lease.Vacancies` are
  pure functions read on demand. Nothing is entered by hand, and nothing is stored that could
  drift from the lease's start, term and end.
- **Terms.**
  - A term lasts `term_months`. The next term starts the day after the previous one ends, the
    same day of the month, clamped to a short month. The first term is « initial », each later
    one « tacit ».
  - An unfurnished lease (art. 10) and a furnished one (art. 25-7) renew tacitly for the same
    duration.
  - A mobility lease (art. 25-12) does not renew. Neither does a furnished lease to a student of
    the `lease_term_months.furnished_student` term, recognised by its term: tenure does not know
    whether the parties agreed to renew it.
  - A box is not under loi 89-462: its contract governs it, and tenure lists its first term only.
    Owner decision 2026-12-01 (#362): a box lease's term is free, none meaning no fixed term
    (no term is listed, the contract reads « pour une durée indéterminée », and no owner notice
    at a term end applies), and its IRL revision clause is optional, none meaning no revision
    is ever due and the contract states none (contract/v3), nor does a surety act (surety/v2).
    A listing after such a lease warns that the relocation index is missing, as a creation
    blocks. The reference, value and revision month go together. Every other kind still needs a term and a clause.
  - The list runs to the current term, or to the term in which the lease's end (`end_on`, set by
    a notice) falls; that term is cut short (`ended_early`). The next renewal is given while the
    lease renews and has no end.
  - A lease that does not renew and runs past its term with no end is flagged `beyond_term`, for
    the owner to record how it goes on.
- **Vacancy.**
  - A vacancy is a period of an asset with no lease other than a draft. It runs from the asset's
    acquisition (`acquired_on`), or else from its first lease's start, to today; the last one stays
    open while it lasts.
  - Overlapping leases count once. The vacant days are counted per calendar year, for reporting
    (RENT-SPEC-016, phase 3).
  - The dashboard never reads a day no lease covers as occupied (#352): an asset with neither an
    acquisition date nor a lease is vacant all the days of the year it shows, and one without an
    acquisition date is vacant before its first lease.
- **Charges.** `charge.Allocate` already shares the recoverable charges pro rata temporis over
  the leases covering the exercise and leaves the vacancy's share with the owner (Q-15). No charge
  is flagged by hand.
- **Not built yet.** The renewal with rent re-evaluation (loi 89-462 art. 17-2: proposal, rent
  references, phased increase, zone tendue rules) is part 12d, once its rules are checked against
  Légifrance.

**Q-120 Rent re-evaluation at renewal, part 12d — Open (#133).** RENT-SPEC-010 asks for the
« renewal with rent re-evaluation (under-valued rent procedure) » as a dated event on the lease.
The rules below are written from secondary sources: they are « à vérifier sur Légifrance avant la
barrière de la phase 2 ». Provisional reading (loi 89-462 art. 17-2):

- **Which leases.** Only an active unfurnished lease with no end set. A furnished lease has no
  such procedure. A lease under rent control (`rent_control.zone_ceiling`) is refused for now
  (`lease/reevaluation-controlled-zone`): its own rules (art. 17-2 II, the reference rent raised)
  come later.
- **The proposal.**
  - The owner proposes a new rent above the current one, with references of comparable
    dwellings nearby: `renewal.reevaluation.min_references`, or
    `min_references_large_agglomeration` when the owner declares the home is in an
    agglomeration of more than a million inhabitants (tenure does not know the list of
    agglomerations).
  - The tenant must receive the proposal at the latest `lead_months` before the term. A letter
    prepared too late aims at the next renewal, like the owner's notice (Q-118). A reception
    recorded after that day is refused.
  - The PR letter (`PR-<asset>-<YYYY>-<seq>`) states the current and proposed rents, the
    references and their mean, the cap of a zone tendue and the schedule. It says the text of
    art. 17-2 is attached: the owner attaches it. A letter not yet received is replaced by a new
    one; once received it is final.
- **Zone tendue.** On an asset flagged so, the increase is at most `tense_zone_cap_bp` of the gap
  between the references' mean (rounded down) and the current rent. The yearly decree also allows
  a share of the cost of works; that is not built, which never overstates the rent. References
  whose mean does not exceed the current rent are refused.
- **Schedule.**
  - The increase applies in `steps_short` yearly steps (thirds), or in `steps_long` (sixths) when
    the term is at least `long_term_months` or the increase exceeds `increase_threshold_bp` of the
    current rent.
  - Each step starts on an anniversary of the renewal. Each step's rent is the current rent plus
    the cumulated share rounded down to the cent, so the last step reaches the proposed rent
    exactly.
- **Answer.** The owner records the reception (date, delivery, reference), then the tenant's
  agreement or refusal on a day. A refusal, or no answer, leaves the rent as it is: the
  commission départementale de conciliation, then the judge, are not tracked yet. If no one
  refers, the lease renews at the former rent.
- **Steps applied.**
  - On an accepted proposal, `POST …/steps` adds to the lease's rent the share of each step whose
    day has come. The share is added on top of the rent as it stands, so an IRL revision since
    the letter is kept: the increase applies « sans préjudice » of the yearly revision.
  - The owner triggers it; no job applies it yet.
  - Each step is recorded on the proposal (`steps_applied`) and audited (`lease.renewal_steps`).

**Q-121 Recovery of unpaid rent, part 13a — Open (#140).** RENT-SPEC-011 asks for « a
configurable escalation path with generated letters and deadlines ». The rules below come from
secondary sources and are « à vérifier sur Légifrance avant la barrière de la phase 2 ».
Provisional reading:

- **Episode.** An episode starts on the due day of the oldest overdue rent call and lasts while
  anything is overdue. The steps done since that day belong to it; older ones stay in the
  history. A step needs something overdue on its day, which tenure records with it.
- **Next steps** and their days (`recovery.escalation`):
  - **Formal notice (mise en demeure).** It falls due `formal_notice_after_days` after the
    episode starts, after the reminder e-mail billing.reminders already sends. The MD letter
    lists the overdue calls and their total and announces the commandement de payer. It points
    to a payment plan, the FSL and the ADIL.
  - **Natural-person surety.** Each one in force (a guarantee of kind surety, not a legal
    person, valid or held) is informed `surety_notice_after_months` after the episode starts.
    This follows code civil art. 2303: the first incident of payment not regularised within the
    month. The spec's « second unpaid month » reads the same way. The IC letter states the debt.
  - **Insurer's claim (GLI or Visale).** When the lease has one, the claim falls due
    `insurance_claim_after_days` after the episode starts. That delay is a default: the
    policy's own deadline governs, and the owner records it as `deadline_on`.
  - **Commandement de payer.** It falls due `commandement_after_days` after the formal notice.
    The commissaire de justice serves it; the owner records it, with the deed uploaded if they
    wish. Its notice to each surety follows within `surety_commandement_days` (loi 89-462
    art. 24). Without it, the surety owes no late penalties.
  - **Clause résolutoire.** It may take effect `resolution_weeks` after the commandement for a
    lease whose current term began on or after `resolution_weeks_from` (loi 2023-668, which
    applies to leases concluded or renewed after it, Cass. avis 13 June 2024). For an older term
    the delay is `former_resolution_months`. The court step falls due the day after.
- **Defaults are the owner's to change.** The formal notice, commandement and claim delays are
  defaults with no legal basis. A per-owner setting comes later; until then they are
  parameters.
- **Not built yet:**
  - payment plans that suspend the escalation (part 13b) and the screen (part 13c);
  - the CCAPEX notice a commandement may require;
  - the prefect's notice before an eviction hearing;
  - late penalties: none are computed.

**Q-122 Payment plans, part 13b — Open (#142).** RENT-SPEC-011 asks for « agreed instalments
recorded and matched; the plan suspends escalation while respected ». Provisional reading:

- **What a plan covers.**
  - A plan agreed on a day covers every rent call overdue on that day and their whole debt.
  - The instalments must add up to that debt, on strictly increasing days from the agreement
    on, at most `recovery.plan.max_instalments` of them.
  - The signed agreement can be attached as an uploaded document of class recovery.
- **How payments are matched.** Payments keep matching rent calls, as today (Q-60). The plan
  does not take payments of its own: what the covered calls received since is the debt less
  what they still owe. The plan is checked against that.
- **Status, computed on read, never stored:**
  - *completed* once the covered calls are paid;
  - *broken* (instalment_late) when the payments fall short of the instalments past their day
    plus `grace_days`;
  - *broken* (current_rent_unpaid) when a call the plan does not cover is overdue past the same
    grace;
  - *respected* otherwise;
  - *cancelled* once the owner cancels it.

  A broken plan can recover if the tenant catches up. This is the conservative reading: tenure
  never declares a debt beyond the calls.
- **Effect on the recovery.** While a plan is respected, the recovery calls for no step
  (`suspended`). Broken or cancelled, the escalation resumes from the episode as before.
- **One plan in force.** A new plan is refused while the latest one is respected.
- **Not built yet:**
  - a plan set by the judge (art. 24 V, up to three years), which an owner records like any
    other for now;
  - the plan as a letter of its own.

**Q-123 Bank statement import, part 14a — Open (#145).** RENT-SPEC-013 asks for « CSV or OFX
per account ». Provisional reading:

- **Accounts.** A bank account is a label and, to tell accounts apart, the last four characters
  of its IBAN. tenure never stores a full IBAN or any bank credential; open banking is phase 4.
- **Statements.**
  - A statement is uploaded through POST /documents like any file: scanned, sniffed (CSV or OFX
    by extension) and archived.
  - It is then imported into an account. OFX version 1 (SGML, leaf tags unclosed) and 2 (XML)
    are read from their STMTTRN elements. A CSV is read with its mapping, like the syndic
    import (Q-77):
    - a delimiter and a decimal point;
    - a date column and Go layout, `02/01/2006` by default;
    - a signed amount, or a debit and a credit column;
    - a label and a reference.
  - The text is UTF-8, or else Windows-1252.
  - A row with neither a date nor an amount is skipped, as a balance or title line. Any other
    row that cannot be read refuses the whole statement: nothing is half imported.
- **Deduplication.**
  - A line is keyed by the bank's own id (OFX FITID). Failing that, it is keyed by a hash of its
    day, amount and normalised label, plus its rank among identical lines of the same
    statement.
  - Re-importing a statement, or one that overlaps it, adds only the new lines.
  - Two identical lines in two different statements, without a FITID, would be taken as one.
    This is the conservative reading: never a debt counted twice.
- **Lines.**
  - A credit is positive and a debit negative.
  - A line is unmatched, matched (part 14b) or ignored. The owner can ignore an unmatched line
    with a note, for example a transfer between their own accounts or a fee, and can reopen it.
  - A line still unmatched `bank.reconciliation.unmatched_alert_days` after its booking day is
    flagged `stale`, for the dashboard.
- **Not built yet:**
  - the matching of lines to rent calls, payments and charges (part 14b);
  - the screen (part 14c);
  - deleting an import made by mistake.

**Q-124 Matching bank credits to rent, part 14b — Open (#147).** RENT-SPEC-013 asks for credits
« matched automatically leaving only exceptions », by « amount and tenant reference, then
amount and period, then manual », with CAF/APL and third-party payers. Provisional reading:

- **Rules**, strongest first. Each rent call is suggested once.
  1. **reference**: the call's number (AL-…) appears in the label or reference, and the line's
     amount is exactly what the call still owes. tenure has no other tenant reference.
  2. **name_amount**: every word of a tenant's name with at least `min_name_length` letters
     appears in the label, and the amount is exactly what the call owes. Accents, case and
     hyphens are folded first. One of a lease's tenants is enough.
  3. **allowance**: the label holds a keyword of `allowance_keywords` (CAF, APL, MSA, …) and
     names a tenant. The amount can be less than what the call owes, because the allowance
     pays a part of the rent; the payment is recorded with method caf.
  4. **amount_period**: the amount is exactly what the call owes, and the line was booked
     within `window_days` of the call's due day.
- **Sure.** A line is matched without asking only when its first suggestion follows a rule
  other than amount_period, and no other lease has a suggestion on the same rule. Everything
  else stays for the owner: one tenant's name on two leases, or an amount alone. Lines are
  matched automatically oldest first, each against the open calls the earlier lines left.
- **Matching.**
  - The owner splits a credit across one or more leases (a parent paying, a shared transfer),
    and the parts add up to exactly the line's amount.
  - Each part becomes a payment of its lease: dated the line's day, referenced by its label,
    and naming the line in `bank_line_id`. It is applied to the lease's oldest unpaid rent
    calls, as for a payment entered by hand (Q-60).
  - The line becomes matched.
  - A credit worth more than the calls owe leaves the surplus unapplied on the payment, where
    the payments screen shows it.
- **A payment already recorded** (#256, found on the test install). The owner may enter a rent
  by hand and import the statement later. The credit then has no rent call to pay, and matching
  it would record the rent twice. Instead, it is linked:
  - suggested: the payments that name no bank line, of at most the credit's amount, paid within
    `window_days` of the line's day; the exact amount first, then the nearest day;
  - the linked payments add up to exactly the credit. They now name the line, nothing else of
    them changes (their matches, receipts and journal entries stay), and the line becomes
    matched;
  - a payment names one line at most. Linking is never automatic: an amount and a date alone
    are not sure enough.
- **Not built yet:**
  - debits matched to charges (part 14c);
  - undoing a match (for now, edit the payment while no receipt covers it);
  - the screen (part 14d).

**Q-125 Bank debits matched to charges, part 14c — Open (#149).** RENT-SPEC-013 asks for
« outgoing lines matched to charges (syndic calls, taxe foncière, insurance, contractors) so the
charges ledger is bank-backed ». Provisional reading:

- **Suggestions**, charged within `bank.charges.window_days` of the debit:
  1. **statement**: every unpaid charge of one asset and one day whose total is the debit,
     when there are two or more. This is how a syndic call imported from its statement looks
     (Q-77).
  2. **amount_date**: each single unpaid charge of the debit's amount.

  « Unpaid » means a charge that is confirmed and that no bank line has paid yet; a paid_on
  typed by hand does not count. There is no subset search beyond the whole statement, so no
  guess at which part of a syndic call was paid.
- **Matching.**
  - The owner picks the charges. They must be confirmed, paid by no other line, and add up to
    exactly the debit.
  - Each one is then paid on the line's day and names it (`charges.bank_line_id`). A charge is
    paid by one line at most; a line may pay several charges.
  - The line becomes matched, and each charge gets its own audit event.
- **Not automatic.** Debits are never matched without the owner. A charge is the owner's own
  record, and a wrong match would hide an unpaid bill.
- **Not built yet:**
  - creating the charge from a debit that has none (create the charge, then match it);
  - undoing a match;
  - the screen (part 14d).


**Q-126 Loans and line 250, part 15a — Open (#154).** RENT-SPEC-014 asks for « principal, rate,
start, amortisation table imported or computed; yearly interest and insurance go to RENT-SPEC-004
line 250 automatically ». Provisional reading:

- **A loan finances one asset.** It carries a label, a lender, the principal, the rate when it
  is known, the term, the first due day and the insurance per instalment. The bank's offer or
  table may be attached (`document_id`), and the tax summary lists it among its supporting
  documents.
- **A computed table** is a fixed rate repaid in constant monthly instalments:
  - The rate is nominal and annual, stored in parts per million (3.45 % is 34 500), so no float
    is involved. The monthly rate is that rate divided by twelve (taux proportionnel), which is
    how French banks compute a monthly instalment.
  - The constant instalment P·r / (1 − (1 + r)^−n) is computed exactly and rounded to the cent
    half-up.
  - Each month's interest is the balance times the monthly rate, to the cent half-up; the
    principal is the rest of the instalment.
  - The last instalment repays the balance, so the principal always adds up. A zero rate repays
    the principal in equal parts, with the remainder on the last instalment.
  - The due day is kept from month to month, clamped to the month's last day.
- **A typed-in table** is the bank's, for any other loan: variable rate, deferral, progressive
  instalments, quarterly instalments. It is checked, not recomputed:
  - from 1 to 600 instalments, on strictly increasing days;
  - no negative amount, and no instalment repaying more than the balance;
  - the principal adds up exactly.

  The term and the first due day are read from the table.
- **Editing** replaces the terms and the whole table (`PUT`, If-Match). A tax summary already
  issued keeps the figures it was issued with.
- **Line 250.** Each instalment due in the income year counts on its due day:
  - its interest as a `loan_interest` charge and its insurance as a `loan_insurance` one, both
    on line 250;
  - split between the asset's owners like any charge;
  - its sources are `loan:<loan>:<seq>` and `loan:<loan>:<seq>:insurance`.

  This is a cash basis that assumes a debited instalment is paid on its due day.
- **No double count.** On an asset whose loan has an instalment due in the year:
  - a `loan_interest` charge typed by hand and paid that year is set aside and flagged
    `superseded_by_loan`;
  - so is a `loan_insurance` charge, but only when an instalment of the year carries insurance.
    Borrower insurance taken apart from the bank stays.

  This may understate a deduction when an asset has two loans and only one is recorded. That is
  the conservative direction, and the flag shows the owner which charges were set aside.
- **A loan without an uploaded table** is flagged `missing_document`, one flag per instalment
  and per part, like any charge without its proof.
- **Not built yet:**
  - the loan fees (dossier, guarantee), which stay charges typed by hand;
  - a loan taken by one co-owner only, which is split by the asset's shares for now;
  - loan instalments on the obligations calendar;
  - the ledger and the period lock (part 15b);
  - the exports (part 15c);
  - the screen (part 15d).

**Q-127 The owner's journal and the period lock, part 15b — Open (#156).** RENT-SPEC-014 asks for
« every payment, charge and deposit movement as a double-entry line per owner, deposits as
liabilities; period lock after the tax summary is issued ». Provisional reading:

- **Computed, not stored.** The journal is posted on demand from the movements already
  recorded, like the calendar (Q-116). It cannot drift from them, and the period lock is what
  makes a closed year's journal stable.
- **Cash basis**, the tax summary's: a movement is posted on the day the money moved. Rent
  calls are not posted. A receivables journal (rent called, then paid) would need the calls'
  cancellations and reissues posted too, and is left for when an accountant asks for it.
- **The chart of accounts lives in `legal_params`** (`ledger.chart`). It holds the accounts by
  role and the account of each charge category, numbered after the plan comptable général. It
  is a management choice for the owner's accountant to confirm, not a legal value. A charge
  whose category the chart does not map refuses the journal (`ledger/chart-incomplete`), so
  nothing is posted to no account.
- **Entries**, each balanced:
  - **A payment**: debit the bank. Credit rent with the rent it paid, and the provisions
    account with the provisions and regularisation it paid. The split is the tax summary's
    (Q-65), so the rent account is line 211's figure. Credit the tenants' advances with what
    is unapplied.
  - **A confirmed charge paid**: credit the bank.
    - Its recoverable part is debited to the provisions account. It is to be recovered from the
      tenants, so that account's balance is the regularisation still to come.
    - The rest is debited to its category's account.
    - An income category (an expense reimbursed by the tenant, an indemnity) is money
      received: debit the bank and credit the category's account.
  - **A loan instalment**: debit the loan with the principal, plus the interest and the
    borrower insurance; credit the bank.
  - **A deposit received**: debit the bank and credit the deposits account, a liability. It is
    dated on the guarantee's `valid_from`, or else the lease's start, for a lease past its
    draft.
  - **A deposit statement (RD)**:
    - debit the deposit it releases and the late penalty;
    - credit rent with the arrears kept, the provisions with the regularisation kept, and other
      income with the deductions;
    - credit the bank with what is paid back, assumed paid on the statement's day;
    - when the balance is negative, debit the tenants' account with what the tenant still owes.
- **`GET /ledger?year=`** returns the year's entries, the movements of each account, and
  whether the year is closed.
- **The period lock.** Once a year's tax summary is issued (an issued summary is final), the year is closed. A
  database trigger refuses any write that would change what the summary was computed from, on
  every path, the bank matching and the jobs included:
  - a payment's day, amount or lease, a payment created or deleted, and its matches, when the
    payment is dated in the closed year;
  - a charge's day paid, amount, recoverable part, category, asset or status, on either side of
    the change;
  - a loan instalment due in the closed year.

  The refusal is SQLSTATE TL001, turned into a 409 `ledger/period-locked`. Attaching an
  invoice to a closed charge stays possible: it changes no figure. A rent call paid in a
  closed year can no longer be cancelled and reissued, since its matches would move.
- **Not locked:** deposits and statements, which the tax summary does not read; a statement is
  already immutable.
- **Not built yet:**
  - opening balances carried from one year to the next;
  - the loan's disbursement and the asset's purchase;
  - a correction posted in the next year to undo a closed figure (today it is refused);
  - the exports: ledger CSV, year-end pack and FEC (part 15c);
  - the screen (part 15d).

**Q-128 Year-end exports, part 15c — Open (#158).** RENT-SPEC-014 asks for a « year-end pack
(ledger CSV, 2044 figures, supporting documents index) and FEC format ». Provisional reading:

- **Three exports of a calendar year.** Each one needs a recent multi-factor login, like every
  export, and is audited (`ledger.export`, with its kind and digest):
  - `GET /ledger/journal.csv`: one row per line of each entry, numbered, in cents like every CSV
    of the tool, with the entry's supporting document.
  - `GET /ledger/fec.txt`: the fichier des écritures comptables.
  - `GET /ledger/pack.zip`: the year-end pack.
- **The FEC** has the eighteen fields of LPF art. A47 A-1:
  - one header line, then tab-separated fields;
  - encoded in ISO 8859-15; a typographic apostrophe is written plainly;
  - dates as AAAAMMJJ, amounts with a decimal comma;
  - one continuous sequence of entry numbers, the piece being the movement's source;
  - no auxiliary account (tenants are not followed one by one) and no foreign currency.

  It is produced **only for a closed year**: a FEC holds validated entries, and an entry is
  validated on the day the year's tax summary was issued. An open year is a 409
  `ledger/year-open`. The file is named `FEC<year>1231.txt`; the article puts the SIREN first,
  and a private owner has none. An SCI's SIREN comes with the SCI entity (RENT-SPEC-019).
- **The pack** is a ZIP whose files are all dated the closing day, so a closed year always packs
  to the same bytes. It holds:
  - the journal and the balances;
  - for a closed year, the FEC and the 2044 lines of the issued summary, regenerated from its
    stored figures;
  - the index of the supporting documents (charges' invoices, loans' tables, RD statements,
    the tax summary PDF and CSV), each with its digest and the movements it supports;
  - a LISEZMOI that says what the pack holds and, for an open year, that its figures may still
    change.

  The documents themselves are not copied in: the archive's ZIP export downloads them, and
  the index gives their digests.
- **Not built yet:** rent receipts in the index, auxiliary accounts per tenant, the screen (part
  15d).

**Q-129 The dashboard, part 16a — Open (#161).** RENT-SPEC-016 asks for yields, vacancy, aged
arrears, charges against provisions, cash, the year to date against the previous year and a tax
estimate, « the same figures the tax summary uses, never recomputed separately ». Provisional
reading:

- **One source: the owner's journal** (Q-127). It is on a cash basis and splits each payment as
  the tax summary does (Q-65). Each entry now carries its asset:
  - a lease's principal asset for a payment, a deposit or a statement;
  - the charge's asset;
  - the loan's asset for an instalment.

  An entry tied to no asset counts in the portfolio only.
- **Per asset**, over the year up to the as-of day (today, or the year's end):
  - rent: the rent account's credits;
  - other income: the rest of class 7;
  - expenses: class 6, loan interest among them, the principal repaid excluded;
  - net: income − expenses.
- **Yields** are the rent (gross) and the net (net) over the acquisition price, in basis points,
  for a year's worth:
  - annualised over the days elapsed while the year runs;
  - over the days held when the asset was bought during the year;
  - none without a price.

  The price is the asset's own, not reduced by a co-owner's share.
- **Days**: the days the asset was held in the year, its vacant days (`lease.Vacancies`, Q-119)
  and the rest occupied.
- **Charges against provisions**: the provisions the tenants paid (payments to the provisions
  account) against the recoverable charges the owner paid (charges' debits to it). The
  difference is the regularisation to come.
- **Arrears** are each lease's overdue calls as of today, aged by days past their due day into
  the buckets of the parameter `dashboard.aging` (30, 60, 90, then more).
- **Portfolio**:
  - the same figures summed;
  - by month, the bank's movements in and out and the income and expenses;
  - the year to date against the same days of the previous year (1 January to the same day,
    clamped to the month's end).
- **The tax estimate** is the year's summary computed as a draft, not stored, for the scope's
  owner, with both regimes and the lower one. A year whose 2044 map is not yet published has
  none (`available: false`, `reason: tax/line-map-missing`): a guess at next year's lines would
  overstate or understate a deduction.
- **`GET /dashboard/assets.csv`**, one row per asset and then the portfolio, is an export: it
  needs a recent strong sign-in and is audited (`dashboard.export`).
- **Not built yet:**
  - next obligations per asset (the screen reads `GET /calendar?asset_id`);
  - the yield on a co-owner's share;
  - a trailing twelve months;
  - the screen (part 16b).

**Q-130 Maintenance and incidents, part 17a — Open (#164); the treatment of works resolved (#170).** RENT-SPEC-015 tracks tenant
requests and owner works from report to invoice, « the invoice creates the Charge with category
repair (deductible) or improvement (not deductible, capitalised) ». Provisional reading:

- **Contractors** are a per-owner directory (name, trade, e-mail, phone, notes), changed with
  If-Match, never deleted: an incident keeps the contractor it named.
- **An incident** is on one asset, optionally under one of its leases. It records:
  - who reported it (`tenant`, or `owner` for works the owner starts) and how (`email`,
    `phone`, `letter`, `portal`, `visit`);
  - the reporter's name, a title, a description and an urgency (`low`, `normal`, `urgent`);
  - photos uploaded beforehand as documents of the scope.

  Its report changes while the works are not done (new, quoted, scheduled); not its asset.
- **The cycle**, one transition at a time with If-Match, each audited:
  - new → quoted (`quote`: a contractor and the quote's amount, optionally its document);
  - new or quoted → scheduled (`schedule`: the day of the works, a contractor);
  - quoted again, or rescheduled, before the works are done;
  - scheduled → done (`done`: the day they ended, not before the report);
  - done → invoiced (`invoice`: the amount, the treatment, optionally the invoice and the day it
    was paid);
  - new, quoted or scheduled → cancelled (`cancel`, an optional reason).

  Any other move is a 409 `maintenance/transition`.
- **A repair's invoice** creates a confirmed charge of category `repairs`, source `invoice`:
  its amount, charged on the day the works were done, paid on the day given, the invoice as its
  document, in the same transaction. It is therefore deductible on line 224, matched to its bank
  debit like any charge, and refused in a closed year (Q-127).
- **The invoice's treatment** (resolved, #170) follows line 224 of the 2044, « dépenses de
  réparation, d'entretien et d'amélioration » (CGI art. 31, I-1° b):
  - `repair` (repair or upkeep): a deductible repairs charge;
  - `improvement`: a deductible repairs charge when the asset's kind is a dwelling, as the
    parameter `tax.improvement_deductible` lists (house, apartment); for other premises (a
    box) it is not deductible and is capitalised;
  - `construction` (construction, reconstruction, enlargement): never deductible, capitalised.

  Part 17a first capitalised every improvement. That understated the owner's deduction on a
  dwelling, and is corrected.
- **Capitalised works** create no charge. When paid, the journal posts them to a fixed-asset
  account against the bank: construction to `ledger.capitalised_construction` (213100), an
  improvement to `ledger.capitalised` (213500). Under revenus fonciers there is neither fixed
  asset nor depreciation for tax: these accounts are a management classification, useful for a
  future capital gain. They take their full meaning in furnished letting under the réel (BIC),
  which Tenure does not compute.
- **A box let with a dwelling** (resolved, #178) is a question of law before accounting:
  - in the same lease, for the same tenant, it is the dwelling's annex and follows its regime:
    its improvement is deductible like the dwelling's;
  - under a lease of its own, or not let, it is premises on their own: its improvement is
    capitalised.

  Tenure reads it from the leases (`lease_assets`): the other assets of the lease that covers
  the box on the day the works were done. The accountant only confirms each case's treatment.
- **To the accountant**, as closed questions with the default retained until answered, for the
  furnished réel regime (part 18, Q-132):
  - the threshold under which an expense is a charge: do you validate 500 € HT per item?
  - the split by components: do you validate the default grid of Q-132?
- **Not built yet:**
  - depreciation of improvements (the micro and réel regimes of a private landlord do not
    depreciate; an SCI at IS would);
  - the tenant reporting through the portal (RENT-SPEC-017).

**Q-131 Recurring maintenance on the calendar, part 17b — Open (#166); the chimney rhythm resolved (#172).** RENT-SPEC-015 links
« recurring contracts (boiler, chimney) » to the obligations calendar. Provisional reading:

- **A maintenance contract** is on one asset: a kind (`boiler`, `chimney`, `other`), a title,
  optionally a contractor and the signed contract, an interval in months, who must have it done
  (`tenant` or `owner`), the day the first visit is due, and optionally an end.
- **The legal rhythm** lives in the parameter `maintenance.recurring`, by kind:
  - boiler: every 12 months, by the occupant (décret n° 2009-649, arrêté du 15 septembre 2009;
    décret n° 87-712, menues réparations);
  - chimney, by the occupant, at the rhythm of its fuel (resolved, #172), from the parameter
    `maintenance.chimney`: every 12 months by default and for gas, every 6 months for wood,
    pellets and oil. The national floor is one sweeping a year (décret n° 2023-641, in force
    1 October 2023); the règlement sanitaire départemental may ask for more, often twice a year
    for solid or liquid fuels. Six months for those is the cautious reading the owner chose: a
    reminder is never late. A chimney contract requires its fuel. A contract recorded before
    keeps its interval and gives its fuel when next changed. The 6 months of
    `maintenance.recurring` for a chimney, seeded first, are no longer read (who is responsible
    still is).

  For these two kinds the interval and who is responsible default to the parameter, and a longer
  interval is refused; a shorter one is allowed. That is the override per asset: where the
  département asks more (to check with the préfecture or a local sweep), the owner sets a
  shorter interval on the contract. `other` has no legal rhythm: both are required.
- **Who is responsible** is shown, not enforced: the owner tracks a tenant's obligation (and
  asks for the certificate) as well as their own.
- **A visit** records the day it was done (not in the future), the certificate as a document
  and notes. It is never changed or deleted: the certificate is evidence. The next visit is due
  its interval after the latest one, on the same day of the month or the month's last day; with
  no visit, on the first due day.
- **The calendar** shows each contract's next visit as `maintenance_due`, with the contract, its
  kind and who is responsible; it stays listed, overdue, until a visit is recorded. A contract
  ended before its next visit shows none.
- **Not built yet:**
  - e-mailing the tenant a reminder and asking for the certificate;
  - the cost of a contract as a charge (the owner records the invoice as a charge, as today);
  - the screen (part 17c).

**Q-132 Furnished letting under the réel regime (LMNP), part 18 — Open (#178).** RENT-SPEC-019
asks for « LMNP: BIC micro or réel, amortisation of the asset and furniture, 2031/2033
figures ». Today a furnished asset gives its gross receipts only (OD-01), and its charges are
set aside. Each point below states the default Tenure retains until the accountant answers; the
question put to them is closed (« do you validate X? »). None is a value in code: each default
is a parameter in `legal_params`, or a setting per asset that the owner changes, traced.

- **Regime per owner and year:** micro-BIC or réel.
  - Micro-BIC applies the abatement and the receipts threshold of `legal_params` to the gross
    receipts, as today.
  - The réel computes the result below.
  - The estimate of both, as the tax screen does for revenus fonciers, is shown.
- **Expense or fixed asset** (default, to validate):
  - **Nature decides first.** Upkeep or repair is an expense. Improvement, or an extension of
    the useful life, is a fixed asset. The kinds of works of Q-130 carry over: repair is an
    expense; improvement and construction are fixed assets.
  - **Then the amount.** Small equipment and furniture under the threshold (default 500 € HT
    per item, the administrative tolerance) are expensed. The threshold is a parameter.
  - **Manual override.** The owner may force an expense or a fixed asset on any line. The
    override and its reason are traced in the audit trail.
- **The component grid per asset** (default, to validate). Each line has a share of the
  depreciable cost and a duration; the land is not depreciated. Defaults, a parameter:

  | Component | Share | Duration |
  | --- | --- | --- |
  | land | 15 % | none |
  | structure | 40 % | 50 years |
  | roof | 10 % | 25 years |
  | façade | 10 % | 25 years |
  | technical installations | 15 % | 20 years |
  | fittings | 10 % | 15 years |

  Furniture is not a share of the purchase: each item is its own line, with its cost and a
  duration (default 7 years; under the threshold it is expensed).
  - The grid is dated and versioned: a change makes a new version from a date.
  - The version used by a filed declaration is frozen and never changes. A later change applies
    from its date only.
- **Depreciation**, straight-line, prorata temporis by days:
  - from the day the asset is first let furnished, not from the purchase;
  - for furniture and works, from the day they are put in service.
- **Acquisition costs** (notary, agency, default to validate): capitalised and spread over the
  components by share, never expensed in year one. This never overstates the first year's
  deduction. Expensing them is an option per asset, traced.
- **The cap (CGI art. 39 C, II).** Depreciation deducted in a year may not exceed the receipts
  less the other charges. The excess is not lost: it is carried forward without time limit
  (amortissements réputés différés) and deducted first in a later year with room.
- **Out of scope until asked:** the reinstatement of depreciation in the capital gain on sale
  (loi de finances 2025), the 2031 and 2033 forms themselves (Tenure gives their figures), VAT,
  the furnished-letting professional status (LMP), and the SCI side of RENT-SPEC-019.
- **Built in 18b** (#180), module `bic`:
  - **The grid of an asset** is versioned: each `PUT /assets/{id}/bic-grid` records the next
    version (If-Match: the version read, 0 for the first). A version is never changed, and a
    change after the first needs its reason. The basis is the price plus the acquisition costs,
    unless they are expensed (an option per version). While none is recorded, `GET` proposes the
    default: the lines of `bic.components`, the asset's acquisition price, the start of its first
    furnished or mobility lease, and the costs as `bic.acquisition_costs` says.
  - **Furniture and works** (`/assets/{id}/fixed-assets`, `/fixed-assets/{id}`):
    - each item has a cost, a day put in service, months and, for works, their nature;
    - works of repair are an expense; improvement and construction works are fixed assets
      whatever their cost;
    - the threshold `bic.small_equipment` applies to furniture only;
    - furniture takes `bic.furniture`'s months unless given;
    - a treatment forced against the rule needs its reason, and the audit trail keeps it;
    - an item disposed of stops on that day.
  - **The pure engine `bic.Depreciation`**:
    - the basis is spread over the lines by share, to the cent half-up, the last line taking
      what rounding leaves;
    - each line is depreciated straight-line by days: the accumulated amount at a year's end is
      the base times the days elapsed over the days of life, to the cent half-up, so the year is
      the difference and the last day closes the line;
    - a line of 0 months is not depreciated.

    `GET /assets/{id}/depreciation?year=` gives the rows, their total and the cost of the items
    expensed that year. Golden files under `testdata/golden/<year>/bic/`.
  - **Freezing** (built in 18d): a version a declaration used is frozen, and a frozen grid takes
    no new version (409 `bic/grid-frozen`). Revising the plan over the remaining life is not built:
    the change is refused rather than recomputing years already declared.
- **Built in 18c** (#182): `GET /bic/result?year=`, for the scope's owner, their share of each
  asset applied, on a cash basis like the journal (Q-127):
  - **Receipts:** rent, provisions and regularisation paid, the income categories of charges, and
    what a deposit statement kept (arrears, regularisation, deductions).
  - **Charges:**
    - the other charges paid, the recoverable part included, since the provisions are receipts;
    - the penalty of a statement;
    - the loan interest and insurance;
    - the furniture expensed.

    Works expensed are recorded as charges, not added a second time.
  - **The cap (CGI art. 39 C, II)** applies to the owner's activity as a whole. The
    depreciation available is the year's plus what earlier years carried. It is deducted up to
    receipts less the other charges, and the rest is carried without time limit. The years are
    chained from the first one in service, so the carry reaches the year asked. A deficit can
    only come from the other charges; carrying it to later years is not built.
  - **Micro-BIC** (`bic.micro`: abatement 50 %, minimum 305 €, receipts up to 77 700 €, 83 600 € from the revenue of 2026, Q-134) is
    computed beside, and the lower regime is named. The chain assumes the réel every year: a year
    under the micro carries no depreciation, and choosing the regime per year is not built.
  - The pure `bic.Results`, with golden files under `testdata/golden/<year>/bicresult/`.
- **Built in 18d** (#184): the declaration of a year.
  - `POST /bic/declarations` (step_up, audited) issues a year under the regime chosen. Its
    figures are stored as they are, by asset too, with the grid versions they used, which are
    frozen. A year is declared once (409 `bic/declared`), after the years before it (409
    `bic/declaration-order`). The micro is open up to its receipts threshold (422
    `bic/micro-closed`).
  - **The chain** takes a declared year as stored: its carry and its open deficits go on. Years
    not declared are computed under the réel.
  - **A micro year** carries no depreciation of its own and passes the earlier carry on; the
    open deficits are not used on it, the cautious reading, and keep ageing.
  - **Deficits** of the réel (from the charges only) are carried on later réel results, the
    oldest first, for the years of `bic.deficit_years` (10, CGI art. 156, I-1° ter). The taxable
    result is the réel result less the deficits used, never below zero.
  - **The 2033 forms:** the declaration gives their figures by nature (receipts, charges,
    depreciation deducted, carry, result, deficits). The 2033 line numbers stay out of the code
    until the accountant validates the mapping; it will then be a parameter, as the 2044 map is
    (Q-21). Do you validate placing receipts, charges, depreciation and the deferred
    depreciation on the 2033-B, 2033-C and 2033-D as your firm does?
- **Slices:**
  - 18a: this reading, and a box annexed to a dwelling's lease follows it (Q-130);
  - 18b: the grid, the furniture and the pure depreciation engine, with golden files;
  - 18c: the BIC result (receipts, charges, capped depreciation and its carry-forward, the
    micro-BIC comparison);
  - 18d: the regime chosen per year, the declaration issued (its figures stored, the grid
    versions frozen), deficits carried, the 2033 figures by nature;
  - 18e: the screen.

**Q-133 SCI at the income tax, its associates and the associate's 2044, part 19 — Open (#188, #190, #192, #194, #196).**
RENT-SPEC-019 asks for « SCI: entity with associates and shares; income allocated per associate
for 2044/2072; entity-level ledger and FEC », and for reporting that consolidates per person
when one person is a private owner, an SCI associate and an LMNP owner at once. Today an owner
is a person (`owners.socrate_sub`), and co-ownership of an asset is a share between owners.
Each point below states the default Tenure retains until the accountant answers, as a closed
question (« do you validate X? »). None is a value in code: a rule is a parameter in
`legal_params`, or a setting of the SCI that the manager changes, traced.

- **Scope: the SCI at the income tax only** (transparent, CGI art. 8). An SCI under corporate
  tax (IS) is refused, never computed as if it were transparent: it needs a balance sheet,
  depreciation and the 2065, which are out of scope.
- **The SCI is an owner scope of its own**, so its assets, leases, rent calls, charges, loans,
  journal and FEC are the existing ones, isolated by RLS like any owner's. Default, to validate:
  - an owner has a kind: `person` (today's rows) or `sci`, with its legal form, SIREN and
    the day its tax regime starts;
  - an SCI has no Socrate subject: no one logs in as the SCI. It is created by a person, who
    becomes its first manager (gérant);
  - a manager holds a new grant role `manager`, with the rights of the scope's owner (writes,
    step-up actions, grants); an SCI keeps at least one live manager. Co-owner and accountant
    grants work as today;
  - `X-Owner-Scope` selects the SCI, as it selects a granted scope today.
- **Associates and their holdings** (default, to validate):
  - the SCI's register lists its associates: a Tenure person (an owner of kind `person`,
    linked) or a name only (someone who does not use Tenure);
  - the share capital is a number of parts; each holding is dated. A transfer, a gift or a
    succession closes one holding and opens another on its day; a holding is never edited
    after a 2072 has used it;
  - full ownership only. Dismembered parts (usufruct and bare ownership) are refused until
    asked.
- **The 2072, computed at the entity level:**
  - the result of the year is computed with the rules of the 2044 réel (`tax.Lines`), from the
    SCI's own receipts, charges and loan interest. The micro-foncier does not exist at the
    entity level;
  - the result, a profit or a deficit, is split between the associates by the parts they hold on
    31 December (default, to validate). A split prorata temporis agreed between associates is
    not opposable to the administration, so it is not offered. The intermediate result of
    CGI art. 93 B on a transfer is not built;
  - the split is by largest remainder, the shared rounding helper of co-ownership (Q-14), ties
    to the earlier associate in register order, so the shares add up to the result (built in 19c:
    the plan's « the last associate takes what rounding leaves » gave one associate every cent);
  - the 2072 of a year is issued once, behind the step-up, stored and immutable, like the tax
    summary. Its figures go to the form's lines through `legal_params`, never through numbers
    in code.
  - An SCI with furnished receipts in the year (a furnished or mobility lease): the 2072 is
    refused (409) rather than computed. A commercial activity may make the SCI liable to the
    IS; the accountant decides.
- **The associate's side** (default, to validate):
  - an associate who uses Tenure reads, in their own scope, the share of each issued 2072 that
    names them. Read-only: RLS lets an associate read the allocation rows that carry their
    owner id, and nothing else of the SCI;
  - their tax summary adds that share to their own revenus fonciers, on the lines of
    `legal_params`. The deficit it carries follows their own deficit rules (the global income
    cap, the carry-forward);
  - micro-foncier: open to an associate only if they also let a property unfurnished directly,
    and if their gross receipts, their own plus their SCI shares, stay under the threshold of
    `legal_params`. An associate who holds SCI parts only is on the réel;
  - the interest of a loan the associate took personally to buy their parts is deductible on
    their own 2044. It is recorded as a loan of the associate, of kind `parts`, not in the SCI.
- **Consolidation per person:** the dashboard of a person adds their SCI shares (the issued
  2072s) and their LMNP result to their own figures, each line saying where it comes from. A
  share not yet issued is shown as an estimate, never added to a declared total.
- **Out of scope until asked:** the SCI at the IS, dismembered parts, CGI art. 93 B, the
  capital gain on the sale of parts or of an SCI asset, the SCI's general meeting and accounts
  approval, and the 2072 form itself (Tenure gives its figures).
- **Slices:**
  - 19b: SCI scopes and the `manager` role, the register of associates and dated holdings;
  - 19c: the 2072 (the entity result, the split on 31 December, issued and stored);
  - 19d: the associate's side (their shares in their tax summary, the micro rule);
  - 19e: the loan of kind `parts` and the consolidation per person;
  - 19f: the screens.
- **Built in 19b** (#190):
  - **The SCI scope.** `POST /entities` (step_up) creates an owner of kind `sci`, with no Socrate
    subject, its SIREN (nine digits), its tax regime (`ir` only: `is` answers 422
    `entity/is-unsupported`), the day the regime starts and its capital in parts. The same
    transaction records a `manager` grant to its creator, and both events go to the SCI's own
    audit chain. `GET/PUT /entity` reads and changes the profile in the SCI's scope (409
    `entity/not-sci` in a person's). The capital does not change there: an increase or a
    reduction of capital is not built.
  - **The manager.** In the database `tenure_scope_role` answers `owner` for a live manager grant
    on an SCI, so every existing policy applies as is; `/me` lists the scope with `kind: sci`,
    `role: owner`, `manager: true`. A manager is appointed by `POST /grants` in the SCI's scope
    only (422 `grant/manager-sci-only` elsewhere). Nobody revokes their own grant (422
    `grant/self-revoke`): another manager does, so the revocation's event is recorded by
    someone who keeps access. Two revocations at once cannot remove the last manager (409
    `grant/last-manager`, the live manager grants locked). While an SCI has no grant at all,
    its creator is its owner: that is the founding transaction only.
  - **The register** (module `sci`): `GET /associates?on=` gives the capital, the parts held on
    the day (today in Europe/Paris by default) and each associate with their holdings.
    `POST/PUT /associates` record an associate: a name, linked to the caller (`link: self`) or
    to the person of a live grant of the SCI (`grant_id`), or a name only (422
    `sci/link-grant`, 409 `sci/associate-linked`).
  - **Movements** (`GET/POST /sci/movements`), one audited write each:
    - a subscription opens a holding within the capital, on any day from its own on (422
      `sci/capital-exceeded`);
    - a transfer, a gift or a succession closes an open holding on its day, opens the receiver's
      that day, and what the giver keeps that day (409 `sci/holding-closed`, 422
      `sci/holding-parts`, 422 `sci/same-associate`);
    - a holding covers its first day up to the day before it closes; it is never edited, and
      a movement is not undone. Locking holdings once a 2072 has used them comes with 19c.
  - **Refused in an SCI's scope until 19c:** issuing a tax summary (2044) and a BIC declaration
    (409 `tax/person-only`); drafts stay estimates.
- **Built in 19c** (#192):
  - **The year's result** (`GET /sci/result?year=`) is the SCI's own 2044 réel figures, computed
    in its scope with `tax.Lines`: income, loan interest, other expenses, the net, and the 2044
    lines and flags they come from. No deficit is carried at the entity level: a deficit goes to
    the associates.
  - **The split** (`sci.Allocate`, pure, table tests and golden files under
    `testdata/golden/<year>/sci/`): each figure is split by the parts held on 31 December; the
    associate's net is their income less their interest and other expenses, so the interest
    stays apart for the associate's own deficit rules (19d).
  - **Blockers**, listed by the result and refused on issue: the year not over (409
    `sci/year-open`), furnished rent received in the year (409 `sci/furnished-receipts`), the
    parts held on 31 December not making up the capital (409 `sci/register-incomplete`), the
    year already issued (409 `sci/declared`).
  - **Issuing** (`POST /sci/declarations`, step_up) stores the result and one allocation per
    associate holding parts (their name, the person they are linked to, their parts and
    figures), never changed. A charge recorded later does not move it, and a movement of parts
    dated in that year or before is refused (409 `sci/year-declared`).
  - **Not built:** the 2072 form's line numbers (they wait for the accountant's mapping, as the
    2033's do, Q-132); in an SCI's scope the dashboard still shows the 2044 estimate of its
    figures, which 19e replaces by the consolidation per person.
- **Built in 19d** (#194):
  - **Reading.** A Tenure person linked as an associate reads, in their own scope, the
    allocations of the issued 2072s that carry their Socrate subject, and their own register rows,
    nothing else of the SCI. `tenure_scope_person` gives the subject of the scope's person when
    the caller has a role there, so their accountant preparing their 2044 reads them too; the job
    role reads them for the yearly drafts. An allocation carries the SCI's name as issued.
  - **The associate's 2044** (`tax.WithShares`, pure, table tests and the golden case
    `sci-associate-shares`): after `tax.Lines`, the shares' income, interest and other expenses
    join the person's réel, then the person's deficit rules apply to the whole (prior deficits,
    the global income cap, interest carried forward). The micro-foncier counts the shares' income
    in the gross receipts and is open, with shares, only to a person who also lets a property
    unfurnished directly. A person with shares and no asset of their own gets a summary of their
    own. The draft, the issue and the yearly job all add them; an issued summary keeps them.
  - **Pending.** The summary flags `sci_pending` for each SCI the person is a linked associate of
    whose 2072 of the year does not name them yet; `GET /sci/shares?year=` lists the shares and
    those SCIs. An associate's 2044 is issued after the SCIs' 2072s: a share issued later is not
    added to an issued summary.
  - **Not mapped:** the 2044 line of the shares. Sources disagree between section 110 of the 2044
    and lines 420 to 440, so the figures are given by nature, the mapping for the accountant.
    Mapped since (Q-135): section 110, lines 111 to 114.
- **Built in 19e** (#196):
  - **A loan for parts.** A loan of kind `parts` is an associate's loan for their parts of an
    SCI: the SCI's name as typed (the SCI is another scope, which a foreign key cannot reach), no
    asset. It is recorded in a person's scope only (409 `loan/parts-person-only` in an SCI's). The
    interest and insurance of its instalments due in the year join the person's réel with their
    shares (`tax.WithShares`, the golden case `sci-parts-loan`), as an asset's loan does on line
    250; interest beyond income is carried forward by the person's own deficit rules. It stays
    out of the per-asset 2044 lines and of the journal, which keeps the scope's own letting.
  - **The dashboard per person** (`GET /dashboard`): the 2044 estimate already holds the shares
    and the loans for parts; beside it the estimate lists them, counts the SCIs whose 2072 does not
    name the owner yet (`sci_pending`), and gives the owner's furnished letting as a BIC result
    (declared, or computed under the réel, the micro beside), never added to the revenus
    fonciers. A share not issued is not shown: the associate does not see an SCI's figures before
    its 2072. In an SCI's scope there is no 2044 estimate (reason `entity/sci`): its figures are
    in `GET /sci/result`.
  - **Fixed on the way:** the BIC result of a scope with neither a grid nor an item failed on its
    first year (a NULL scanned into a date); it now chains from the year asked.

**Q-134 Parameters corrected by the tax review of the accountant's questionnaire — Open (#203).**
The sixteen closed questions of Q-132 and Q-133 were reviewed against the texts and the BOFiP
before the accountant answers. Two parameters were out of date, whatever the answers:
- **Micro-BIC threshold.** For the revenue earned from 2026, furnished letting other than
  unclassified tourist lets has a receipts threshold of 83 600 € (CGI art. 50-0, revalued),
  abatement 50 % and minimum 305 € unchanged. `bic.micro` gets an entry from 2026-01-01; the
  years before keep 77 700 €. Secondary sources disagree on whether the new threshold applies to
  the revenue of 2026 or from the return filed in 2026: Tenure reads the BOFiP, revenue of 2026.
- **Penalty account.** The PCG reform (ANC regulation 2022-06, years opened from 2025-01-01)
  removed the exceptional section: 6712 « Pénalités, amendes fiscales et pénales » became 6582.
  `ledger.chart` gets an entry from 2025-01-01 with the penalties on 658200; 2024 keeps 671200.
  The penalty posted there is the deposit returned late (loi du 6 juillet 1989, art. 22), a
  civil penalty owed to the tenant. Whether 6582 or 6581 (« Pénalités sur marchés ») fits it
  better is put to the accountant; changing it is a parameter.
- Both are new dated entries, seeded by migration 000038; no code changed. The other answers of
  the review (furniture of first installation, the 39 C excess per asset, the 2044 lines of the
  SCI shares, an allocation key set by the articles) change behaviour and follow in their own issues or
  wait for the accountant.

**Q-135 The 2044 lines of an associate's SCI shares — Open (#204).** Q-133 gave the shares by
nature, the line left to the accountant between section 110 and lines 420 to 440. The tax review
of the questionnaire answered: both, at two levels. The detail goes in section 110 « Revenus des
parts de sociétés immobilières » (millésime 2026: 111 gross income, 112 expenses other than loan
interest, 113 loan interest, 114 the result), whose total is then carried to page 4 with the
rest of the revenus fonciers; the notice asks for the interest of a personal loan for the parts
to be added to the SCI's, so on line 113.
- **Built:** a parameter `form_2044_sci_line_map` per income year (2025 seeded by migration
  000039), read by `tax.WithShares`. An owner with shares or loans for parts gets `sci_lines` in
  their summary: 111, 112 and 113 summed over the shares, the interest and insurance of the loans
  for parts on 113 (as a loan's insurance goes on line 250), and 114 = 111 − 112 − 113, each with
  the declarations and loans it comes from. The summary's CSV adds them under `sci`. A year with
  shares and no such section is refused (`tax/line-map-missing`), as a year without a line map.
- **Reading kept:** the borrower insurance of a loan for parts is on line 113 with its interest.
  The detail of that loan (lender, SCI) goes in a separate section of the form whose number
  changes with the millésime; Tenure does not fill it and lists the loan instead.
- **Not built:** the page-4 carry, which Tenure does not draw for the direct properties either;
  the PDF of the summary (`tax_summary/v1`) does not print the shares yet, and the web screen
  shows them from `sci_shares` until it reads `sci_lines`.

**Q-136 Tax measures of 2026 not modelled — Open (#209).** The review of the 2026 parameters
before go-live found them current (micro-foncier 15 000 € and 30 %, deficit cap 10 700 €,
forfait 20 €, micro-BIC 83 600 € from Q-134, DPE floor F). The loi de finances pour 2026
(loi n° 2026-103 du 19 février 2026) brings two measures that Tenure does not compute; both
leave the owner's deduction lower than the law allows, never higher:
- **Doubled deficit cap for energy renovation.** The cap on the deficit set against global
  income is 21 400 € instead of 10 700 € for renovation works that take a dwelling from class
  E, F or G to A to D, paid from 2023 to the end of 2027. Tenure applies 10 700 €; the rest is
  carried forward, as for any deficit above the cap. Modelling it needs a flag on the works
  and the DPE before and after; until then the owner adds the difference on the form.
- **Statut du bailleur privé** (art. 47): a depreciation for unfurnished letting under rent and
  energy conditions, for dwellings bought or built until the end of 2028. Not modelled; an
  owner who opts in keeps their figures outside Tenure for that asset.
Both are put to the accountant with the questionnaire. Sources are secondary until the BOFiP
comments are read.

**Q-137 What a platform job run shows to an owner — Answered 2026-11-26 (#218).** A scheduled
run iterates every owner and is stored without an owner (`job_runs.owner_id` NULL), its summary
holding each owner's result: document numbers, leases, amounts, reminders, tax drafts. Row-level
security shows platform rows to every caller, so `GET /jobs/runs` gave any authenticated caller,
even one with no owner profile, the results of every owner (found by the code audit of
2026-11-26). Reading kept: an admin sees a run whole; anyone else sees, of a platform run, only
the result of their active scope (none without one), the platform unit's outcome without its
result, and the counts and status of what they keep (`jobs.Visible`). A run of an owner scope is
unchanged, row-level security already limiting it to that scope. The integration suite checks it
with an owner and with a caller that has no profile.

**Q-138 Amounts written with the other decimal separator — Answered 2026-11-26 (#220).** The
syndic and bank CSV mappings say whether amounts use a decimal comma (the default) or a decimal
point. `money.Parse` deleted every occurrence of the other separator, so with a comma mapping
« 1234.56 » was read as 123 456,00 €, silently (found by the code audit of 2026-11-26). Reading
kept, the conservative one: the other separator is accepted only as a thousands separator,
followed by groups of exactly three digits (« 1.234,56 », « 1,234.56 »); any other use refuses the
line, which the import reports, rather than guessing. A doubled or trailing sign is refused too.

**Q-139 The month cockpit — Decided (owner, 2026-11-28; spec #272).** A test user found the app hard to follow: every
screen works, but nothing says where the month stands or what to do next. RENT-FE-001 §4b makes
S01 a cockpit of the monthly cycle, served by `GET /overview/month`. Provisional:
- **Five steps**: rent calls, payments, receipts, bank, recovery. Each has a state (`done`,
  `to_do`, `waiting`, `nothing`) and counts, computed by the API from the facts it already holds;
  the app no longer derives its to-dos from several calls.
- **Anomalies** by severity (`blocking`, `to_act`, `to_watch`), each with what it concerns and
  since when. Only facts tenure holds: a missing rent call, a failed job, an overdue payment, a
  stale bank line, a missing receipt, an IRL revision due, a regularisation due, a missing entry
  inventory, an expiring diagnostic, a deposit deadline.
- **Thresholds** in `legal_params` under `overview` (business rules, sans base légale, like
  `bank.matching`), with these starting values to confirm: `receipt_delay_hours` 2,
  `statement_gap_days` 35, `overdue_grace_days` 0 (late the day after the due day),
  `job_window_days` 7, `regularisation_after_days` 120, `expiring_days` 60.
  `bank.unmatched_alert_days` is reused.
- **Roles**: every role of the scope reads it; only the screens it opens act. An SCI's scope has
  the same cockpit over its own leases.
- **Slices**: (a) API: `internal/overview` with pure `Steps` and `Anomalies`, table tests per
  rule, the parameters by migration, an integration test per step and per anomaly, the route
  read only (no audit event, as for every read); (b) web: S01 rebuilt on it, the old to-dos
  removed, the period in the URL, Playwright per state and per severity.
- **Later, not here**: the onboarding checklist and the « next step » cards on the asset and
  lease hubs, and e-mail notifications.
- **The owner's answers (2026-11-28)**: the five steps, in this order; the starting thresholds
  as above; a co-owner sees everything, the recovery step included (read only, as every role
  but the owner).
- **Readings taken in slice (a) (#274)**, the conservative way:
  - the thresholds are one parameter, `overview.cockpit`, effective from 2024-01-01;
  - the rent calls, payments and receipts steps are the period's. The bank, the recovery and
    the anomalies stand as of today, except `rent_call_missing`, which is the period's. A past
    month is judged at its end only for the bank's statement gap;
  - payments and receipts are *done* only once every billable lease has its call;
  - a receipt is *to do* once `receipt_delay_hours` have passed since the call's last match,
    whether or not `billing.receipts` ran meanwhile (the hourly run makes the two the same);
  - an exercise to regularise is an asset's exercise year with confirmed recoverable charges,
    let during that year, without an issued or settled reconciliation. It ends on its
    reconciliation's `exercise_end` once one is started, else on 31 December of the year;
  - `diagnostic_expiring` and `deposit_deadline` are watched `expiring_days` ahead, and kept
    once past (the calendar keeps them as overdue). A diagnostic counts only for an asset of
    a running lease;
  - a job run counts as failed as the scope sees it (`jobs.Visible`): a platform run only for
    this scope's unit or its own platform unit. Dry runs never count.

**Q-140 Getting started, next steps, and the cockpit's gaps — Decided (owner, 2026-11-28; spec #278).** Q-139 left
out the onboarding checklist and the « next step » cards, and its anomalies do not list three
things the old S01 to-dos did: a draft lease blocked before its contract or activation, a
warning on a running lease, a payment not applied. RENT-FE-001 §4c specifies them. Provisional:
- **Three anomalies added to the cockpit**:
  - `lease_blocked` (to act), for a draft starting within `overview.setup`'s `draft_start_days`
    (30, decided) or already past its start. A draft far in the future is the hub's next
    step, not the month's anomaly;
  - `payment_unmatched` (to act), as soon as an amount is left;
  - `lease_warning` (to watch), except a warning another anomaly already says (a diagnostic
    expiring, for example).
- **Getting started**: nine required items in the order a lease is set up, the bank optional,
  the associates for an SCI. It is computed, not stored, and disappears once complete.
  « Masquer » is per browser. The owner role only.
- **Next step**: one card per asset and lease hub, from one route whose rules are the
  blockers', the cockpit's and the calendar's, in the order of RENT-FE-001 §4c.
- **Slices**:
  - (a2) API: the three anomalies, `GET /overview/setup`, `GET /overview/next`, the parameter,
    table tests and goldens, an integration test per item and per state;
  - (b) web: S01 with the cockpit and « Bien démarrer », the cards on S03 and S05,
    Playwright for each. Slice (b) of Q-139 waits for (a2), so the old to-dos go in one step
    and nothing they showed is lost.
- **The owner's answers (2026-11-28)**:
  1. the checklist's items and order as specified, the bank optional;
  2. a blocked draft reaches the cockpit 30 days before its start;
  3. no e-mail summary of the cockpit: the cockpit is read in the app only.
- **Readings taken in slice (a2) (#280)**, the conservative way:
  - the threshold is a key of its own, `overview.setup`, so the seeded value of
    `overview.cockpit` does not move;
  - `lease_blocked` names the first generation blocker, else the first activation blocker. A
    lease's warnings are dated today, since a warning has no start of its own;
  - the checklist's lease items (ready, contract, entry inventory) are done only once a lease
    exists and no draft has what they check. The SCI's register is complete when the parts held
    today make up a capital that is filled in;
  - a draft's next steps leave out `lease_blocked`, which says what its blockers already say. An
    ended lease's leave out `deposit_deadline`, which `deposit_settle` already says. It closes
    only once nothing is left;
  - after the browser test (#284): the checklist describes the first set-up only. Once a lease
    is activated and a rent call issued, its lease items stay done, and a later asset or draft
    is the cockpit's `lease_blocked` and its hub's next steps; the checklist no longer comes
    back. A draft's next steps always end with `activate` (to watch while something blocks it),
    and a blocker about a diagnostic names it (`diagnostic`);
  - an asset's next steps are its diagnostic blockers (an expired one only while it is not let,
    since the cockpit's `diagnostic_expiring` covers a let asset), its regularisations, a lease
    to create while neither a running lease nor a draft in preparation covers it (#356), and its
    layout while a draft lease of it has
    none.

**Q-141 Findings of the 1.0 gate rehearsal — Answered 2026-11-29 (#292).** The browser
rehearsal of `docs/gates/phase-1.md` found two gaps in the API, both fixed the conservative way:
- a partial receipt and a quittance were indistinguishable in `GET /documents` (both class
  `receipt`, numbered QL), so the screen named a partial receipt « Quittance », overstating what
  the tenant paid. A document view now carries `partial: true` when the billing document that
  archives it is a `partial_receipt`; the class and the numbering do not change;
- a reconciliation allocated to no lease (an asset vacant over the whole exercise) could be
  issued: no statement was written, yet the charges were frozen. The same held for an exercise
  covered only by mobility leases, whose charges are a flat rate with no statement (Q-76).
  `issue` now refuses both with 409
  `reconciliation/no-lease` and the state stays `allocated`; the charges stay editable, and the
  vacancy's charges remain the owner's (non-recoverable), as Q-15 reads.
**Q-142 Overdue rent per lease, and on the asset — Decided (owner, 2026-11-29; #294).** The 1.0
gate rehearsal found one « impayé » per overdue rent call in the cockpit, while its recovery
card counts leases, and an asset's « Prochaine étape » card that never showed its lease's
arrears. Decided:
- `payment_overdue` is one item per lease: `amount_cents` is the total left on its overdue
  calls, `count` their number, `since` the oldest due date (so the item sorts by its oldest
  debt). It names no `document_id`; the calls are on the lease's billing tab. A missing receipt
  stays one item per call, each an action on its document;
- an asset's next steps include its leases' `payment_overdue`, linking to the lease's billing
  tab; the lease's other anomalies stay on the lease.
**Q-143 The deposit's receipt — Decided (owner, 2026-11-29; #296).** The 1.0 gate rehearsal
found « Dépôt de garantie versé » with no payment recorded: the screen showed the lease's
`deposit_cents`, and the journal booked « Dépôt de garantie reçu » on the lease's start for any
deposit guarantee of a running lease, a bank movement nothing attested. Decided:
- the receipt is a dated fact on the deposit guarantee: `received_on` (never in the future) and
  `received_method` (a payment method), refused on any other guarantee;
- the journal books a deposit on its `received_on` only;
- `GET /leases/{id}/deposit` returns `received_cents` (the deposit guarantees received) and
  `received_on` (the first) beside the lease's `deposit_cents`; the restitution statement
  starts from what was received;
- not an activation blocker: the cockpit lists `deposit_not_received`, to act, while a running
  lease's `deposit_cents` exceeds what was received.

Readings taken, for the owner to confirm:
- **existing deposits** keep the reading the journal had, so no entry moves: migration 000044
  marks every existing guarantee `received_legacy` (a column default, since `tenure_migrate`
  sees no owner's rows, as in 000011), read as received on `coalesce(valid_from, start_on)` once
  its lease runs; recording `received_on` clears it. A legacy deposit also counts as received
  for the cockpit;
- **the restitution** starts from the amount received, never from the lease's amount: nothing
  received means nothing to return, the deductions then owed by the tenant.

**Q-144 Reletting a vacant asset: photos, listing, steps — Open (owner's decisions 2026-11-29; #300).**
The owner asked to put a vacant asset back on the market from Tenure, keeping the asset's photos
and its listing (annonce). RENT-SPEC-023.

Decided by the owner:
1. Slice 1 first: the photos, the listing and the steps. Slice 2, the candidate files of
   RENT-SPEC-009, comes right after.
2. A listing's photos are chosen among the asset's own and those of its last exit inventory.
3. The owner lets directly: a listing shows no agency fees, and Tenure models none.

Provisional readings, to be checked on Légifrance before phase 2's gate. Each one is a value or
wording in `legal_params` (`listing`), dated with its `source_url`, never a constant in Go:
- **Energy (CCH L126-33, its décret and arrêté).** A listing shows the DPE's energy class and
  greenhouse-gas class, and the estimate of annual energy costs with its reference year, from a
  DPE valid on the issue date. A class at or below `listing.excessive_classes` carries the
  wording « logement à consommation énergétique excessive ». A class the decency rule forbids
  letting on the listing's available-from date refuses the issue (`listing/dpe-forbidden`). The
  same calendar as the lease's DPE blocker applies (`dpe_class`), so the two cannot disagree.
- **Rent and charges.** A listing shows the monthly rent excluding charges, the charges and their
  mode (provision with yearly regularisation, or flat rate), and their sum, with the deposit and
  whether the dwelling is furnished. This follows the arrêté of 10 January 2017, written for
  professionals; Tenure applies it to a direct owner as good practice. Agency fees are left out:
  the owner lets directly.
- **Rent control.** For an asset in a rent-controlled zone, a listing shows the reference rent
  and the increased reference rent per m² for its category, and the rent must not exceed the
  ceiling, the rule the lease already applies (`rent_control.zone_ceiling`). A complément de
  loyer is not modelled; a rent above the ceiling refuses the issue.
- **Description.** A listing shows the habitable surface, the number of main rooms and the
  commune, taken from the asset, never typed in again.

Readings taken in this spec, the conservative way:
- **Issuing.** A listing is issued only when every mention is present and consistent with the
  asset. `dry_run` names each missing or inconsistent mention. Once issued it is immutable, and
  a change makes a new draft that replaces it.
- **Photos.** The photos keep the inventory pipeline's guarantees: scanned, metadata (GPS)
  stripped, served through short-lived signed links. An exit-inventory photo used in a listing
  is referenced, not copied, and stays under the inventory's retention.
- **Retention.** A listing PDF is class `listing`, not financial. It is kept like a lease
  document, its clock starting when the next lease ends (Q-68), and never shown to an
  accountant.
- **Steps.** The reletting steps show on a vacant asset, the one already offering « Créer un
  bail ». They are ordered: diagnostics → layout → rent checked → a photo → listing ready → lease
  to create. Each step is done when its fact is, and none is ticked by hand.
- **Publishing.** Tenure does not publish to listing portals. The export is the listing's text
  and its photos.

Readings taken building the draft (slice 1b-i, #306), the conservative way:
- **Facts Tenure lacked.** The mentions need the DPE's greenhouse-gas class and its estimate of
  annual energy costs (low, high and the year of the prices, or its first and last years when
  the report indexes them on several: owner decision 2026-12-17, #371), the asset's number of main rooms,
  and in a rent-controlled zone the reference rent (non majoré). The first ones are optional
  columns of the DPE and the asset; the reference rent sits in legal_params `listing`
  (`reference_rent`, keyed by zone and category as `rent_control.zone_ceiling`, empty until an
  asset is in such a zone). A listing whose asset lacks one is not ready, never shown without it.
- **Unknown clients keep the figures.** An asset update that does not restate `main_rooms`, and
  an update of the same DPE (same date) that does not restate its GES class or estimate, keep
  them: a client that does not know the new fields never erases them. A DPE with another date is
  another report and starts without them. A figure is erased only explicitly (#316):
  `PUT /diagnostics/{id}` with `clear_ges_class` or `clear_energy_cost`, on a DPE with a date,
  never together with the figure it clears (422 on the flag); the other figure stays.
- **The worse class decides.** The excessive wording and the « may not be let » rule read the
  worse of the energy class and the GES class, as the DPE's own label does.
- **Charges.** A flat rate is offered only for a furnished dwelling; an unfurnished one pays
  provisions regularised each year (loi 89-462 art. 23).
- **Consistency with the asset.** Furnished or not, the listing says what the asset says.
- **The deposit cap** is the lease's, for the lease the listing offers: unfurnished, furnished,
  or none for a box let alone.
- **Exit photos.** Only the photos of the asset's own rooms, in its latest signed or issued exit
  inventory, may be chosen; a meter's photo or another asset's room is refused.
- **One draft.** Asking for a draft on an asset that has one gives it back; the draft is not
  duplicated.
- **The commune** of the address is left to slice 1b-ii, with the text Tenure writes.

Readings taken issuing and exporting (slice 1b-ii, #308), the conservative way:
- **The commune, never the street.** The listing shows the part of the asset's address after its
  last comma (« 7 rue A, 69003 Lyon » → « 69003 Lyon »); an address without a comma shows no
  place rather than the street.
- **Issued as reviewed.** The issue takes the listing's version (If-Match), so the owner issues
  what they read; the checks run again as of the issue date, and the chosen photos must still be
  the gallery's or the last exit's.
- **Wordings in templates.** The PDF and the text for posting come from the versioned templates
  `listing/v1` (`document.html`, `export.txt`), the excessive-class wording from legal_params
  `listing`; no wording is in Go. A change adds a template version and never re-renders an issued
  listing.
- **The export gives back what was issued.** Its text is written at issue (`export_text`, frozen
  with the listing), not rebuilt from an asset that may have changed since; its photos are
  short-lived signed links, a gallery photo removed since included (the issued listing keeps
  it). The export is a JSON of the text and the links, audited, rather than an archive file.
- **Closing.** Activating a lease of the asset closes its issued listing, in the activation's
  transaction, with its own audit event (`listing.close`); a draft stays a draft. The AN is
  lease-bound: no retention clock at issue, and the clock starts when the lease that closed it
  ends (Q-68). A listing never followed by a lease keeps its PDF until then.

The exit inventory photos are listed (#320): `GET /assets/{id}/exit-photos` gives the last
signed or issued exit inventory and its photos of the asset's own rooms, with the room and the
item, exactly the ones `PUT /listings/{id}` accepts (one query serves both). The accountant is
refused, as for the gallery.

Readings taken for the reletting steps (slice 1c, #310), the conservative way:
- **When they show.** On an asset no running lease covers (not under notice either: a lease in
  notice still runs) and that has no draft lease. Once a draft lease exists, the lease's own steps
  take over. An accountant sees none: the listing is not theirs to see.
- **Each step's fact.** `layout`: the asset has rooms described. `rent_check`: the current draft
  listing's rent is set and none of `rent`, `reference_rent`, `rent_above_ceiling` is missing, or
  an issued listing has no draft beside it. `photos`: one photo in the gallery. `listing`: an
  issued listing no lease has closed yet. None is ticked by hand.
- **The relocation rule warns.** In a zone tendue, a listing whose rent is above the previous
  lease's rent revised by IRL carries a warning, and so does one whose index is not published yet;
  neither stops the issue nor the `rent_check` step. The exemptions (works, an under-valued
  rent) are recorded on the lease, whose creation enforces the rule; a listing cannot record
  them.

**Q-145 Candidate files (RENT-SPEC-023 slice 2) — Open (owner's decisions 2026-11-30; #326).**
RENT-SPEC-009's candidate file, on the asset, answering its listing or none.

Decided by the owner:
1. A candidate's documents are stored outside the archive, which is locked for ten years, so
   they can be deleted on time. Amended 2026-11-30 (« on continue de tester avec le setup
   existant »): no new bucket. The archive's bucket has no default retention (`/readyz` refuses
   one) and Tenure locks each archived object itself; a candidate's documents go in it under
   `<owner>/candidates/`, a prefix never locked, and every version of each is deleted.
2. The owner files each candidate and its documents. A candidate has no access to Tenure: no
   account, no link; identity stays Socrate only.
3. The rent-to-income ratio is shown, with no threshold and no verdict: scoring is the owner's.
4. The chosen candidate's documents are deleted `candidate.retention_months` after the lease is
   activated, as a rejected candidate's are after the decision.
5. Candidates can be added without a listing (2026-11-30, « les candidats peuvent être ajoutés
   sans annonce »): a file belongs to the asset and its listing is optional.

Provisional readings, the conservative way, to be checked on Légifrance and with the CNIL's
référentiel before phase 2's gate. Each value lives in `legal_params` (`candidate`), dated with
its `source_url`:
- **Allowed documents.** Décret 2015-1437 lists what a landlord may ask of a candidate and of a
  guarantor: one document of identity, one of domicile, documents of professional activity and of
  resources. Tenure files a document only under one of these categories; any other is refused
  (`candidate/category-unknown`). A file is complete when each person has a document in each
  category `required` names.
- **Ratio.** The applicants' declared monthly income, then with the guarantors', divided by the
  rent including charges, as basis points rounded down (never overstating a candidate's means):
  the listing's, or for a file without a listing the rent and charges the file states (a file
  with a listing cannot state its own). Shown only; no rent, no applicant, or an income it adds
  up not entered: no ratio. The rent itself is given as soon as it is known, before any
  applicant is entered (#340). Income is the owner's entry from the documents, never read from
  them.
- **Documents kept as filed.** A PDF is kept as it is: Tenure does not rewrite a PDF, so its own
  metadata stays with it until the file is deleted. A JPEG or PNG goes through the inventory
  photo pipeline (upright, every metadata stripped, re-encoded as JPEG). Any other type is
  refused (`candidate/type-not-allowed`). An infected upload is recorded as
  `candidate.document.reject` with ids, the category, the size and the signature only.
- **Backups.** The database backups hold a candidate's people as long as a backup is kept; the
  documents themselves are not in them (the bucket is not backed up by Tenure).
- **Who reads.** The owner and a co-owner or manager; never an accountant, in the service and in
  RLS (the read policies exclude the role).
- **Retention.** A rejected candidate's documents, people and label are deleted 3 months after
  the decision; the dated trace keeps only the file's id, listing, state and dates. The chosen
  candidate's applicants become the draft lease's tenants and its guarantors the lease's
  guarantors (the lease keeps them under its own rules); the file's documents are deleted 3
  months after the lease's activation, or 3 months after the decision if the draft is deleted.
  The owner may erase a file at once (`DELETE /candidates/{id}`), for example at the candidate's
  request: every version of its documents goes first, then its documents, people, label and rent;
  the row stays as the trace, state `deleted` for an open file (a decided file keeps its state).
- **Audit.** The audit trail cannot be erased, so a candidate's events hold ids, states,
  categories and dates, never a name, contact, income or document.
- **Choice.** Choosing a candidate rejects the asset's other open candidates, creates a draft
  lease of the asset prefilled from the listing when the file has one (rent, charges as the
  provision whatever their mode, deposit, furnished, available-from as the start), else from the
  file's rent and charges, with the applicants as tenants (one tenant per applicant, named
  « first last », with their e-mail and phone). The terms neither holds (term, due day, IRL
  reference, revision month) come with the decision, which may also override the others. A
  listing still in draft cannot receive candidates: a file answers an issued listing of its
  asset, or none. Slice 2c (#332).
- **Guarantors are not made sureties** (slice 2c): a surety needs the guarantor's name and
  address (`guarantee/guarantor-incomplete`), and a candidate file holds no address, so the
  guarantors stay on the file and the owner adds the surety on the lease.
- **Purge day** (slice 2c): a rejected file's is the decision + `candidate.retention_months`,
  clamped to the month's end (`candidate.PurgeAfter`). A chosen file has none while its lease is
  a draft, and gets the lease's activation + the same (owner, 2026-11-30, after Graphify on
  #333: « attendre l'activation »). No route deletes a draft lease; a chosen file whose lease is
  never activated is kept until the owner erases it (`DELETE /candidates/{id}`).

Slices: 2a this plan (#326); 2b the files, people, documents, completeness and ratio (API, #328); 2c (#332)
the decision into a draft lease and `candidates.purge` (API); 2d the screens (tenure-web).
