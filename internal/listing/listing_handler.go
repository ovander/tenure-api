package listing

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ovander/tenure-api/internal/httpx"
)

// Listing godoc
//
//	@Summary		Read an asset's listing
//	@Description	The asset's draft, or else its last issued listing. A draft carries its checks as of today: each mandatory mention missing or inconsistent with the asset, and whether the dwelling may be let at all (RENT-SPEC-023, Q-144). 404 when the asset has no listing yet. Not for an accountant.
//	@Tags			listing
//	@Produce		json
//	@Param			id				path		string	true	"asset id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/assets/{id}/listing [get]
func (h Handler) Listing(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, err := h.Service.Listing(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Resource(w, http.StatusOK, v.Version, v)
}

// CreateListing godoc
//
//	@Summary		Open a draft listing on an asset
//	@Description	Prefilled from the asset (furnished), its latest lease out of draft (rent, provision as charges, deposit) and its gallery, the cover first. One draft per asset: an asset that has one gets it back with 200. Not for an accountant.
//	@Tags			listing
//	@Produce		json
//	@Param			id				path		string	true	"asset id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200,201			{object}	View
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/assets/{id}/listing [post]
func (h Handler) CreateListing(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, created, err := h.Service.CreateDraft(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.Resource(w, status, v.Version, v)
}

// UpdateListing godoc
//
//	@Summary		Change a draft listing
//	@Description	Its terms and the photos it shows, chosen among the asset's gallery and its last exit inventory, in order, when its version matches. An issued listing no longer changes (409 listing/not-draft). Not for an accountant.
//	@Tags			listing
//	@Accept			json
//	@Produce		json
//	@Param			id				path		string			true	"listing id"
//	@Param			If-Match		header		string			true	"current version"
//	@Param			body			body		DraftInput	true	"terms and photos"
//	@Param			X-Owner-Scope	header		string			false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		400,401,403,404,409,412,415,422,428	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/listings/{id} [put]
func (h Handler) UpdateListing(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	version, ok := httpx.IfMatch(w, r)
	if !ok {
		return
	}
	var in DraftInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.Service.UpdateDraft(r.Context(), caller(r), httpx.RequestID(r), id, version, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Resource(w, http.StatusOK, v.Version, v)
}
