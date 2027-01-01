package scoring

import (
	"testing"

	"housereviwer/internal/models"
)

func TestClampKeepsTotalAtMost100(t *testing.T) {
	b := ClampBreakdown(models.ScoreBreakdown{
		SpaceLayout:       ptr(40),
		LocationCommutes:  ptr(40),
		ValueForMoney:     ptr(40),
		LightOutdoor:      ptr(40),
		ConditionComfort:  ptr(40),
		BuildingAmenities: ptr(40),
	})
	if b.Total == nil || *b.Total != 100 {
		t.Fatalf("expected clamped total 100, got %#v", b.Total)
	}
	if *b.SpaceLayout != 25 || *b.BuildingAmenities != 5 {
		t.Fatalf("category maxima not applied: %#v", b)
	}
}
