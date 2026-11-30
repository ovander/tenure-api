package listing

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestExitPhotosView(t *testing.T) {
	if v := exitPhotosView(nil); v.InventoryID != nil || v.DoneOn != nil || v.Photos == nil || len(v.Photos) != 0 {
		t.Errorf("no exit inventory: %+v", v)
	}
	inv, p1, p2 := uuid.New(), uuid.New(), uuid.New()
	done := time.Date(2026, time.October, 31, 0, 0, 0, 0, time.UTC)
	v := exitPhotosView([]exitPhotoRow{
		{InventoryID: inv, DoneOn: done, PhotoID: p1, Room: "Séjour", Item: "Murs"},
		{InventoryID: inv, DoneOn: done, PhotoID: p2, Room: "Cuisine", Item: "Évier"},
	})
	if v.InventoryID == nil || *v.InventoryID != inv || v.DoneOn == nil || v.DoneOn.String() != "2026-10-31" {
		t.Errorf("inventory %v on %v", v.InventoryID, v.DoneOn)
	}
	if len(v.Photos) != 2 || v.Photos[0].PhotoID != p1 || v.Photos[0].Room != "Séjour" || v.Photos[1].Item != "Évier" {
		t.Errorf("photos in order with their room and item: %+v", v.Photos)
	}
}
