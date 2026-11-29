package listing

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// A body that goes over its cap while a caption is read is too large (413),
// not an unreadable field (Graphify, #305).
func TestUploadPhotoBodyOverCapInCaption(t *testing.T) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	_ = mw.WriteField("caption", strings.Repeat("x", 2000))
	fw, _ := mw.CreateFormFile("file", "photo.jpg")
	_, _ = fw.Write([]byte("jpeg"))
	_ = mw.Close()

	r := httptest.NewRequest(http.MethodPost, "/assets/x/photos", &b)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", uuid.Must(uuid.NewV7()).String())
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
	w := httptest.NewRecorder()
	// The cap falls inside the caption's value.
	r.Body = http.MaxBytesReader(w, r.Body, 500)

	Handler{}.UploadPhoto(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}
}
