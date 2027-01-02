package store

import (
	"os"
	"path/filepath"
	"testing"

	"housereviwer/internal/checklist"
	"housereviwer/internal/db"
	"housereviwer/internal/models"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	sqlDB, _, err := db.OpenLocalForTest(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	migration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "001_init.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(sqlDB, string(migration)); err != nil {
		t.Fatal(err)
	}
	st := New(sqlDB)
	if err := st.SeedFurniture(); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestRefreshChecklistDefsSyncsRenamedSections(t *testing.T) {
	st := testStore(t)
	rental, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-1", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.DB.Exec(`UPDATE checklist_items SET section=?, sort_order=? WHERE rental_id=? AND item_key=?`,
		"Essential requirements", 99, rental.ID, "available_timeframe"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`UPDATE checklist_items SET section=?, sort_order=? WHERE rental_id=? AND item_key=?`,
		"Location and convenience", 3, rental.ID, "amenities"); err != nil {
		t.Fatal(err)
	}

	if err := st.RefreshChecklistDefs(); err != nil {
		t.Fatal(err)
	}

	items, err := st.Checklist(rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != len(checklist.Items()) {
		t.Fatalf("expected %d checklist items, got %d", len(checklist.Items()), len(items))
	}
	for i, def := range checklist.Items() {
		item := items[i]
		if item.Key != def.Key {
			t.Fatalf("item %d key = %s, want %s", i, item.Key, def.Key)
		}
		if item.Section != def.Section {
			t.Fatalf("%s section = %s, want %s", item.Key, item.Section, def.Section)
		}
		if item.SortOrder != i {
			t.Fatalf("%s sort order = %d, want %d", item.Key, item.SortOrder, i)
		}
	}

	metrics, err := st.Metrics(rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range metrics {
		def, ok := checklist.MetricByKey(metric.Key)
		if !ok {
			t.Fatalf("unexpected metric %s", metric.Key)
		}
		if metric.Section != def.Section {
			t.Fatalf("%s section = %s, want %s", metric.Key, metric.Section, def.Section)
		}
	}
}

func TestRefreshDefsRemovesOldKeysAndRemapsStudy(t *testing.T) {
	st := testStore(t)
	rental, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-2", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO checklist_items (id, rental_id, section, item_key, label, essential, inspection_only, status, source, note, sort_order) VALUES (?, ?, ?, ?, ?, 1, 0, 'PASS', 'listing', '', 99)`,
		"old-secure-parking", rental.ID, "Pre-viewing", "secure_parking", "Secure parking"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO checklist_items (id, rental_id, section, item_key, label, essential, inspection_only, status, source, note, sort_order) VALUES (?, ?, ?, ?, ?, 1, 0, 'PASS', 'listing', '', 98)`,
		"old-within-budget", rental.ID, "Pre-viewing", "within_budget", "Within budget (maximum $1,200/week)"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO checklist_items (id, rental_id, section, item_key, label, essential, inspection_only, status, source, note, sort_order) VALUES (?, ?, ?, ?, ?, 0, 0, 'UNKNOWN', 'listing', '', 97)`,
		"old-cycle", rental.ID, "Online research", "cycle_alexandria", "Easy cycling commute to Alexandria"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO metrics (id, rental_id, metric_key, label, value, unit, ideal, note) VALUES (?, ?, ?, ?, '', '', '', '')`,
		"old-cycle-metric", rental.ID, "cycle_alexandria", "Cycling commute to Alexandria"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`DELETE FROM metrics WHERE rental_id=? AND metric_key=?`, rental.ID, "parking_slots"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`DELETE FROM metrics WHERE rental_id=? AND metric_key=?`, rental.ID, "cleanliness"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`UPDATE metrics SET value=? WHERE rental_id=? AND metric_key=?`, "Large", rental.ID, "study_dims"); err != nil {
		t.Fatal(err)
	}

	if err := st.RefreshMetricDefs(); err != nil {
		t.Fatal(err)
	}
	if err := st.RefreshChecklistDefs(); err != nil {
		t.Fatal(err)
	}

	items, err := st.Checklist(rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Key == "secure_parking" || item.Key == "within_budget" || item.Key == "cycle_alexandria" || item.Key == "commute_unsw" || item.Key == "transport_cbd" || item.Key == "supermarket" {
			t.Fatal("removed checklist item should be deleted")
		}
	}
	metrics, err := st.Metrics(rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, metric := range metrics {
		got[metric.Key] = metric.Value
	}
	if _, ok := got["parking_slots"]; !ok {
		t.Fatal("missing parking_slots metric")
	}
	if _, ok := got["cleanliness"]; !ok {
		t.Fatal("missing cleanliness metric")
	}
	for _, key := range []string{"cycle_alexandria", "commute_unsw", "commute_cbd", "supermarket_walk"} {
		if _, ok := got[key]; ok {
			t.Fatalf("removed metric %s should be deleted", key)
		}
	}
	if got["study_dims"] != "Standalone" {
		t.Fatalf("study_dims = %q, want Standalone", got["study_dims"])
	}
}

func TestInspectionStatusSave(t *testing.T) {
	st := testStore(t)
	rental, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-3", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}
	if rental.InspectionStatus != models.InspectionStatusNo {
		t.Fatalf("new rental status = %q", rental.InspectionStatus)
	}
	status := models.InspectionStatusComplete
	if err := st.SaveDossier(rental.ID, nil, nil, nil, nil, &status); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetRental(rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InspectionStatus != models.InspectionStatusComplete {
		t.Fatalf("saved status = %q", got.InspectionStatus)
	}
	status = models.InspectionStatusContacted
	if err := st.SaveDossier(rental.ID, nil, nil, nil, nil, &status); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetRental(rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InspectionStatus != models.InspectionStatusContacted {
		t.Fatalf("saved contacted status = %q", got.InspectionStatus)
	}
	var booked int
	if err := st.DB.QueryRow(`SELECT inspection_booked FROM rentals WHERE id=?`, rental.ID).Scan(&booked); err != nil {
		t.Fatal(err)
	}
	if booked != 0 {
		t.Fatalf("contacted status should leave inspection_booked unset, got %d", booked)
	}
}

func TestInspectionStatusMigration(t *testing.T) {
	st := testStore(t)
	booked, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-4", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}
	unbooked, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-5", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`UPDATE rentals SET inspection_booked=1, inspection_status='no' WHERE id=?`, booked.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`UPDATE rentals SET inspection_booked=0, inspection_status='' WHERE id=?`, unbooked.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureInspectionStatusColumn(st.DB); err != nil {
		t.Fatal(err)
	}
	var bookedStatus, unbookedStatus string
	if err := st.DB.QueryRow(`SELECT inspection_status FROM rentals WHERE id=?`, booked.ID).Scan(&bookedStatus); err != nil {
		t.Fatal(err)
	}
	if bookedStatus != models.InspectionStatusBooked {
		t.Fatalf("booked migration status = %q", bookedStatus)
	}
	if err := st.DB.QueryRow(`SELECT inspection_status FROM rentals WHERE id=?`, unbooked.ID).Scan(&unbookedStatus); err != nil {
		t.Fatal(err)
	}
	if unbookedStatus != models.InspectionStatusNo {
		t.Fatalf("unbooked migration status = %q", unbookedStatus)
	}
}

func TestFurnitureSeedAndCustomItem(t *testing.T) {
	st := testStore(t)
	items, err := st.ListFurniture()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("expected 6 seeded furniture items, got %d", len(items))
	}
	if items[0].Name != "King bed with two bedside tables" || items[0].WidthM != 3.2 || items[0].DepthM != 2.3 {
		t.Fatalf("unexpected first furniture item: %#v", items[0])
	}
	created, err := st.CreateFurniture("Sofa", 2.1, 0.9)
	if err != nil {
		t.Fatal(err)
	}
	if created.Builtin {
		t.Fatal("custom furniture should not be builtin")
	}
	if err := st.DeleteFurniture("king-bed"); err == nil {
		t.Fatal("expected builtin furniture delete to fail")
	}
	if err := st.DeleteFurniture(created.ID); err != nil {
		t.Fatal(err)
	}
}

func TestFloorPlanLayoutRoundTrip(t *testing.T) {
	st := testStore(t)
	rental, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-9", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}
	layout := models.FloorPlanLayout{
		Calibration: &models.FloorPlanCalibration{X1: 0.1, Y1: 0.2, X2: 0.4, Y2: 0.2, Metres: 3.4},
		Placements: []models.FloorPlanPlacement{
			{ID: "place-1", FurnitureID: "queen-bed", X: 0.33, Y: 0.51, Rotation: 90},
		},
	}
	if err := st.SaveFloorPlan(rental.ID, "https://i2.au.reastatic.net/800x600/floorplan-abc/image.jpg", layout); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetRental(rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FloorPlanURL == "" {
		t.Fatal("expected floor plan url to be stored")
	}
	if got.FloorPlanLayout.Calibration == nil || got.FloorPlanLayout.Calibration.Metres != 3.4 {
		t.Fatalf("expected calibration, got %#v", got.FloorPlanLayout.Calibration)
	}
	if len(got.FloorPlanLayout.Placements) != 1 || got.FloorPlanLayout.Placements[0].FurnitureID != "queen-bed" {
		t.Fatalf("expected placement, got %#v", got.FloorPlanLayout.Placements)
	}
}

func TestDeleteRentalRemovesListingAndCompactsRanks(t *testing.T) {
	st := testStore(t)
	first, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-delete-1", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateRentalShell("https://www.realestate.com.au/property-apartment-nsw-zetland-delete-2", "realestate.com.au")
	if err != nil {
		t.Fatal(err)
	}
	rank1, rank2 := 1, 2
	if err := st.SetRank(first.ID, &rank1); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRank(second.ID, &rank2); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteRental(first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetRental(first.ID); err == nil {
		t.Fatal("expected deleted rental to be gone")
	}
	got, err := st.GetRental(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rank == nil || *got.Rank != 1 {
		t.Fatalf("remaining rank = %#v, want 1", got.Rank)
	}
	if err := st.DeleteRental("missing-rental"); err == nil {
		t.Fatal("expected missing rental delete to fail")
	}
}
