package apply

import (
	"fmt"
	"strings"

	"housereviwer/internal/flags"
	"housereviwer/internal/models"
)

func FactsToRental(r *models.Rental, facts models.ListingFacts) {
	if facts.Address != "" {
		r.Address = facts.Address
	}
	if facts.Suburb != "" {
		r.Suburb = facts.Suburb
	}
	if facts.WeeklyRent != nil {
		r.WeeklyRent = facts.WeeklyRent
	}
	if facts.Bedrooms != nil {
		r.Bedrooms = facts.Bedrooms
	}
	if facts.Bathrooms != nil {
		r.Bathrooms = facts.Bathrooms
	}
	if facts.Parking != nil {
		r.Parking = facts.Parking
	}
	if facts.HasStudy != nil {
		r.HasStudy = facts.HasStudy
	}
	if facts.Furnished != nil {
		if *facts.Furnished {
			r.Furnished = "furnished"
		} else {
			r.Furnished = "unfurnished"
		}
	}
	if facts.Availability != "" {
		r.Availability = facts.Availability
	}
	if facts.LeaseDuration != "" {
		r.LeaseDuration = facts.LeaseDuration
	}
	if facts.FloorArea != nil {
		r.FloorArea = facts.FloorArea
	}
	if facts.ListingTitle != "" {
		r.ListingTitle = facts.ListingTitle
	}
	if facts.ListingDescription != "" {
		r.ListingDescription = facts.ListingDescription
	}
	if facts.ImageURL != "" {
		r.ImageURL = facts.ImageURL
	}
	if len(facts.InspectionTimes) > 0 {
		r.InspectionTimes = append([]string{}, facts.InspectionTimes...)
	}
}

func PrefillChecklist(items []models.ChecklistItem, rental models.Rental, facts models.ListingFacts) []models.ChecklistItem {
	out := make([]models.ChecklistItem, len(items))
	copy(out, items)
	for i := range out {
		if out[i].Source == "inspection" && out[i].Status != models.StatusUnknown {
			continue
		}
		status, note := listingStatus(out[i].Key, rental, facts)
		if status != models.StatusUnknown {
			out[i].Status = status
			out[i].Source = "listing"
			out[i].Note = note
		}
	}
	return out
}

func listingStatus(key string, rental models.Rental, facts models.ListingFacts) (models.Status, string) {
	switch key {
	case "within_budget":
		if rental.WeeklyRent == nil {
			return models.StatusUnknown, ""
		}
		if *rental.WeeklyRent <= 1200 {
			return models.StatusPass, fmt.Sprintf("Listing rent $%.0f/week.", *rental.WeeklyRent)
		}
		return models.StatusFail, fmt.Sprintf("Listing rent $%.0f/week exceeds $1,200.", *rental.WeeklyRent)
	case "available_timeframe":
		if strings.TrimSpace(rental.Availability) == "" {
			return models.StatusUnknown, ""
		}
		return models.StatusUnknown, "Availability is listed as " + rental.Availability + ". Confirm it matches the required timeframe."
	case "unfurnished":
		if facts.Furnished == nil && rental.Furnished == "" {
			return models.StatusUnknown, ""
		}
		if strings.EqualFold(rental.Furnished, "unfurnished") {
			return models.StatusPass, "Listing states unfurnished."
		}
		if strings.EqualFold(rental.Furnished, "furnished") {
			return models.StatusFail, "Listing states furnished."
		}
	case "bedrooms_study":
		st := flags.LayoutStatus(rental)
		if st == models.StatusPass {
			return st, "Listing layout meets 3 bedrooms, or 2 bedrooms plus 1 study."
		}
		if st == models.StatusFail {
			return st, "Listing layout does not meet 3 bedrooms, or 2 bedrooms plus 1 study."
		}
	case "two_bathrooms":
		if rental.Bathrooms == nil {
			return models.StatusUnknown, ""
		}
		if *rental.Bathrooms >= 2 {
			return models.StatusPass, fmt.Sprintf("Listing shows %.0f bathrooms.", *rental.Bathrooms)
		}
		return models.StatusFail, fmt.Sprintf("Listing shows %.0f bathroom(s).", *rental.Bathrooms)
	case "bathtub":
		return boolFact(facts.HasBathtub, "Listing mentions a bathtub.", "Listing states there is no bathtub.")
	case "air_conditioning":
		return boolFact(facts.HasAirConditioning, "Listing mentions air conditioning.", "Listing states there is no air conditioning.")
	case "secure_parking":
		return boolFact(facts.HasSecureParking, "Listing mentions secure parking.", "Listing states there is no secure parking.")
	case "internal_laundry":
		return boolFact(facts.HasInternalLaundry, "Listing mentions laundry.", "")
	case "washer":
		return boolFact(facts.HasWasher, "Listing mentions a washing machine.", "Listing states there is no washing machine.")
	case "dryer":
		return boolFact(facts.HasDryer, "Listing mentions a dryer.", "Listing states there is no dryer.")
	case "dishwasher":
		return boolFact(facts.HasDishwasher, "Listing mentions a dishwasher.", "Listing states there is no dishwasher.")
	case "pool":
		return boolFact(facts.HasPool, "Listing mentions a pool.", "Listing states there is no pool.")
	case "outdoor_space":
		return boolFact(facts.HasBalcony, "Listing mentions a balcony, courtyard or garden.", "")
	case "nbn":
		if facts.NBN != "" {
			return models.StatusUnknown, facts.NBN + ". Confirm reliability at inspection."
		}
	case "amenities":
		desc := strings.ToLower(rental.ListingDescription)
		if strings.Contains(desc, "cafe") || strings.Contains(desc, "shop") || strings.Contains(desc, "park") {
			return models.StatusUnknown, "Listing mentions nearby amenities. Confirm on inspection."
		}
	case "secure_access":
		desc := strings.ToLower(rental.ListingDescription + " " + strings.Join(facts.Features, " "))
		if strings.Contains(desc, "secure building") || strings.Contains(desc, "intercom") {
			return models.StatusUnknown, "Listing mentions secure building or intercom. Confirm at inspection."
		}
	}
	return models.StatusUnknown, ""
}

func AmenityStatus(key string, facts models.ListingFacts) (models.Status, string) {
	return listingStatus(key, models.Rental{}, facts)
}

func boolFact(v *bool, passNote, failNote string) (models.Status, string) {
	if v == nil {
		return models.StatusUnknown, ""
	}
	if *v {
		return models.StatusPass, passNote
	}
	if failNote == "" {
		return models.StatusUnknown, ""
	}
	return models.StatusFail, failNote
}

func PrefillMetrics(metrics []models.Metric, rental models.Rental) []models.Metric {
	return prefillMetrics(metrics, rental, false)
}

func PrefillEmptyMetrics(metrics []models.Metric, rental models.Rental) []models.Metric {
	return prefillMetrics(metrics, rental, true)
}

func prefillMetrics(metrics []models.Metric, rental models.Rental, onlyEmpty bool) []models.Metric {
	out := make([]models.Metric, len(metrics))
	copy(out, metrics)
	for i := range out {
		if onlyEmpty && strings.TrimSpace(out[i].Value) != "" {
			continue
		}
		switch out[i].Key {
		case "weekly_rent":
			if rental.WeeklyRent != nil {
				out[i].Value = fmt.Sprintf("%.0f", *rental.WeeklyRent)
			}
		case "floor_area":
			if rental.FloorArea != nil {
				out[i].Value = fmt.Sprintf("%.0f", *rental.FloorArea)
			}
		case "availability":
			if rental.Availability != "" {
				out[i].Value = rental.Availability
			}
		case "lease_duration":
			if rental.LeaseDuration != "" {
				out[i].Value = rental.LeaseDuration
			}
		}
	}
	return out
}
