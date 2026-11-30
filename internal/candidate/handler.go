package candidate

import (
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/httpx"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/problem"
)

// Handler serves the candidate routes.
type Handler struct {
	Service Service
}

func caller(r *http.Request) *auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}

// List godoc
//
//	@Summary		List an asset's candidate files
//	@Description	The newest first, each with its people, their documents, its completeness per person and category of candidate.documents and its ratio of income to the rent including charges (the listing's, or the file's own without a listing), in basis points, rounded down, with no threshold or verdict. An erased file keeps only its trace. Not for an accountant (RENT-SPEC-023, Q-145).
//	@Tags			candidate
//	@Produce		json
//	@Param			id				path		string	true	"asset id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{array}		View
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/assets/{id}/candidates [get]
func (h Handler) List(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, err := h.Service.List(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// Create godoc
//
//	@Summary		Open a candidate file on an asset
//	@Description	The owner files each candidate; a candidate has no access to Tenure. The file answers one of the asset's issued listings, or none: then the ratio uses the rent and charges it states (Q-145). Not for an accountant.
//	@Tags			candidate
//	@Accept			json
//	@Produce		json
//	@Param			id				path		string		true	"asset id"
//	@Param			body			body		FileInput	true	"label, listing or rent"
//	@Param			X-Owner-Scope	header		string		false	"owner scope"
//	@Success		201				{object}	View
//	@Failure		400,401,403,404,415,422	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/assets/{id}/candidates [post]
func (h Handler) Create(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var in FileInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.Service.Create(r.Context(), caller(r), httpx.RequestID(r), id, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Resource(w, http.StatusCreated, v.Version, v)
}

// Get godoc
//
//	@Summary		Read a candidate file
//	@Description	Its people, their documents, its completeness and ratios as of today. Not for an accountant.
//	@Tags			candidate
//	@Produce		json
//	@Param			id				path		string	true	"candidate file id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidates/{id} [get]
func (h Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, err := h.Service.Get(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Resource(w, http.StatusOK, v.Version, v)
}

// Update godoc
//
//	@Summary		Change a candidate file
//	@Description	Its label, listing, rent and charges, when its version matches. A decided or erased file no longer changes (409 candidate/not-open). Not for an accountant.
//	@Tags			candidate
//	@Accept			json
//	@Produce		json
//	@Param			id				path		string		true	"candidate file id"
//	@Param			If-Match		header		string		true	"current version"
//	@Param			body			body		FileInput	true	"label, listing or rent"
//	@Param			X-Owner-Scope	header		string		false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		400,401,403,404,409,412,415,422,428	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidates/{id} [put]
func (h Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	version, ok := httpx.IfMatch(w, r)
	if !ok {
		return
	}
	var in FileInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.Service.Update(r.Context(), caller(r), httpx.RequestID(r), id, version, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Resource(w, http.StatusOK, v.Version, v)
}

// Erase godoc
//
//	@Summary		Erase a candidate file at once
//	@Description	At the owner's request, for example the candidate's: every version of its documents is deleted from the store, then its documents, people and label. The file stays as a dated trace (id, asset, listing, state, dates). Erasing an erased file does nothing. Not for an accountant (Q-145).
//	@Tags			candidate
//	@Param			id				path	string	true	"candidate file id"
//	@Param			X-Owner-Scope	header	string	false	"owner scope"
//	@Success		204
//	@Failure		401,403,404	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidates/{id} [delete]
func (h Handler) Erase(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.Service.Erase(r.Context(), caller(r), httpx.RequestID(r), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AddPerson godoc
//
//	@Summary		Add a person to a candidate file
//	@Description	An applicant or a guarantor, with the monthly income the owner reads from their documents. At most 10 people. Answers the file. Not for an accountant.
//	@Tags			candidate
//	@Accept			json
//	@Produce		json
//	@Param			id				path		string		true	"candidate file id"
//	@Param			body			body		PersonInput	true	"person"
//	@Param			X-Owner-Scope	header		string		false	"owner scope"
//	@Success		201				{object}	View
//	@Failure		400,401,403,404,409,415,422	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidates/{id}/people [post]
func (h Handler) AddPerson(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var in PersonInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.Service.AddPerson(r.Context(), caller(r), httpx.RequestID(r), id, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

// UpdatePerson godoc
//
//	@Summary		Change a person of a candidate file
//	@Description	When the person's version matches (If-Match carries the person's version, not the file's). Answers the file. Not for an accountant.
//	@Tags			candidate
//	@Accept			json
//	@Produce		json
//	@Param			id				path		string		true	"person id"
//	@Param			If-Match		header		string		true	"the person's current version"
//	@Param			body			body		PersonInput	true	"person"
//	@Param			X-Owner-Scope	header		string		false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		400,401,403,404,409,412,415,422,428	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidate-people/{id} [put]
func (h Handler) UpdatePerson(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	version, ok := httpx.IfMatch(w, r)
	if !ok {
		return
	}
	var in PersonInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.Service.UpdatePerson(r.Context(), caller(r), httpx.RequestID(r), id, version, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// RemovePerson godoc
//
//	@Summary		Remove a person from a candidate file
//	@Description	With every version of their documents. Answers the file. Not for an accountant.
//	@Tags			candidate
//	@Produce		json
//	@Param			id				path		string	true	"person id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		401,403,404,409	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidate-people/{id} [delete]
func (h Handler) RemovePerson(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, err := h.Service.RemovePerson(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// AddDocument godoc
//
//	@Summary		File a document for a person of a candidate file
//	@Description	Multipart, category first, the file last: it waits in quarantine while the antivirus scans it (fail closed, 503 when unavailable); a PDF is kept as it is, a JPEG or PNG is turned upright, stripped of every metadata and re-encoded as JPEG. It is stored outside the archive, never locked, so it can be deleted. The category is one of candidate.documents (422 candidate/category-unknown otherwise). Answers the file. Not for an accountant (Q-145).
//	@Tags			candidate
//	@Accept			mpfd
//	@Produce		json
//	@Param			id				path		string	true	"person id"
//	@Param			category		formData	string	true	"category code of candidate.documents"
//	@Param			file			formData	file	true	"PDF, JPEG or PNG"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		201				{object}	View
//	@Failure		400,401,403,404,409,413,415,422,503	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidate-people/{id}/documents [post]
func (h Handler) AddDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		problem.Write(w, r, problem.UnsupportedMedia, httpx.Lang(r), "multipart/form-data attendu", nil)
		return
	}
	in := DocumentInput{}
	var fields invariant.Fields
	for {
		part, err := mr.NextPart()
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				httpx.Error(w, r, invariant.New(document.TypeUploadTooLarge, ""))
				return
			}
			problem.Write(w, r, problem.BadRequest, httpx.Lang(r), "le champ file est obligatoire et vient en dernier", nil)
			return
		}
		name := part.FormName()
		if name == "file" {
			in.File, in.Name = part, part.FileName()
			break
		}
		raw, err := io.ReadAll(io.LimitReader(part, 4<<10))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				httpx.Error(w, r, invariant.New(document.TypeUploadTooLarge, ""))
				return
			}
			problem.Write(w, r, problem.BadRequest, httpx.Lang(r), "champ illisible", nil)
			return
		}
		switch name {
		case "category":
			in.Category = string(raw)
		default:
			fields.Add(name, "Champ inconnu.")
		}
	}
	if err := fields.Err(); err != nil {
		httpx.Error(w, r, err)
		return
	}
	v, err := h.Service.AddDocument(r.Context(), caller(r), httpx.RequestID(r), id, in)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			err = invariant.New(document.TypeUploadTooLarge, "")
		}
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

// DocumentContent godoc
//
//	@Summary		Get a 10-minute link to a candidate document
//	@Description	The document is never streamed through the API; it downloads as an attachment, and every link issued is recorded as an audit event. Not for an accountant.
//	@Tags			candidate
//	@Produce		json
//	@Param			id				path		string	true	"candidate document id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	document.Link
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidate-documents/{id}/content [get]
func (h Handler) DocumentContent(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	l, err := h.Service.DocumentContent(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, l)
}

// RemoveDocument godoc
//
//	@Summary		Delete a candidate document
//	@Description	Every version of its object, then its row. Answers the file. Not for an accountant.
//	@Tags			candidate
//	@Produce		json
//	@Param			id				path		string	true	"candidate document id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	View
//	@Failure		401,403,404,409	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidate-documents/{id} [delete]
func (h Handler) RemoveDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, err := h.Service.RemoveDocument(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// Decide godoc
//
//	@Summary		Reject or choose a candidate file
//	@Description	On an open file. reject dates it; its personal data is purged candidate.retention_months later. choose rejects the asset's other open files, creates the applicants as tenants and a draft lease of the asset with them, prefilled from the listing (rent, charges as provision, deposit, furnished, available-from as start) or the file's rent, the request giving the terms neither holds (term, due day, IRL reference, revision month) and any override; the purge day is set the same way and moved later when the lease is activated. The guarantors stay on the file: the owner adds a surety, with its address, on the lease. Not for an accountant (Q-145).
//	@Tags			candidate
//	@Accept			json
//	@Produce		json
//	@Param			id				path		string			true	"candidate file id"
//	@Param			body			body		DecisionInput	true	"decision and, to choose, the lease terms"
//	@Param			X-Owner-Scope	header		string			false	"owner scope"
//	@Success		200				{object}	DecisionView
//	@Failure		400,401,403,404,409,415,422	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/candidates/{id}/decision [post]
func (h Handler) Decide(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var in DecisionInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.Service.Decide(r.Context(), caller(r), httpx.RequestID(r), id, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}
