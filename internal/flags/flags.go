package flags

import (
	"fmt"
	"strings"

	"housereviwer/internal/models"
)

const (
	TypeUnmet   = "unmet"
	TypeMissing = "missing"
)

func Compute(rental models.Rental, items []models.ChecklistItem, metrics []models.Metric) []models.Flag {
	byKey := map[string]models.ChecklistItem{}
	for _, item := range items {
		byKey[item.Key] = item
	}
	metricByKey := map[string]models.Metric{}
	for _, m := range metrics {
		metricByKey[m.Key] = m
	}

	var out []models.Flag

	addUnmet := func(item models.ChecklistItem, reason string) {
		out = append(out, models.Flag{
			Type:   TypeUnmet,
			Key:    item.Key,
			Label:  item.Label,
			Reason: reason,
			Source: item.Source,
		})
	}
	addMissing := func(item models.ChecklistItem, reason string) {
		out = append(out, models.Flag{
			Type:   TypeMissing,
			Key:    item.Key,
			Label:  item.Label,
			Reason: reason,
			Source: item.Source,
		})
	}

	for _, item := range items {
		switch item.Status {
		case models.StatusFail:
			if item.Essential {
				addUnmet(item, failReason(rental, item))
			}
		case models.StatusUnknown:
			addMissing(item, missingReason(item))
		}
	}

	if rent, ok := metricByKey["weekly_rent"]; ok && strings.TrimSpace(rent.Value) == "" && rental.WeeklyRent == nil {
		if item, exists := byKey["within_budget"]; exists && item.Status == models.StatusUnknown {
			// already covered by checklist unknown
			_ = item
		}
	}

	if rental.WeeklyRent != nil && *rental.WeeklyRent > 1200 {
		if item, ok := byKey["within_budget"]; ok && item.Status != models.StatusFail {
			addUnmet(item, fmt.Sprintf("Listing rent is $%.0f/week, above the $1,200 maximum.", *rental.WeeklyRent))
		}
	}

	return dedupe(out)
}

func failReason(rental models.Rental, item models.ChecklistItem) string {
	if item.Note != "" {
		return item.Note
	}
	switch item.Key {
	case "within_budget":
		if rental.WeeklyRent != nil {
			return fmt.Sprintf("Weekly rent $%.0f exceeds $1,200.", *rental.WeeklyRent)
		}
	case "unfurnished":
		if strings.EqualFold(rental.Furnished, "furnished") {
			return "Listing is marked furnished."
		}
	case "bedrooms_study":
		return layoutFailReason(rental)
	case "two_bathrooms":
		if rental.Bathrooms != nil {
			return fmt.Sprintf("Listing shows %.0f bathroom(s).", *rental.Bathrooms)
		}
	}
	return "Confirmed as not meeting this requirement."
}

func missingReason(item models.ChecklistItem) string {
	if item.InspectionOnly {
		return "Needs verification at inspection. The listing does not confirm this."
	}
	return "The listing does not state this clearly enough to mark pass or fail."
}

func layoutFailReason(rental models.Rental) string {
	beds := "?"
	if rental.Bedrooms != nil {
		beds = fmt.Sprintf("%.0f", *rental.Bedrooms)
	}
	study := "study not confirmed"
	if rental.HasStudy != nil {
		if *rental.HasStudy {
			study = "includes a study"
		} else {
			study = "no study"
		}
	}
	return fmt.Sprintf("Layout is %s bedroom(s), %s. Required: 3 bedrooms, or 2 bedrooms plus 1 study.", beds, study)
}

func LayoutStatus(rental models.Rental) models.Status {
	if rental.Bedrooms == nil {
		return models.StatusUnknown
	}
	beds := *rental.Bedrooms
	if beds >= 3 {
		return models.StatusPass
	}
	if beds >= 2 {
		if rental.HasStudy == nil {
			return models.StatusUnknown
		}
		if *rental.HasStudy {
			return models.StatusPass
		}
		return models.StatusFail
	}
	return models.StatusFail
}

func dedupe(flags []models.Flag) []models.Flag {
	seen := map[string]bool{}
	var out []models.Flag
	for _, f := range flags {
		key := f.Type + ":" + f.Key
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, f)
	}
	return out
}

func Counts(flags []models.Flag) (unmet, missing int) {
	for _, f := range flags {
		if f.Type == TypeUnmet {
			unmet++
		}
		if f.Type == TypeMissing {
			missing++
		}
	}
	return unmet, missing
}
