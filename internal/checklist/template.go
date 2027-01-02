package checklist

import "strings"

type ItemDef struct {
	Section        string
	Key            string
	Label          string
	Essential      bool
	InspectionOnly bool
}

const (
	MetricKindNumber = "number"
	MetricKindDate   = "date"
	MetricKindText   = "text"
	MetricKindChoice = "choice"
)

const (
	SectionPreviewing     = "Pre-viewing"
	SectionSpaceLayout    = "Space and layout"
	SectionLightOutdoor   = "Light and outdoor space"
	SectionCondition      = "Property condition"
	SectionBuilding       = "Building and practicalities"
	SectionOnlineResearch = "Online research"
)

type MetricDef struct {
	Key     string
	Label   string
	Unit    string
	Ideal   string
	Kind    string
	Section string
	Options []string
}

func Items() []ItemDef {
	return []ItemDef{
		{Section: SectionPreviewing, Key: "available_timeframe", Label: "Available within required timeframe", Essential: true},
		{Section: SectionPreviewing, Key: "unfurnished", Label: "Unfurnished", Essential: true},
		{Section: SectionPreviewing, Key: "bedrooms_study", Label: "3 bedrooms, or 2 bedrooms plus 1 study", Essential: true},
		{Section: SectionPreviewing, Key: "two_bathrooms", Label: "2 bathrooms", Essential: true},
		{Section: SectionPreviewing, Key: "bathtub", Label: "Bathtub", Essential: true},
		{Section: SectionPreviewing, Key: "air_conditioning", Label: "Air conditioning", Essential: true},

		{Section: SectionSpaceLayout, Key: "master_king", Label: "Master bedroom fits king bed and two bedside tables", InspectionOnly: true},
		{Section: SectionSpaceLayout, Key: "living_furniture", Label: "Living room fits existing furniture", InspectionOnly: true},
		{Section: SectionSpaceLayout, Key: "internal_laundry", Label: "Internal laundry"},
		{Section: SectionSpaceLayout, Key: "washer", Label: "Washing machine"},
		{Section: SectionSpaceLayout, Key: "dryer", Label: "Dryer"},
		{Section: SectionSpaceLayout, Key: "dishwasher", Label: "Dishwasher"},

		{Section: SectionLightOutdoor, Key: "natural_light", Label: "Good natural light", InspectionOnly: true},
		{Section: SectionLightOutdoor, Key: "orientation", Label: "Favourable window orientation"},
		{Section: SectionLightOutdoor, Key: "indoor_plants", Label: "Suitable locations for indoor plants", InspectionOnly: true},
		{Section: SectionLightOutdoor, Key: "outdoor_space", Label: "Usable balcony, courtyard or garden"},
		{Section: SectionLightOutdoor, Key: "outdoor_sunlight", Label: "Adequate outdoor sunlight", InspectionOnly: true},
		{Section: SectionLightOutdoor, Key: "privacy", Label: "Privacy from neighbouring buildings", InspectionOnly: true},

		{Section: SectionCondition, Key: "no_mould", Label: "No visible mould or dampness", InspectionOnly: true},
		{Section: SectionCondition, Key: "no_smells", Label: "No unpleasant smells", InspectionOnly: true},
		{Section: SectionCondition, Key: "ventilation", Label: "Good ventilation", InspectionOnly: true},
		{Section: SectionCondition, Key: "water_pressure", Label: "Good water pressure", InspectionOnly: true},
		{Section: SectionCondition, Key: "noise", Label: "Minimal external and neighbour noise", InspectionOnly: true},
		{Section: SectionCondition, Key: "windows_doors", Label: "Windows and doors in good condition", InspectionOnly: true},
		{Section: SectionCondition, Key: "power_outlets", Label: "Adequate power outlets", InspectionOnly: true},
		{Section: SectionCondition, Key: "ac_coverage", Label: "Air conditioning covers key rooms", InspectionOnly: true},

		{Section: SectionBuilding, Key: "pool", Label: "Pool"},
		{Section: SectionBuilding, Key: "secure_access", Label: "Secure building access"},
		{Section: SectionBuilding, Key: "parcel_location", Label: "Suitable location for parcels", InspectionOnly: true},
		{Section: SectionBuilding, Key: "lift_moving", Label: "Adequate lift and moving access", InspectionOnly: true},
		{Section: SectionBuilding, Key: "no_construction", Label: "No obvious nearby construction", InspectionOnly: true},

		{Section: SectionOnlineResearch, Key: "amenities", Label: "Nearby cafes, parks and amenities"},
		{Section: SectionOnlineResearch, Key: "neighbourhood", Label: "Safe and pleasant neighbourhood", InspectionOnly: true},
	}
}

func Metrics() []MetricDef {
	sizes := []string{"Small", "Medium", "Large"}
	return []MetricDef{
		{Key: "weekly_rent", Label: "Weekly rent", Unit: "AUD/week", Ideal: "maximum $1,200", Kind: MetricKindNumber, Section: SectionPreviewing},
		{Key: "floor_area", Label: "Internal floor area", Unit: "sqm", Ideal: "ideally 100+ sqm, excluding balcony and parking", Kind: MetricKindNumber, Section: SectionPreviewing},
		{Key: "availability", Label: "Availability date", Kind: MetricKindDate, Section: SectionPreviewing},
		{Key: "lease_duration", Label: "Lease duration", Ideal: "preferably 12 months", Kind: MetricKindText, Section: SectionPreviewing},
		{Key: "parking_slots", Label: "Parking slots", Kind: MetricKindChoice, Section: SectionPreviewing, Options: []string{"None", "1", "2"}},
		{Key: "master_dims", Label: "Master bedroom size", Ideal: "Large is ideally 3.4 x 3.5 m or larger", Kind: MetricKindChoice, Section: SectionSpaceLayout, Options: sizes},
		{Key: "second_dims", Label: "Second bedroom size", Ideal: "Large is ideally 3 x 3 m or larger", Kind: MetricKindChoice, Section: SectionSpaceLayout, Options: sizes},
		{Key: "study_dims", Label: "Study space", Ideal: "Standalone is a separate room; Medium ideally accommodates a 140-160 cm desk", Kind: MetricKindChoice, Section: SectionSpaceLayout, Options: []string{"None", "Small", "Medium", "Standalone"}},
		{Key: "wardrobe", Label: "Wardrobe space", Kind: MetricKindChoice, Section: SectionSpaceLayout, Options: []string{"None", "Small", "Medium", "Large"}},
		{Key: "kitchen_space", Label: "Kitchen space", Kind: MetricKindChoice, Section: SectionSpaceLayout, Options: sizes},
		{Key: "storage", Label: "Storage", Ideal: "Additional storage, a storage cage, or both", Kind: MetricKindChoice, Section: SectionSpaceLayout, Options: []string{"None", "Additional storage", "Storage cage", "Both"}},
		{Key: "outdoor_dims", Label: "Outdoor space", Kind: MetricKindChoice, Section: SectionLightOutdoor, Options: sizes},
		{Key: "orientation", Label: "Window and balcony orientation", Kind: MetricKindChoice, Section: SectionLightOutdoor, Options: []string{"North", "East", "South", "West", "Mixed"}},
		{Key: "cleanliness", Label: "Cleanliness", Kind: MetricKindChoice, Section: SectionCondition, Options: []string{"Bad", "Medium", "Good"}},
		{Key: "nbn", Label: "NBN", Kind: MetricKindChoice, Section: SectionBuilding, Options: []string{"None", "Available", "Embedded"}},
	}
}

func MetricByKey(key string) (MetricDef, bool) {
	for _, def := range Metrics() {
		if def.Key == key {
			return def, true
		}
	}
	return MetricDef{}, false
}

func ItemKeys() map[string]bool {
	keys := map[string]bool{}
	for _, def := range Items() {
		keys[def.Key] = true
	}
	return keys
}

func MetricKeys() map[string]bool {
	keys := map[string]bool{}
	for _, def := range Metrics() {
		keys[def.Key] = true
	}
	return keys
}

func NormalizeMetricValue(key, value string) string {
	if key == "study_dims" && value == "Large" {
		return "Standalone"
	}
	return value
}

func ValidMetricValue(def MetricDef, value string) bool {
	if strings.TrimSpace(value) == "" {
		return true
	}
	if def.Kind != MetricKindChoice {
		return true
	}
	for _, option := range def.Options {
		if value == option {
			return true
		}
	}
	return false
}

func CategoryKeys() map[string][]string {
	return map[string][]string{
		"space": {
			"bedrooms_study", "master_king", "living_furniture",
			"internal_laundry", "washer", "dryer", "dishwasher",
		},
		"location": {
			"amenities", "neighbourhood",
		},
		"value": {},
		"light": {
			"natural_light", "orientation", "indoor_plants", "outdoor_space", "outdoor_sunlight", "privacy",
		},
		"condition": {
			"no_mould", "no_smells", "ventilation", "water_pressure", "noise", "windows_doors",
			"power_outlets", "ac_coverage", "bathtub", "air_conditioning",
		},
		"building": {
			"pool", "secure_access", "parcel_location", "lift_moving", "no_construction",
		},
	}
}

func CategoryMax() map[string]float64 {
	return map[string]float64{
		"space":     25,
		"location":  20,
		"value":     20,
		"light":     15,
		"condition": 15,
		"building":  5,
	}
}
