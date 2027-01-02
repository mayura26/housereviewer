package checklist

import "testing"

func TestStudyRule(t *testing.T) {
	found := false
	for _, item := range Items() {
		if item.Key == "bedrooms_study" {
			found = true
			if item.Label != "3 bedrooms, or 2 bedrooms plus 1 study" {
				t.Fatalf("unexpected label %s", item.Label)
			}
		}
		if item.Label == "Separate, usable workspaces for both occupants" {
			t.Fatal("old two-study wording should not remain")
		}
	}
	if !found {
		t.Fatal("missing bedrooms_study item")
	}
	want := map[string]string{
		"washer":          "Washing machine",
		"dryer":           "Dryer",
		"dishwasher":      "Dishwasher",
		"pool":            "Pool",
		"parcel_location": "Suitable location for parcels",
	}
	got := map[string]string{}
	for _, item := range Items() {
		got[item.Key] = item.Label
	}
	for key, label := range want {
		if got[key] != label {
			t.Fatalf("missing amenity %s", key)
		}
	}
	max := 0.0
	for _, v := range CategoryMax() {
		max += v
	}
	if max != 100 {
		t.Fatalf("weights should total 100, got %v", max)
	}
}

func TestClosedMetricOptions(t *testing.T) {
	want := map[string][]string{
		"master_dims":   {"Small", "Medium", "Large"},
		"second_dims":   {"Small", "Medium", "Large"},
		"study_dims":    {"None", "Small", "Medium", "Standalone"},
		"wardrobe":      {"None", "Small", "Medium", "Large"},
		"kitchen_space": {"Small", "Medium", "Large"},
		"storage":       {"None", "Additional storage", "Storage cage", "Both"},
		"parking_slots": {"None", "1", "2"},
		"cleanliness":   {"Bad", "Medium", "Good"},
		"nbn":           {"None", "Available", "Embedded"},
		"outdoor_dims":  {"Small", "Medium", "Large"},
		"orientation":   {"North", "East", "South", "West", "Mixed"},
	}
	got := map[string]MetricDef{}
	for _, def := range Metrics() {
		got[def.Key] = def
	}
	for key, options := range want {
		def, ok := got[key]
		if !ok {
			t.Fatalf("missing metric %s", key)
		}
		if def.Kind != MetricKindChoice {
			t.Fatalf("%s kind = %s", key, def.Kind)
		}
		if len(def.Options) != len(options) {
			t.Fatalf("%s options = %#v", key, def.Options)
		}
		for i, option := range options {
			if def.Options[i] != option {
				t.Fatalf("%s options = %#v", key, def.Options)
			}
		}
		if ValidMetricValue(def, "3.4 x 3.5") {
			t.Fatalf("%s should reject free-text dimensions", key)
		}
		if !ValidMetricValue(def, "") || !ValidMetricValue(def, options[0]) {
			t.Fatalf("%s should accept blank or a listed option", key)
		}
	}
	for _, key := range []string{"weekly_rent", "floor_area"} {
		if got[key].Kind != MetricKindNumber {
			t.Fatalf("%s should stay numeric", key)
		}
	}
	if got["availability"].Kind != MetricKindDate {
		t.Fatal("availability should stay a date field")
	}
	if got["lease_duration"].Kind != MetricKindText {
		t.Fatal("lease duration should stay free text")
	}
}

func TestViewingStageSections(t *testing.T) {
	wantOrder := []string{
		SectionPreviewing,
		SectionSpaceLayout,
		SectionLightOutdoor,
		SectionCondition,
		SectionBuilding,
		SectionOnlineResearch,
	}
	seen := []string{}
	last := ""
	for _, item := range Items() {
		if item.Section == "Essential requirements" || item.Section == "Location and convenience" {
			t.Fatalf("old section name should not remain: %s", item.Section)
		}
		if item.Section != last {
			seen = append(seen, item.Section)
			last = item.Section
		}
	}
	if len(seen) != len(wantOrder) {
		t.Fatalf("section order = %#v", seen)
	}
	for i, section := range wantOrder {
		if seen[i] != section {
			t.Fatalf("section order = %#v", seen)
		}
	}

	wantMetricSection := map[string]string{
		"weekly_rent":    SectionPreviewing,
		"floor_area":     SectionPreviewing,
		"availability":   SectionPreviewing,
		"lease_duration": SectionPreviewing,
		"parking_slots":  SectionPreviewing,
		"master_dims":    SectionSpaceLayout,
		"second_dims":    SectionSpaceLayout,
		"study_dims":     SectionSpaceLayout,
		"wardrobe":       SectionSpaceLayout,
		"kitchen_space":  SectionSpaceLayout,
		"storage":        SectionSpaceLayout,
		"outdoor_dims":   SectionLightOutdoor,
		"orientation":    SectionLightOutdoor,
		"cleanliness":    SectionCondition,
		"nbn":            SectionBuilding,
	}
	if len(Metrics()) != len(wantMetricSection) {
		t.Fatalf("expected %d metrics, got %d", len(wantMetricSection), len(Metrics()))
	}
	for _, def := range Metrics() {
		want, ok := wantMetricSection[def.Key]
		if !ok {
			t.Fatalf("unexpected metric %s", def.Key)
		}
		if def.Section != want {
			t.Fatalf("%s section = %s, want %s", def.Key, def.Section, want)
		}
	}

	byKey := map[string]string{}
	for _, item := range Items() {
		byKey[item.Key] = item.Section
	}
	if byKey["available_timeframe"] != SectionPreviewing || byKey["air_conditioning"] != SectionPreviewing {
		t.Fatal("listing essentials should sit in pre-viewing")
	}
	for _, key := range []string{"within_budget", "secure_parking", "usable_study", "wardrobe", "kitchen_storage", "additional_storage", "nbn", "parking_access", "strata", "cycle_alexandria", "commute_unsw", "transport_cbd", "supermarket"} {
		if _, ok := byKey[key]; ok {
			t.Fatalf("removed checklist item %s should not remain", key)
		}
	}
	if byKey["washer"] != SectionSpaceLayout || byKey["pool"] != SectionBuilding {
		t.Fatal("in-person checks should stay in during-view sections")
	}
	if byKey["amenities"] != SectionOnlineResearch || byKey["neighbourhood"] != SectionOnlineResearch {
		t.Fatal("nearby location checks should sit in online research")
	}
	for _, key := range []string{"cycle_alexandria", "commute_unsw", "commute_cbd", "supermarket_walk"} {
		if _, ok := MetricByKey(key); ok {
			t.Fatalf("removed metric %s should not remain", key)
		}
	}
}
