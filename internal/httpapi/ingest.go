package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"housereviwer/internal/apply"
	"housereviwer/internal/listings"
	"housereviwer/internal/models"
	"housereviwer/internal/store"
)

const (
	ingestMaxBody        = 256 << 10
	ingestMaxListingText = 64 << 10
	ingestMaxURL         = 2048
	ingestMaxField       = 4096
	ingestMaxShortField  = 512
	ingestMaxFeatures    = 40
	ingestMaxFeatureLen  = 200
	ingestMaxID          = 80
)

type ingestUpsertRequest struct {
	URL                string          `json:"url"`
	ListingText        string          `json:"listingText"`
	Address            string          `json:"address"`
	Suburb             string          `json:"suburb"`
	WeeklyRent         *float64        `json:"weeklyRent"`
	Bedrooms           *float64        `json:"bedrooms"`
	Bathrooms          *float64        `json:"bathrooms"`
	Parking            *float64        `json:"parking"`
	HasStudy           *bool           `json:"hasStudy"`
	Furnished          *bool           `json:"furnished"`
	Availability       string          `json:"availability"`
	LeaseDuration      string          `json:"leaseDuration"`
	FloorArea          *float64        `json:"floorArea"`
	HasBathtub         *bool           `json:"hasBathtub"`
	HasAirConditioning *bool           `json:"hasAirConditioning"`
	HasSecureParking   *bool           `json:"hasSecureParking"`
	HasInternalLaundry *bool           `json:"hasInternalLaundry"`
	HasBalcony         *bool           `json:"hasBalcony"`
	HasPool            *bool           `json:"hasPool"`
	HasWasher          *bool           `json:"hasWasher"`
	HasDryer           *bool           `json:"hasDryer"`
	HasDishwasher      *bool           `json:"hasDishwasher"`
	NBN                string          `json:"nbn"`
	ListingTitle       string          `json:"listingTitle"`
	ListingDescription string          `json:"listingDescription"`
	Features           []string        `json:"features"`
	Notes              *string         `json:"notes"`
	InspectionDate     *string         `json:"inspectionDate"`
	ImageURL           string          `json:"imageUrl"`
	FloorPlanURL       string          `json:"floorPlanUrl"`
	InspectionTimes    []string        `json:"inspectionTimes"`
	Rank               json.RawMessage `json:"rank"`
}

type ingestRentalSummary struct {
	ID               string   `json:"id"`
	URL              string   `json:"url"`
	Source           string   `json:"source"`
	Address          string   `json:"address"`
	Suburb           string   `json:"suburb"`
	WeeklyRent       *float64 `json:"weeklyRent"`
	Bedrooms         *float64 `json:"bedrooms"`
	Bathrooms        *float64 `json:"bathrooms"`
	Parking          *float64 `json:"parking"`
	HasStudy         *bool    `json:"hasStudy"`
	Furnished        string   `json:"furnished"`
	Availability     string   `json:"availability"`
	LeaseDuration    string   `json:"leaseDuration"`
	FloorArea        *float64 `json:"floorArea"`
	ListingTitle     string   `json:"listingTitle"`
	ScrapeStatus     string   `json:"scrapeStatus"`
	InspectionDate   string   `json:"inspectionDate"`
	InspectionStatus string   `json:"inspectionStatus"`
	ImageURL         string   `json:"imageUrl"`
	FloorPlanURL     string   `json:"floorPlanUrl"`
	FloorPlanStored  bool     `json:"floorPlanStored"`
	InspectionTimes  []string `json:"inspectionTimes"`
	Notes            string   `json:"notes"`
	Score            *float64 `json:"score"`
	ScoreProvisional bool     `json:"scoreProvisional"`
	UnmetCount       int      `json:"unmetCount"`
	MissingCount     int      `json:"missingCount"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
	Rank             *int     `json:"rank"`
}

func (s *Server) ingestGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setIngestHeaders(w)
		if s.Ingest == nil || !s.Ingest.Enabled() {
			writeError(w, http.StatusServiceUnavailable, "ingest API is not configured")
			return
		}
		ip := clientIP(r)
		if s.ingestLimiter().blockedFailedAuth(ip) {
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		if !s.Ingest.ValidBearer(r) {
			s.ingestLimiter().recordFailedAuth(ip)
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		s.ingestLimiter().resetFailedAuth(ip)
		next.ServeHTTP(w, r)
	})
}

func setIngestHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
}

func (s *Server) ingestLimiter() *rateLimiter {
	s.limitOnce.Do(func() {
		if s.IngestLimit == nil {
			s.IngestLimit = newRateLimiter()
		}
	})
	return s.IngestLimit
}

func (s *Server) ingestHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) ingestListRentals(w http.ResponseWriter, r *http.Request) {
	if rawURL := strings.TrimSpace(r.URL.Query().Get("url")); rawURL != "" {
		if len(rawURL) > ingestMaxURL {
			writeError(w, http.StatusBadRequest, "invalid url")
			return
		}
		source, parsed, err := listings.AllowedURL(rawURL)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid url")
			return
		}
		_ = source
		rental, err := s.Store.FindRentalByURL(rawURL, parsed.String())
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusOK, []ingestRentalSummary{})
			return
		}
		if err != nil {
			s.ingestInternalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, []ingestRentalSummary{summarizeRental(rental)})
		return
	}

	items, err := s.Store.ListRentals()
	if err != nil {
		s.ingestInternalError(w, err)
		return
	}
	out := make([]ingestRentalSummary, 0, len(items))
	for _, item := range items {
		out = append(out, summarizeRental(item))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) ingestGetRental(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > ingestMaxID {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if _, err := s.Store.GetRental(id); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	} else if err != nil {
		s.ingestInternalError(w, err)
		return
	}
	if err := s.Store.EnsureChecklist(id); err != nil {
		s.ingestInternalError(w, err)
		return
	}
	if err := s.Store.EnsureMetrics(id); err != nil {
		s.ingestInternalError(w, err)
		return
	}
	detail, err := s.Store.GetDetail(id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if err != nil {
		s.ingestInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sanitizeIngestDetail(detail))
}

func (s *Server) ingestUpsertRental(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeError(w, http.StatusBadRequest, "content type must be application/json")
		return
	}
	var body ingestUpsertRequest
	if err := decodeStrictJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := validateIngestRequest(&body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rankPresent, rank, err := parseRankJSON(body.Rank)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	source, parsed, err := listings.AllowedURL(body.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid url")
		return
	}
	canonical := parsed.String()

	rental, err := s.Store.FindRentalByURL(strings.TrimSpace(body.URL), canonical)
	created := false
	if err == sql.ErrNoRows {
		rental, err = s.Store.CreateRentalShell(canonical, source)
		if err != nil {
			s.ingestInternalError(w, err)
			return
		}
		created = true
	} else if err != nil {
		s.ingestInternalError(w, err)
		return
	}

	detail, err := s.ingestFromAgent(r, rental, body)
	if err != nil {
		s.ingestInternalError(w, err)
		return
	}
	if rankPresent {
		if err := s.Store.SetRank(detail.Rental.ID, rank); err != nil {
			if errors.Is(err, store.ErrInvalidRank) {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			s.ingestInternalError(w, err)
			return
		}
		detail, err = s.Store.GetDetail(detail.Rental.ID)
		if err != nil {
			s.ingestInternalError(w, err)
			return
		}
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{
		"created": created,
		"detail":  sanitizeIngestDetail(detail),
	})
}

func (s *Server) ingestFromAgent(r *http.Request, rental models.Rental, body ingestUpsertRequest) (models.RentalDetail, error) {
	facts := body.listingFacts()
	text := strings.TrimSpace(body.ListingText)
	html := ""
	status := "agent"
	scrapeErr := ""

	if text != "" {
		extracted := listings.HeuristicExtract(text)
		if !listingFactsHaveValues(facts) && s.AI != nil && s.AI.Enabled() {
			aiFacts, err := s.AI.ExtractListing(r.Context(), rental.Source, rental.URL, text)
			if err != nil {
				log.Printf("ingest extract failed for %s: %v", rental.ID, err)
				scrapeErr = "listing could not be fully extracted"
			} else {
				extracted = listings.MergeFacts(extracted, aiFacts)
				status = "agent+gpt"
			}
		}
		facts = listings.MergeFacts(extracted, facts)
		rental.RawExtract = text
	} else if !listingFactsHaveValues(facts) {
		fetched := listings.FetchPage(rental.URL)
		if fetched.Source != "" {
			rental.Source = fetched.Source
		}
		if fetched.Blocked || fetched.Error != "" && fetched.Text == "" {
			rental.ScrapeStatus = "blocked"
			rental.ScrapeError = "listing page could not be read automatically"
			rental.RawExtract = fetched.Text
			keptFloorPlan := rental.FloorPlanURL
			apply.FactsToRental(&rental, facts)
			if rental.FloorPlanURL == "" {
				rental.FloorPlanURL = keptFloorPlan
			}
			if err := s.Store.SaveRental(rental); err != nil {
				return models.RentalDetail{}, err
			}
			_ = s.Store.RecomputeFlags(rental.ID)
			return s.Store.GetDetail(rental.ID)
		}
		text = fetched.Text
		html = fetched.HTML
		rental.RawExtract = text
		facts = listings.HeuristicExtract(text)
		if s.AI != nil && s.AI.Enabled() {
			aiFacts, err := s.AI.ExtractListing(r.Context(), rental.Source, rental.URL, text)
			if err != nil {
				log.Printf("ingest fetch extract failed for %s: %v", rental.ID, err)
				scrapeErr = "listing could not be fully extracted"
			} else {
				facts = listings.MergeFacts(facts, aiFacts)
				status = "extracted+gpt"
			}
		} else {
			status = "extracted"
		}
		facts = listings.MergeFacts(facts, body.listingFacts())
	}

	keptFloorPlan := rental.FloorPlanURL
	skipFetch := strings.TrimSpace(body.ListingText) != "" || strings.TrimSpace(body.ImageURL) != "" || strings.TrimSpace(body.FloorPlanURL) != ""
	facts = fillListingMedia(rental.URL, facts, html, text, skipFetch)
	apply.FactsToRental(&rental, facts)
	if rental.FloorPlanURL == "" {
		rental.FloorPlanURL = keptFloorPlan
	}
	raw, _ := json.Marshal(facts)
	rental.ListingJSON = string(raw)
	rental.ScrapeStatus = status
	rental.ScrapeError = scrapeErr
	if body.Notes != nil {
		rental.Notes = strings.TrimSpace(*body.Notes)
	}
	if body.InspectionDate != nil {
		rental.InspectionDate = strings.TrimSpace(*body.InspectionDate)
	}
	if err := s.Store.SaveRental(rental); err != nil {
		return models.RentalDetail{}, err
	}

	items, err := s.Store.Checklist(rental.ID)
	if err != nil {
		return models.RentalDetail{}, err
	}
	items = apply.PrefillChecklist(items, rental, facts)
	if err := s.Store.ReplaceChecklist(items); err != nil {
		return models.RentalDetail{}, err
	}
	metrics, err := s.Store.Metrics(rental.ID)
	if err != nil {
		return models.RentalDetail{}, err
	}
	metrics = apply.PrefillMetrics(metrics, rental, facts)
	if err := s.Store.ReplaceMetrics(metrics); err != nil {
		return models.RentalDetail{}, err
	}
	if err := s.Store.RecomputeFlags(rental.ID); err != nil {
		return models.RentalDetail{}, err
	}
	return s.Store.GetDetail(rental.ID)
}

func (body ingestUpsertRequest) listingFacts() models.ListingFacts {
	return models.ListingFacts{
		Address:            strings.TrimSpace(body.Address),
		Suburb:             strings.TrimSpace(body.Suburb),
		WeeklyRent:         body.WeeklyRent,
		Bedrooms:           body.Bedrooms,
		Bathrooms:          body.Bathrooms,
		Parking:            body.Parking,
		HasStudy:           body.HasStudy,
		Furnished:          body.Furnished,
		Availability:       strings.TrimSpace(body.Availability),
		LeaseDuration:      strings.TrimSpace(body.LeaseDuration),
		FloorArea:          body.FloorArea,
		HasBathtub:         body.HasBathtub,
		HasAirConditioning: body.HasAirConditioning,
		HasSecureParking:   body.HasSecureParking,
		HasInternalLaundry: body.HasInternalLaundry,
		HasBalcony:         body.HasBalcony,
		HasPool:            body.HasPool,
		HasWasher:          body.HasWasher,
		HasDryer:           body.HasDryer,
		HasDishwasher:      body.HasDishwasher,
		NBN:                strings.TrimSpace(body.NBN),
		ListingTitle:       strings.TrimSpace(body.ListingTitle),
		ListingDescription: strings.TrimSpace(body.ListingDescription),
		Features:           body.Features,
		ImageURL:           strings.TrimSpace(body.ImageURL),
		FloorPlanURL:       strings.TrimSpace(body.FloorPlanURL),
		InspectionTimes:    listings.NormalizeInspectionTimes(body.InspectionTimes),
	}
}

func fillListingMedia(listingURL string, facts models.ListingFacts, html, text string, skipFetch bool) models.ListingFacts {
	facts = listings.EnrichFacts(facts, html, text)
	if skipFetch || html != "" || (facts.ImageURL != "" && len(facts.InspectionTimes) > 0) {
		return facts
	}
	fetched := listings.FetchPage(listingURL)
	if fetched.Blocked || (fetched.Error != "" && fetched.HTML == "" && fetched.Text == "") {
		return facts
	}
	return listings.EnrichFacts(facts, fetched.HTML, fetched.Text)
}

func listingFactsHaveValues(f models.ListingFacts) bool {
	return f.Address != "" || f.Suburb != "" || f.WeeklyRent != nil || f.Bedrooms != nil || f.Bathrooms != nil ||
		f.Parking != nil || f.HasStudy != nil || f.Furnished != nil || f.Availability != "" || f.LeaseDuration != "" ||
		f.FloorArea != nil || f.HasBathtub != nil || f.HasAirConditioning != nil || f.HasSecureParking != nil ||
		f.HasInternalLaundry != nil || f.HasBalcony != nil || f.HasPool != nil || f.HasWasher != nil ||
		f.HasDryer != nil || f.HasDishwasher != nil || f.NBN != "" || f.ListingTitle != "" ||
		f.ListingDescription != "" || len(f.Features) > 0 || f.ImageURL != "" || f.FloorPlanURL != "" || len(f.InspectionTimes) > 0
}

func validateIngestRequest(body *ingestUpsertRequest) error {
	body.URL = strings.TrimSpace(body.URL)
	if body.URL == "" {
		return errors.New("url is required")
	}
	if len(body.URL) > ingestMaxURL {
		return errors.New("url is too long")
	}
	if err := checkLen("listingText", body.ListingText, ingestMaxListingText); err != nil {
		return err
	}
	if err := checkLen("address", body.Address, ingestMaxShortField); err != nil {
		return err
	}
	if err := checkLen("suburb", body.Suburb, ingestMaxShortField); err != nil {
		return err
	}
	if err := checkLen("availability", body.Availability, ingestMaxShortField); err != nil {
		return err
	}
	if err := checkLen("leaseDuration", body.LeaseDuration, ingestMaxShortField); err != nil {
		return err
	}
	if err := checkLen("nbn", body.NBN, ingestMaxShortField); err != nil {
		return err
	}
	if err := checkLen("listingTitle", body.ListingTitle, ingestMaxShortField); err != nil {
		return err
	}
	if err := checkLen("listingDescription", body.ListingDescription, ingestMaxField); err != nil {
		return err
	}
	if body.Notes != nil {
		if err := checkLen("notes", *body.Notes, ingestMaxField); err != nil {
			return err
		}
	}
	if body.InspectionDate != nil {
		if err := checkLen("inspectionDate", *body.InspectionDate, 64); err != nil {
			return err
		}
	}
	if strings.TrimSpace(body.ImageURL) != "" {
		if err := checkLen("imageUrl", body.ImageURL, listings.MaxImageURLLen); err != nil {
			return err
		}
		if _, ok := listings.AllowedImageURL(body.ImageURL); !ok {
			return errors.New("imageUrl is invalid")
		}
	}
	if strings.TrimSpace(body.FloorPlanURL) != "" {
		if err := checkLen("floorPlanUrl", body.FloorPlanURL, listings.MaxImageURLLen); err != nil {
			return err
		}
		if _, ok := listings.AllowedImageURL(body.FloorPlanURL); !ok {
			return errors.New("floorPlanUrl is invalid")
		}
	}
	if len(body.InspectionTimes) > listings.MaxInspectionTimes {
		return errors.New("too many inspectionTimes")
	}
	for _, item := range body.InspectionTimes {
		if utf8.RuneCountInString(strings.TrimSpace(item)) > listings.MaxInspectionTimeLen {
			return errors.New("inspectionTimes item is too long")
		}
	}
	if err := checkNumber("weeklyRent", body.WeeklyRent, 0, 20000); err != nil {
		return err
	}
	if err := checkNumber("bedrooms", body.Bedrooms, 0, 20); err != nil {
		return err
	}
	if err := checkNumber("bathrooms", body.Bathrooms, 0, 20); err != nil {
		return err
	}
	if err := checkNumber("parking", body.Parking, 0, 20); err != nil {
		return err
	}
	if err := checkNumber("floorArea", body.FloorArea, 0, 2000); err != nil {
		return err
	}
	if len(body.Features) > ingestMaxFeatures {
		return errors.New("too many features")
	}
	cleaned := make([]string, 0, len(body.Features))
	for _, feature := range body.Features {
		feature = strings.TrimSpace(feature)
		if feature == "" {
			continue
		}
		if utf8.RuneCountInString(feature) > ingestMaxFeatureLen {
			return errors.New("feature is too long")
		}
		cleaned = append(cleaned, feature)
	}
	body.Features = cleaned
	return nil
}

func checkLen(name, value string, max int) error {
	if len(value) > max {
		return errors.New(name + " is too long")
	}
	return nil
}

func checkNumber(name string, value *float64, min, max float64) error {
	if value == nil {
		return nil
	}
	if math.IsNaN(*value) || math.IsInf(*value, 0) || *value < min || *value > max {
		return errors.New(name + " is out of range")
	}
	return nil
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, ingestMaxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing json")
	}
	return nil
}

func summarizeRental(r models.Rental) ingestRentalSummary {
	return ingestRentalSummary{
		ID:               r.ID,
		URL:              r.URL,
		Source:           r.Source,
		Address:          r.Address,
		Suburb:           r.Suburb,
		WeeklyRent:       r.WeeklyRent,
		Bedrooms:         r.Bedrooms,
		Bathrooms:        r.Bathrooms,
		Parking:          r.Parking,
		HasStudy:         r.HasStudy,
		Furnished:        r.Furnished,
		Availability:     r.Availability,
		LeaseDuration:    r.LeaseDuration,
		FloorArea:        r.FloorArea,
		ListingTitle:     r.ListingTitle,
		ScrapeStatus:     r.ScrapeStatus,
		InspectionDate:   r.InspectionDate,
		InspectionStatus: models.NormalizeInspectionStatus(r.InspectionStatus),
		ImageURL:         r.ImageURL,
		FloorPlanURL:     r.FloorPlanURL,
		FloorPlanStored:  r.FloorPlanStored,
		InspectionTimes:  inspectionTimesOrEmpty(r.InspectionTimes),
		Notes:            r.Notes,
		Score:            r.Score,
		ScoreProvisional: r.ScoreProvisional,
		UnmetCount:       r.UnmetCount,
		MissingCount:     r.MissingCount,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
		Rank:             r.Rank,
	}
}

func (s *Server) ingestPatchRental(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeError(w, http.StatusBadRequest, "content type must be application/json")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > ingestMaxID {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if _, err := s.Store.GetRental(id); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "rental not found")
			return
		}
		s.ingestInternalError(w, err)
		return
	}
	var body struct {
		Rank json.RawMessage `json:"rank"`
	}
	if err := decodeStrictJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	rankPresent, rank, err := parseRankJSON(body.Rank)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !rankPresent {
		writeError(w, http.StatusBadRequest, "rank is required")
		return
	}
	if err := s.Store.SetRank(id, rank); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "rental not found")
			return
		}
		if errors.Is(err, store.ErrInvalidRank) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.ingestInternalError(w, err)
		return
	}
	detail, err := s.Store.GetDetail(id)
	if err != nil {
		s.ingestInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sanitizeIngestDetail(detail))
}

func sanitizeIngestDetail(detail models.RentalDetail) models.RentalDetail {
	detail.Rental.RawExtract = ""
	if detail.Rental.ScrapeError != "" {
		detail.Rental.ScrapeError = "listing could not be fully extracted"
	}
	detail.Rental.InspectionTimes = inspectionTimesOrEmpty(detail.Rental.InspectionTimes)
	return detail
}

func (s *Server) ingestInternalError(w http.ResponseWriter, err error) {
	log.Printf("ingest error: %v", err)
	writeError(w, http.StatusInternalServerError, "request failed")
}

func inspectionTimesOrEmpty(times []string) []string {
	if times == nil {
		return []string{}
	}
	return times
}
