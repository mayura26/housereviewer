package checklist

type ItemDef struct {
	Section        string
	Key            string
	Label          string
	Essential      bool
	InspectionOnly bool
}

type MetricDef struct {
	Key   string
	Label string
	Unit  string
	Ideal string
}

func Items() []ItemDef {
	return []ItemDef{
		{Section: "Essential requirements", Key: "within_budget", Label: "Within budget (maximum $1,200/week)", Essential: true},
		{Section: "Essential requirements", Key: "available_timeframe", Label: "Available within required timeframe", Essential: true},
		{Section: "Essential requirements", Key: "unfurnished", Label: "Unfurnished", Essential: true},
		{Section: "Essential requirements", Key: "bedrooms_study", Label: "3 bedrooms, or 2 bedrooms plus 1 study", Essential: true},
		{Section: "Essential requirements", Key: "two_bathrooms", Label: "2 bathrooms", Essential: true},
		{Section: "Essential requirements", Key: "bathtub", Label: "Bathtub", Essential: true},
		{Section: "Essential requirements", Key: "air_conditioning", Label: "Air conditioning", Essential: true},
		{Section: "Essential requirements", Key: "secure_parking", Label: "Secure parking", Essential: true},

		{Section: "Space and layout", Key: "master_king", Label: "Master bedroom fits king bed and two bedside tables", InspectionOnly: true},
		{Section: "Space and layout", Key: "usable_study", Label: "Usable study space", InspectionOnly: true},
		{Section: "Space and layout", Key: "wardrobe", Label: "Adequate wardrobe space", InspectionOnly: true},
		{Section: "Space and layout", Key: "living_furniture", Label: "Living room fits existing furniture", InspectionOnly: true},
		{Section: "Space and layout", Key: "kitchen_storage", Label: "Adequate kitchen bench and cupboard space", InspectionOnly: true},
		{Section: "Space and layout", Key: "internal_laundry", Label: "Internal laundry"},
		{Section: "Space and layout", Key: "additional_storage", Label: "Additional storage", InspectionOnly: true},

		{Section: "Light and outdoor space", Key: "natural_light", Label: "Good natural light", InspectionOnly: true},
		{Section: "Light and outdoor space", Key: "orientation", Label: "Favourable window orientation"},
		{Section: "Light and outdoor space", Key: "indoor_plants", Label: "Suitable locations for indoor plants", InspectionOnly: true},
		{Section: "Light and outdoor space", Key: "outdoor_space", Label: "Usable balcony, courtyard or garden"},
		{Section: "Light and outdoor space", Key: "outdoor_sunlight", Label: "Adequate outdoor sunlight", InspectionOnly: true},
		{Section: "Light and outdoor space", Key: "privacy", Label: "Privacy from neighbouring buildings", InspectionOnly: true},

		{Section: "Property condition", Key: "no_mould", Label: "No visible mould or dampness", InspectionOnly: true},
		{Section: "Property condition", Key: "no_smells", Label: "No unpleasant smells", InspectionOnly: true},
		{Section: "Property condition", Key: "ventilation", Label: "Good ventilation", InspectionOnly: true},
		{Section: "Property condition", Key: "water_pressure", Label: "Good water pressure", InspectionOnly: true},
		{Section: "Property condition", Key: "noise", Label: "Minimal external and neighbour noise", InspectionOnly: true},
		{Section: "Property condition", Key: "windows_doors", Label: "Windows and doors in good condition", InspectionOnly: true},
		{Section: "Property condition", Key: "power_outlets", Label: "Adequate power outlets", InspectionOnly: true},
		{Section: "Property condition", Key: "ac_coverage", Label: "Air conditioning covers key rooms", InspectionOnly: true},

		{Section: "Location and convenience", Key: "cycle_alexandria", Label: "Easy cycling commute to Alexandria"},
		{Section: "Location and convenience", Key: "commute_unsw", Label: "Convenient commute to UNSW / hospital"},
		{Section: "Location and convenience", Key: "transport_cbd", Label: "Good public transport to CBD"},
		{Section: "Location and convenience", Key: "supermarket", Label: "Supermarket within walking distance"},
		{Section: "Location and convenience", Key: "amenities", Label: "Nearby cafes, parks and amenities"},
		{Section: "Location and convenience", Key: "neighbourhood", Label: "Safe and pleasant neighbourhood", InspectionOnly: true},

		{Section: "Building and practicalities", Key: "nbn", Label: "Reliable NBN connectivity"},
		{Section: "Building and practicalities", Key: "secure_access", Label: "Secure building access"},
		{Section: "Building and practicalities", Key: "lift_moving", Label: "Adequate lift and moving access", InspectionOnly: true},
		{Section: "Building and practicalities", Key: "parking_access", Label: "Accessible parking space", InspectionOnly: true},
		{Section: "Building and practicalities", Key: "no_construction", Label: "No obvious nearby construction", InspectionOnly: true},
		{Section: "Building and practicalities", Key: "strata", Label: "Reasonable strata restrictions", InspectionOnly: true},
	}
}

func Metrics() []MetricDef {
	return []MetricDef{
		{Key: "weekly_rent", Label: "Weekly rent", Unit: "AUD/week", Ideal: "maximum $1,200"},
		{Key: "floor_area", Label: "Internal floor area", Unit: "sqm", Ideal: "ideally 100+ sqm, excluding balcony and parking"},
		{Key: "master_dims", Label: "Master bedroom dimensions", Ideal: "ideally 3.4 x 3.5 m or larger"},
		{Key: "second_dims", Label: "Second bedroom dimensions", Ideal: "ideally 3 x 3 m or larger"},
		{Key: "study_dims", Label: "Study space dimensions", Ideal: "ideally accommodates 140-160 cm desk"},
		{Key: "outdoor_dims", Label: "Outdoor space dimensions"},
		{Key: "orientation", Label: "Window and balcony orientation"},
		{Key: "cycle_alexandria", Label: "Cycling commute to Alexandria", Unit: "min", Ideal: "ideally under 20 min"},
		{Key: "commute_unsw", Label: "Commute to UNSW / hospital"},
		{Key: "commute_cbd", Label: "Commute to CBD"},
		{Key: "supermarket_walk", Label: "Walking time to supermarket", Unit: "min", Ideal: "ideally under 10 min"},
		{Key: "availability", Label: "Availability date"},
		{Key: "lease_duration", Label: "Lease duration", Ideal: "preferably 12 months"},
	}
}

func CategoryKeys() map[string][]string {
	return map[string][]string{
		"space": {
			"bedrooms_study", "master_king", "usable_study", "wardrobe", "living_furniture",
			"kitchen_storage", "internal_laundry", "additional_storage",
		},
		"location": {
			"cycle_alexandria", "commute_unsw", "transport_cbd", "supermarket", "amenities", "neighbourhood",
		},
		"value": {
			"within_budget",
		},
		"light": {
			"natural_light", "orientation", "indoor_plants", "outdoor_space", "outdoor_sunlight", "privacy",
		},
		"condition": {
			"no_mould", "no_smells", "ventilation", "water_pressure", "noise", "windows_doors",
			"power_outlets", "ac_coverage", "bathtub", "air_conditioning",
		},
		"building": {
			"secure_parking", "nbn", "secure_access", "lift_moving", "parking_access", "no_construction", "strata",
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
