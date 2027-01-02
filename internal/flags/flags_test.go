package flags

import (
	"testing"

	"housereviwer/internal/models"
)

func TestMissingIsNotPassOrFail(t *testing.T) {
	rent := 1150.0
	beds := 2.0
	baths := 2.0
	study := true
	rental := models.Rental{WeeklyRent: &rent, Bedrooms: &beds, Bathrooms: &baths, HasStudy: &study}
	items := []models.ChecklistItem{
		{Key: "bathtub", Label: "Bathtub", Essential: true, Status: models.StatusUnknown, Source: "listing"},
		{Key: "unfurnished", Label: "Unfurnished", Essential: true, Status: models.StatusUnknown, Source: "listing"},
		{Key: "no_mould", Label: "No visible mould", Status: models.StatusUnknown, Source: "listing", InspectionOnly: true},
	}
	got := Compute(rental, items, nil)
	var missing, unmet int
	for _, f := range got {
		if f.Type == TypeMissing {
			missing++
		}
		if f.Type == TypeUnmet {
			unmet++
		}
	}
	if unmet != 0 {
		t.Fatalf("unknown facts should not become unmet, got %d", unmet)
	}
	if missing != 3 {
		t.Fatalf("expected 3 missing flags, got %d", missing)
	}
}

func TestConfirmedFailIsUnmet(t *testing.T) {
	rent := 1300.0
	rental := models.Rental{WeeklyRent: &rent}
	got := Compute(rental, nil, nil)
	if len(got) != 1 || got[0].Type != TypeUnmet || got[0].Key != "weekly_rent" {
		t.Fatalf("expected unmet rent flag, got %#v", got)
	}
}

func TestMissingRentIsMissing(t *testing.T) {
	got := Compute(models.Rental{}, nil, nil)
	if len(got) != 1 || got[0].Type != TypeMissing || got[0].Key != "weekly_rent" {
		t.Fatalf("expected missing rent flag, got %#v", got)
	}
}

func TestTwoBedPlusStudyPassesLayout(t *testing.T) {
	beds := 2.0
	study := true
	if LayoutStatus(models.Rental{Bedrooms: &beds, HasStudy: &study}) != models.StatusPass {
		t.Fatal("2 bed plus study should pass")
	}
	noStudy := false
	if LayoutStatus(models.Rental{Bedrooms: &beds, HasStudy: &noStudy}) != models.StatusFail {
		t.Fatal("2 bed without study should fail")
	}
	if LayoutStatus(models.Rental{Bedrooms: &beds}) != models.StatusUnknown {
		t.Fatal("2 bed with unknown study should stay unknown")
	}
}
