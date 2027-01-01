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
	max := 0.0
	for _, v := range CategoryMax() {
		max += v
	}
	if max != 100 {
		t.Fatalf("weights should total 100, got %v", max)
	}
}
