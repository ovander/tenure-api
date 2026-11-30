package listing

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

// Handler serves the listing routes.
type Handler struct {
	Service Service
}

func caller(r *http.Request) *auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}

// Gallery godoc
//
//	@Summary		List an asset's photos
//	@Description	The asset's gallery by position, its cover marked; removed photos are left out. Not for an accountant (RENT-SPEC-023, Q-144).
//	@Tags			listing
//	@Produce		json
//	@Param			id				path		string	true	"asset id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{array}		PhotoView
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/assets/{id}/photos [get]
func (h Handler) Gallery(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, err := h.Service.Gallery(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// ExitPhotos godoc
//
//	@Summary		List the exit inventory photos a listing may show
//	@Description	The asset's last signed or issued exit inventory and its photos of the asset's own rooms, by item, with the room and the item they were taken in: the ones PUT /listings/{id} accepts with source inventory. Each image is GET /inventories/{inventory_id}/photos/{photo_id}/content. No exit inventory: no photo. Not for an accountant (RENT-SPEC-023, Q-144).
//	@Tags			listing
//	@Produce		json
//	@Param			id				path		string	true	"asset id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	ExitPhotosView
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/assets/{id}/exit-photos [get]
func (h Handler) ExitPhotos(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	v, err := h.Service.ExitPhotos(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// UploadPhoto godoc
//
//	@Summary		Add a photo to an asset's gallery
//	@Description	Multipart, the file last: the photo waits in quarantine while the antivirus scans it (fail closed, 503 when unavailable), then a JPEG or PNG is turned upright, stripped of every metadata (no GPS position), re-encoded and archived under compliance lock. It goes last in the gallery; the first photo of a gallery without a cover becomes its cover (RENT-SPEC-023, Q-144).
//	@Tags			listing
//	@Accept			mpfd
//	@Produce		json
//	@Param			id				path		string	true	"asset id"
//	@Param			caption			formData	string	false	"caption, at most 200 characters"
//	@Param			file			formData	file	true	"JPEG or PNG"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		201				{object}	PhotoView
//	@Failure		400,401,403,404,413,415,422,503	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/assets/{id}/photos [post]
func (h Handler) UploadPhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		problem.Write(w, r, problem.UnsupportedMedia, httpx.Lang(r), "multipart/form-data attendu", nil)
		return
	}
	var caption string
	var file io.Reader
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
			file = part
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
		case "caption":
			caption = string(raw)
		default:
			fields.Add(name, "Champ inconnu.")
		}
	}
	if err := fields.Err(); err != nil {
		httpx.Error(w, r, err)
		return
	}
	v, err := h.Service.UploadPhoto(r.Context(), caller(r), httpx.RequestID(r), id, caption, file)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			err = invariant.New(document.TypeUploadTooLarge, "")
		}
		httpx.Error(w, r, err)
		return
	}
	httpx.Resource(w, http.StatusCreated, v.Version, v)
}

// UpdatePhoto godoc
//
//	@Summary		Change a photo's caption, position or cover
//	@Description	When the version matches; making it the cover drops the asset's other cover. The file never changes. Not for an accountant.
//	@Tags			listing
//	@Accept			json
//	@Produce		json
//	@Param			id				path		string		true	"photo id"
//	@Param			If-Match		header		string		true	"current version"
//	@Param			body			body		PhotoInput	true	"caption, position, cover"
//	@Param			X-Owner-Scope	header		string		false	"owner scope"
//	@Success		200				{object}	PhotoView
//	@Failure		400,401,403,404,412,415,422,428	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/asset-photos/{id} [put]
func (h Handler) UpdatePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	version, ok := httpx.IfMatch(w, r)
	if !ok {
		return
	}
	var in PhotoInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.Service.UpdatePhoto(r.Context(), caller(r), httpx.RequestID(r), id, version, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Resource(w, http.StatusOK, v.Version, v)
}

// RemovePhoto godoc
//
//	@Summary		Remove a photo from an asset's gallery
//	@Description	The photo leaves the gallery; its archived file stays under its retention, and the removal is final. Not for an accountant.
//	@Tags			listing
//	@Param			id				path	string	true	"photo id"
//	@Param			X-Owner-Scope	header	string	false	"owner scope"
//	@Success		204
//	@Failure		401,403,404	{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/asset-photos/{id} [delete]
func (h Handler) RemovePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.Service.RemovePhoto(r.Context(), caller(r), httpx.RequestID(r), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PhotoContent godoc
//
//	@Summary		Get a 10-minute link to an asset photo
//	@Description	The photo is never streamed through the API; the link is shown inline and every link issued is recorded as an audit event. Not for an accountant.
//	@Tags			listing
//	@Produce		json
//	@Param			id				path		string	true	"photo id"
//	@Param			X-Owner-Scope	header		string	false	"owner scope"
//	@Success		200				{object}	document.Link
//	@Failure		401,403,404		{object}	problem.Body
//	@Security		BearerAuth
//	@Router			/asset-photos/{id}/content [get]
func (h Handler) PhotoContent(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.UUIDParam(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	l, err := h.Service.PhotoContent(r.Context(), caller(r), httpx.RequestID(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, l)
}
