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
		"master_dims":      {"Small", "Medium", "Large"},
		"second_dims":      {"Small", "Medium", "Large"},
		"study_dims":       {"Small", "Medium", "Large"},
		"outdoor_dims":     {"Small", "Medium", "Large"},
		"orientation":      {"North", "East", "South", "West", "Mixed"},
		"cycle_alexandria": {"Yes", "No"},
		"commute_unsw":     {"Yes", "No"},
		"commute_cbd":      {"Yes", "No"},
		"supermarket_walk": {"Yes", "No"},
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
