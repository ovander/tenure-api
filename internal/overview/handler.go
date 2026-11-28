package overview

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/httpx"
	"github.com/ovander/tenure-api/internal/period"
	"github.com/ovander/tenure-api/internal/problem"
)

// Handler serves the month cockpit.
type Handler struct {
	Service Service
}

// Month godoc
//
//	@Summary		The month cockpit
//	@Description	Where a period stands and what is wrong (RENT-FE-001 §4b, Q-139), read only, for every role of the scope. Five steps in order (rent_calls, payments, receipts, bank, recovery), each with its state and counts; the anomalies by severity (blocking, to_act, to_watch), then since when. The rent calls, payments and receipts are the period's; the bank, the recovery and the anomalies stand as of today, except the missing rent calls, which are the period's. The thresholds come from legal_params (overview.cockpit). The period is the current month in Europe/Paris by default.
//	@Tags			overview
//	@Produce		json
//	@Param			period			query		string	false	"period, YYYY-MM"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		400,401,403		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/overview/month [get]
func (h Handler) Month(w http.ResponseWriter, r *http.Request) {
	var per *period.Period
	if v := r.URL.Query().Get("period"); v != "" {
		p, err := period.Parse(v)
		if err != nil {
			problem.Write(w, r, problem.BadRequest, httpx.Lang(r), "period invalide (AAAA-MM)", nil)
			return
		}
		per = &p
	}
	p, _ := auth.FromContext(r.Context())
	v, err := h.Service.Month(r.Context(), p, httpx.RequestID(r), per)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// Setup godoc
//
//	@Summary		Getting started
//	@Description	The « Bien démarrer » checklist of the active scope (RENT-FE-001 §4c, Q-140), for its owner only (403 otherwise): nine required items in the order a lease is set up (profile, asset, diagnostics, lease, ready, contract, entry_inventory, activation, rent_call), associates for an SCI, the bank optional; each done or not, with the first asset or lease concerned and what is missing (ref). Computed, never stored: complete once every required item is done.
//	@Tags			overview
//	@Produce		json
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	SetupView
//	@Failure		401,403			{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/overview/setup [get]
func (h Handler) Setup(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	v, err := h.Service.Setup(r.Context(), p, httpx.RequestID(r))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// Next godoc
//
//	@Summary		Next steps on a lease or an asset
//	@Description	The next actions on one lease (lease_id) or one asset (asset_id), one of the two (RENT-FE-001 §4c, Q-140), read only, for every role of the scope, the first one first: a draft's blockers, its contract and its activation; a running lease's anomalies (the month cockpit's rules), its exit inventory under notice; an ended lease's deposit, then its closing; an asset's diagnostics, regularisations, a lease to create, its layout. With the next calendar date. An id outside the scope is 404.
//	@Tags			overview
//	@Produce		json
//	@Param			lease_id		query		string	false	"a lease"
//	@Param			asset_id		query		string	false	"an asset"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	NextView
//	@Failure		400,401,403,404	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/overview/next [get]
func (h Handler) Next(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := func(name string) (*uuid.UUID, bool) {
		v := q.Get(name)
		if v == "" {
			return nil, true
		}
		u, err := uuid.Parse(v)
		if err != nil {
			problem.Write(w, r, problem.BadRequest, httpx.Lang(r), name+" invalide", nil)
			return nil, false
		}
		return &u, true
	}
	leaseID, ok := id("lease_id")
	if !ok {
		return
	}
	assetID, ok := id("asset_id")
	if !ok {
		return
	}
	if (leaseID == nil) == (assetID == nil) {
		problem.Write(w, r, problem.BadRequest, httpx.Lang(r), "lease_id ou asset_id, l’un des deux", nil)
		return
	}
	p, _ := auth.FromContext(r.Context())
	v, err := h.Service.NextFor(r.Context(), p, httpx.RequestID(r), leaseID, assetID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}
