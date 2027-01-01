package listings

import (
	"regexp"
	"strconv"
	"strings"

	"housereviwer/internal/models"
)

var (
	rentRe      = regexp.MustCompile(`(?i)\$\s*([0-9]{1,3}(?:,[0-9]{3})+|[0-9]{3,4})\s*(?:per week|/ ?week|pw|p/?w)`)
	bedRe       = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:bed(?:room)?s?|bedders?|bd)\b`)
	bathRe      = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:bath(?:room)?s?)\b`)
	carRe       = regexp.MustCompile(`(?i)(\d+)\s*(?:car(?:\s*space)?s?|parking|garage)`)
	studyRe     = regexp.MustCompile(`(?i)\b(\d+\s*)?(?:bedder\s*\+\s*)?study\b|\bstudy area\b|\bstudy room\b`)
	areaRe      = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:sqm|m2|m²)`)
	addressLine = regexp.MustCompile(`(?i)\d+[A-Za-z]?(?:/\d+[A-Za-z]?)?\s+[A-Za-z0-9' .\-]+,\s*[A-Za-z .\-]+,\s*(?:NSW|VIC|QLD|SA|WA|TAS|ACT|NT)\s*\d{4}`)
)

func HeuristicExtract(text string) models.ListingFacts {
	facts := models.ListingFacts{
		ListingDescription: trimDesc(text),
		Features:           []string{},
	}
	if m := addressLine.FindString(text); m != "" {
		facts.Address = strings.TrimSpace(m)
		parts := strings.Split(facts.Address, ",")
		if len(parts) >= 2 {
			facts.Suburb = strings.TrimSpace(parts[1])
		}
	}
	if m := rentRe.FindStringSubmatch(text); len(m) == 2 {
		if v, err := parseNumber(m[1]); err == nil {
			facts.WeeklyRent = &v
		}
	}
	if m := bedRe.FindStringSubmatch(text); len(m) == 2 {
		if v, err := parseNumber(m[1]); err == nil {
			facts.Bedrooms = &v
		}
	}
	if m := bathRe.FindStringSubmatch(text); len(m) == 2 {
		if v, err := parseNumber(m[1]); err == nil {
			facts.Bathrooms = &v
		}
	}
	if m := carRe.FindStringSubmatch(text); len(m) == 2 {
		if v, err := parseNumber(m[1]); err == nil {
			facts.Parking = &v
		}
	}
	if m := areaRe.FindStringSubmatch(text); len(m) == 2 {
		if v, err := parseNumber(m[1]); err == nil {
			facts.FloorArea = &v
		}
	}

	lower := strings.ToLower(text)
	if studyRe.MatchString(text) {
		facts.HasStudy = boolPtr(true)
		facts.Features = append(facts.Features, "Study")
	}
	if strings.Contains(lower, "unfurnished") {
		facts.Furnished = boolPtr(false)
	} else if strings.Contains(lower, "furnished") {
		facts.Furnished = boolPtr(true)
	}
	if strings.Contains(lower, "bathtub") || strings.Contains(lower, "bath tub") || strings.Contains(lower, "with bath") || strings.Contains(lower, "ensuite with bath") {
		facts.HasBathtub = boolPtr(true)
	}
	if strings.Contains(lower, "air conditioning") || strings.Contains(lower, "air-conditioning") || strings.Contains(lower, "air con") {
		facts.HasAirConditioning = boolPtr(true)
	}
	if strings.Contains(lower, "secure parking") || strings.Contains(lower, "secure garage") || strings.Contains(lower, "remote garage") {
		facts.HasSecureParking = boolPtr(true)
	} else if facts.Parking != nil && *facts.Parking > 0 && strings.Contains(lower, "garage") {
		facts.HasSecureParking = boolPtr(true)
	}
	if strings.Contains(lower, "internal laundry") || strings.Contains(lower, "laundry") {
		if strings.Contains(lower, "laundry") {
			facts.HasInternalLaundry = boolPtr(true)
		}
	}
	if strings.Contains(lower, "balcony") || strings.Contains(lower, "courtyard") || strings.Contains(lower, "garden") {
		facts.HasBalcony = boolPtr(true)
	}
	if strings.Contains(lower, "available now") {
		facts.Availability = "Available now"
	}
	if strings.Contains(lower, "nbn") {
		if strings.Contains(lower, "fttb") {
			facts.NBN = "nbn FTTB"
		} else {
			facts.NBN = "nbn mentioned"
		}
	}

	for _, line := range strings.Split(text, "\n") {
		if facts.ListingTitle == "" && len(line) > 12 && len(line) < 90 && !strings.Contains(strings.ToLower(line), "realestate.com") {
			facts.ListingTitle = line
		}
	}
	facts.InspectionTimes = ExtractInspectionTimesFromText(text)
	if imageURL := firstAllowedImageURL(text); imageURL != "" {
		facts.ImageURL = imageURL
	}
	return facts
}

func MergeFacts(base, overlay models.ListingFacts) models.ListingFacts {
	out := base
	if overlay.Address != "" {
		out.Address = overlay.Address
	}
	if overlay.Suburb != "" {
		out.Suburb = overlay.Suburb
	}
	if overlay.WeeklyRent != nil {
		out.WeeklyRent = overlay.WeeklyRent
	}
	if overlay.Bedrooms != nil {
		out.Bedrooms = overlay.Bedrooms
	}
	if overlay.Bathrooms != nil {
		out.Bathrooms = overlay.Bathrooms
	}
	if overlay.Parking != nil {
		out.Parking = overlay.Parking
	}
	if overlay.HasStudy != nil {
		out.HasStudy = overlay.HasStudy
	}
	if overlay.Furnished != nil {
		out.Furnished = overlay.Furnished
	}
	if overlay.Availability != "" {
		out.Availability = overlay.Availability
	}
	if overlay.LeaseDuration != "" {
		out.LeaseDuration = overlay.LeaseDuration
	}
	if overlay.FloorArea != nil {
		out.FloorArea = overlay.FloorArea
	}
	if overlay.HasBathtub != nil {
		out.HasBathtub = overlay.HasBathtub
	}
	if overlay.HasAirConditioning != nil {
		out.HasAirConditioning = overlay.HasAirConditioning
	}
	if overlay.HasSecureParking != nil {
		out.HasSecureParking = overlay.HasSecureParking
	}
	if overlay.HasInternalLaundry != nil {
		out.HasInternalLaundry = overlay.HasInternalLaundry
	}
	if overlay.HasBalcony != nil {
		out.HasBalcony = overlay.HasBalcony
	}
	if overlay.NBN != "" {
		out.NBN = overlay.NBN
	}
	if overlay.ListingTitle != "" {
		out.ListingTitle = overlay.ListingTitle
	}
	if overlay.ListingDescription != "" {
		out.ListingDescription = overlay.ListingDescription
	}
	if len(overlay.Features) > 0 {
		out.Features = overlay.Features
	}
	if overlay.ImageURL != "" {
		if allowed, ok := AllowedImageURL(overlay.ImageURL); ok {
			out.ImageURL = allowed
		}
	}
	if times := NormalizeInspectionTimes(overlay.InspectionTimes); len(times) > 0 {
		out.InspectionTimes = times
	}
	return out
}

func parseNumber(s string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
}

func boolPtr(v bool) *bool { return &v }

func trimDesc(text string) string {
	if len(text) > 4000 {
		return text[:4000]
	}
	return text
}
