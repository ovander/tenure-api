package httpapi

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ovander/tenure-api/internal/document"
)

// TestUploadRoutesTakeAFullFile proves every route documented as multipart
// (an upload) accepts a file of document.MaxUploadBytes, and every other
// route keeps the 1 MiB cap; a new upload route left at 1 MiB would refuse
// any real document (#328).
func TestUploadRoutesTakeAFullFile(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]struct {
			Consumes []string `json:"consumes"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(openAPI, &spec); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, rt := range Routes(Deps{}) {
		op := spec.Paths[rt.Pattern][strings.ToLower(rt.Method)]
		multipart := slices.Contains(op.Consumes, "multipart/form-data")
		limit := bodyLimit(rt)
		switch {
		case multipart && limit <= document.MaxUploadBytes:
			t.Errorf("%s %s is an upload capped at %d bytes", rt.Method, rt.Pattern, limit)
		case !multipart && limit != DefaultBodyLimit:
			t.Errorf("%s %s is not an upload but takes %d bytes", rt.Method, rt.Pattern, limit)
		}
		if multipart {
			n++
		}
	}
	if n == 0 {
		t.Fatal("no multipart route found in the OpenAPI document")
	}
}
