# Phase 1 gate: the foundation on the owner's real portfolio, the way to 1.0.0

This procedure backs the RENT-SPEC roadmap: phase 1 ships as **1.0** once its gate is passed:
« One real monthly run for every asset, one real tax summary accepted by the owner, hash chain
verified, ASVS L2 checklist signed off ». RENT-SPEC-022 adds « a passing hash-chain verification
over one real month ». A gate is passed on the owner's real portfolio, not on test data. Nothing
here signs itself: the record at the bottom is the owner's.

**Rehearsal.** The integration suite and `e2e/flows/phase1.spec.ts` run the phase 1 flows on every
CI run, with fake parties. They show the tool can do the run. The gate shows the run was done,
on the real portfolio, with real people, amounts and dates.

**Version.** Releases stay `v0.x` until the gate passes. The release that carries the signed
record below is tagged `v1.0.0`.

## Before you start

- **A production install**, not the test install. Follow `deploy/runbooks/` with the production
  settings:
  - the archive bucket on Scaleway fr-par with compliance object lock (OD-04, BE-OD-03);
  - the encrypted backups (Q-97), with one restore tried;
  - Socrate's production client.

  `GET /api/v1/version` names the release used.
- **The owner's Socrate account has its second factor** (`/account/security`). Issuing the tax
  summary is a step-up route.
- **The owner has answered the questions of group A** in `docs/OPEN-QUESTIONS.md` « Triage for
  the 1.0 gate », or recorded each one as accepted as it stands.
- **The legal parameters of the year are reviewed** (Q-134, Q-136): `GET /params` lists them with
  their sources, and Q-54's `source_url` is filled.
- **The real portfolio is entered**:
  - the owner profile, every asset with its diagnostics, every tenant;
  - every running lease with its guarantees, its contract (generated, or uploaded for a lease
    signed before Tenure) and its entry inventory;
  - the lease activated.

  « Bien démarrer » on the home is complete.

## Steps and what to check

| # | Step | Where | Check |
| --- | --- | --- | --- |
| 1 | The month's rent calls issued by `billing.monthly` on the 1st at 06:00, or by « Simulation » then « Émettre » in S08 | S08, cockpit | Every billable lease has its `AL-…` call. The cockpit's « Appels de loyer » step is « Fait » with nothing missing. Each tenant received the e-mail with the PDF. |
| 2 | Each payment of the month recorded or matched from the bank statement, and the receipts issued | S09, Banque | Every paid call has its `QL-…` quittance, a part payment its partial receipt. The cockpit's « Paiements » and « Quittances » steps are « Fait », or the arrears are real. |
| 3 | A late payment, if there is one, reminded once, and its recovery step decided | Lease › Facturation | The reminder e-mail went out; the recovery step shown is the one the owner takes |
| 4 | The year's charges entered and one exercise reconciled, if its syndic statement is in hand | Charges, S11 | The `RG-…` statement's balance matches the syndic's figures; the next fee carries it |
| 5 | One real tax summary computed under both regimes, checked against the owner's own figures or the accountant's, then issued | S12 « Calculer », « Émettre » | The `RF-…` document is issued. The 2044 lines match line by line, or every gap is explained in Findings. |
| 6 | A month of real use passes, then the audit chain and the archive are verified over it | Accueil › Derniers traitements; or `tenure job audit.verify`, `tenure job archive.verify` | Both runs succeed, after at least one month of real writes and documents. Their `job_runs` rows are kept. |
| 7 | An export of the year's documents, and the RGPD export of the owner's data | S13 « Exporter », Paramètres › Profil | The ZIP holds every document of the year with its index; the JSON holds the profile and the grants |
| 8 | The accountant's access, if one is granted: a grant to their Socrate subject | Paramètres › Accès | The accountant reads the financial documents and the tax summary, and nothing else |
| 9 | The ASVS L2 checklist reviewed and signed | `docs/security/asvs-l2.md` | Each control is shown where the checklist says, on the production host; its sign-off row is filled |

## Findings

Every defect met during the run gets an issue and is fixed before sign-off. If a defect is
accepted instead, the record says why. A step done outside Tenure means the gate is not passed.
Q-20's golden cases with real figures, anonymised, are added from steps 1 and 5.

## Sign-off

| Field | Value |
| --- | --- |
| Release used (`GET /api/v1/version`) | |
| Production host, bucket and backup restore tried (date) | |
| Month of the run | |
| Rent calls `AL-…`: number issued / leases billable | |
| Receipts `QL-…` issued, arrears left | |
| Reconciliation `RG-…`, or « no statement in hand » | |
| Tax summary `RF-…`, year and regime | |
| `audit.verify` and `archive.verify` runs (dates) | |
| Group A questions answered (date) | |
| ASVS L2 checklist signed (date) | |
| Issues opened during the run | |
| Signed off by the owner, date | |
