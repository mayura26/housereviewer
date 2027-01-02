package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"housereviwer/internal/checklist"
	"housereviwer/internal/flags"
	"housereviwer/internal/ids"
	"housereviwer/internal/models"
)

type Store struct {
	DB *sql.DB
}

const rentalColumns = `id, url, source, address, suburb, weekly_rent, bedrooms, bathrooms, parking, has_study, furnished, availability, lease_duration, floor_area, listing_title, listing_description, listing_json, raw_extract, scrape_status, scrape_error, inspection_date, inspection_booked, inspection_status, image_url, inspection_times, floor_plan_url, floor_plan_layout, notes, score, score_provisional, unmet_count, missing_count, recommendation, strengths, concerns, created_at, updated_at, rank`

var ErrInvalidRank = errors.New("rank must be at least 1")

func New(db *sql.DB) *Store {
	return &Store{DB: db}
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func (s *Store) ListRentals() ([]models.Rental, error) {
	rows, err := s.DB.Query(`SELECT ` + rentalColumns + ` FROM rentals ORDER BY CASE WHEN rank IS NULL THEN 1 ELSE 0 END, rank ASC, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Rental
	for rows.Next() {
		r, err := scanRental(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []models.Rental{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.markFloorPlanStoredList(out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) GetRental(id string) (models.Rental, error) {
	row := s.DB.QueryRow(`SELECT `+rentalColumns+` FROM rentals WHERE id = ?`, id)
	rental, err := scanRental(row)
	if err != nil {
		return rental, err
	}
	if err := s.markFloorPlanStored(&rental); err != nil {
		return models.Rental{}, err
	}
	return rental, nil
}

func (s *Store) FindRentalByURL(urls ...string) (models.Rental, error) {
	seen := map[string]bool{}
	var lastErr error
	for _, rawURL := range urls {
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" || seen[rawURL] {
			continue
		}
		seen[rawURL] = true
		row := s.DB.QueryRow(`SELECT `+rentalColumns+` FROM rentals WHERE url = ? ORDER BY updated_at DESC LIMIT 1`, rawURL)
		rental, err := scanRental(row)
		if err == nil {
			if err := s.markFloorPlanStored(&rental); err != nil {
				return models.Rental{}, err
			}
			return rental, nil
		}
		lastErr = err
		if err != sql.ErrNoRows {
			return models.Rental{}, err
		}
	}
	if lastErr == nil {
		lastErr = sql.ErrNoRows
	}
	return models.Rental{}, lastErr
}

func (s *Store) GetDetail(id string) (models.RentalDetail, error) {
	rental, err := s.GetRental(id)
	if err != nil {
		return models.RentalDetail{}, err
	}
	items, err := s.Checklist(id)
	if err != nil {
		return models.RentalDetail{}, err
	}
	metrics, err := s.Metrics(id)
	if err != nil {
		return models.RentalDetail{}, err
	}
	fl, err := s.Flags(id)
	if err != nil {
		return models.RentalDetail{}, err
	}
	score, err := s.Score(id)
	if err != nil && err != sql.ErrNoRows {
		return models.RentalDetail{}, err
	}
	detail := models.RentalDetail{Rental: rental, Checklist: items, Metrics: metrics, Flags: fl}
	if err == nil {
		detail.Score = &score
	}
	return detail, nil
}

func (s *Store) CreateRentalShell(url, source string) (models.Rental, error) {
	id := ids.New()
	ts := now()
	r := models.Rental{
		ID:               id,
		URL:              url,
		Source:           source,
		ScrapeStatus:     "pending",
		InspectionStatus: models.InspectionStatusNo,
		InspectionTimes:  []string{},
		FloorPlanLayout:  models.EmptyFloorPlanLayout(),
		CreatedAt:        ts,
		UpdatedAt:        ts,
	}
	_, err := s.DB.Exec(`INSERT INTO rentals (id, url, source, scrape_status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		r.ID, r.URL, r.Source, r.ScrapeStatus, r.CreatedAt, r.UpdatedAt)
	if err != nil {
		return r, err
	}
	if err := s.seedChecklist(id); err != nil {
		return r, err
	}
	if err := s.seedMetrics(id); err != nil {
		return r, err
	}
	return r, s.RecomputeFlags(id)
}

func (s *Store) seedChecklist(rentalID string) error {
	for i, def := range checklist.Items() {
		_, err := s.DB.Exec(`INSERT INTO checklist_items (id, rental_id, section, item_key, label, essential, inspection_only, status, source, note, sort_order) VALUES (?, ?, ?, ?, ?, ?, ?, 'UNKNOWN', 'listing', '', ?)`,
			ids.New(), rentalID, def.Section, def.Key, def.Label, boolInt(def.Essential), boolInt(def.InspectionOnly), i)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) seedMetrics(rentalID string) error {
	for _, def := range checklist.Metrics() {
		_, err := s.DB.Exec(`INSERT INTO metrics (id, rental_id, metric_key, label, value, unit, ideal, note) VALUES (?, ?, ?, ?, '', ?, ?, '')`,
			ids.New(), rentalID, def.Key, def.Label, def.Unit, def.Ideal)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SaveRental(r models.Rental) error {
	r.UpdatedAt = now()
	times, _ := json.Marshal(normalizeInspectionTimes(r.InspectionTimes))
	status := models.NormalizeInspectionStatus(r.InspectionStatus)
	_, err := s.DB.Exec(`UPDATE rentals SET url=?, source=?, address=?, suburb=?, weekly_rent=?, bedrooms=?, bathrooms=?, parking=?, has_study=?, furnished=?, availability=?, lease_duration=?, floor_area=?, listing_title=?, listing_description=?, listing_json=?, raw_extract=?, scrape_status=?, scrape_error=?, inspection_date=?, inspection_booked=?, inspection_status=?, image_url=?, inspection_times=?, floor_plan_url=?, notes=?, score=?, score_provisional=?, unmet_count=?, missing_count=?, recommendation=?, strengths=?, concerns=?, updated_at=? WHERE id=?`,
		r.URL, r.Source, r.Address, r.Suburb, r.WeeklyRent, r.Bedrooms, r.Bathrooms, r.Parking, boolPtrInt(r.HasStudy), r.Furnished, r.Availability, r.LeaseDuration, r.FloorArea, r.ListingTitle, r.ListingDescription, r.ListingJSON, r.RawExtract, r.ScrapeStatus, r.ScrapeError, r.InspectionDate, boolInt(models.InspectionBookedFromStatus(status)), status, r.ImageURL, string(times), r.FloorPlanURL, r.Notes, r.Score, boolInt(r.ScoreProvisional), r.UnmetCount, r.MissingCount, r.Recommendation, r.Strengths, r.Concerns, r.UpdatedAt, r.ID)
	return err
}

func normalizeInspectionTimes(times []string) []string {
	if times == nil {
		return []string{}
	}
	return times
}

func (s *Store) Checklist(rentalID string) ([]models.ChecklistItem, error) {
	rows, err := s.DB.Query(`SELECT id, rental_id, section, item_key, label, essential, inspection_only, status, source, note, sort_order FROM checklist_items WHERE rental_id = ? ORDER BY sort_order`, rentalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ChecklistItem
	for rows.Next() {
		var item models.ChecklistItem
		var essential, inspection int
		var status string
		if err := rows.Scan(&item.ID, &item.RentalID, &item.Section, &item.Key, &item.Label, &essential, &inspection, &status, &item.Source, &item.Note, &item.SortOrder); err != nil {
			return nil, err
		}
		item.Essential = essential == 1
		item.InspectionOnly = inspection == 1
		item.Status = models.Status(status)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) Metrics(rentalID string) ([]models.Metric, error) {
	rows, err := s.DB.Query(`SELECT id, rental_id, metric_key, label, COALESCE(value, ''), unit, ideal, note FROM metrics WHERE rental_id = ?`, rentalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byKey := map[string]models.Metric{}
	for rows.Next() {
		var m models.Metric
		if err := rows.Scan(&m.ID, &m.RentalID, &m.Key, &m.Label, &m.Value, &m.Unit, &m.Ideal, &m.Note); err != nil {
			return nil, err
		}
		byKey[m.Key] = attachMetricDef(m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]models.Metric, 0, len(checklist.Metrics()))
	seen := map[string]bool{}
	for _, def := range checklist.Metrics() {
		if m, ok := byKey[def.Key]; ok {
			out = append(out, m)
			seen[def.Key] = true
		}
	}
	for key, m := range byKey {
		if !seen[key] {
			out = append(out, m)
		}
	}
	return out, nil
}

func attachMetricDef(m models.Metric) models.Metric {
	def, ok := checklist.MetricByKey(m.Key)
	if !ok {
		return m
	}
	m.Label = def.Label
	m.Unit = def.Unit
	m.Ideal = def.Ideal
	m.Kind = def.Kind
	m.Section = def.Section
	if len(def.Options) > 0 {
		m.Options = append([]string{}, def.Options...)
	}
	return m
}

func (s *Store) RefreshMetricDefs() error {
	rows, err := s.DB.Query(`SELECT id, metric_key, COALESCE(label, ''), COALESCE(unit, ''), COALESCE(ideal, ''), COALESCE(value, '') FROM metrics`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		id    string
		key   string
		label string
		unit  string
		ideal string
		value string
	}
	var items []row
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.id, &item.key, &item.label, &item.unit, &item.ideal, &item.value); err != nil {
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range items {
		def, ok := checklist.MetricByKey(item.key)
		if !ok {
			if _, err := s.DB.Exec(`DELETE FROM metrics WHERE id=?`, item.id); err != nil {
				return err
			}
			continue
		}
		value := checklist.NormalizeMetricValue(item.key, item.value)
		if !checklist.ValidMetricValue(def, value) {
			value = ""
		}
		if item.label == def.Label && item.unit == def.Unit && item.ideal == def.Ideal && item.value == value {
			continue
		}
		if _, err := s.DB.Exec(`UPDATE metrics SET label=?, unit=?, ideal=?, value=? WHERE id=?`, def.Label, def.Unit, def.Ideal, value, item.id); err != nil {
			return err
		}
	}
	rentals, err := s.ListRentals()
	if err != nil {
		return err
	}
	for _, rental := range rentals {
		if err := s.EnsureMetrics(rental.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) RefreshChecklistDefs() error {
	rentals, err := s.ListRentals()
	if err != nil {
		return err
	}
	for _, rental := range rentals {
		changed, err := s.refreshChecklistForRental(rental.ID)
		if err != nil {
			return err
		}
		if err := s.EnsureMetrics(rental.ID); err != nil {
			return err
		}
		if changed {
			if err := s.RecomputeFlags(rental.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) EnsureChecklist(rentalID string) error {
	_, err := s.refreshChecklistForRental(rentalID)
	return err
}

func (s *Store) EnsureMetrics(rentalID string) error {
	rows, err := s.DB.Query(`SELECT metric_key FROM metrics WHERE rental_id = ?`, rentalID)
	if err != nil {
		return err
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return err
		}
		have[key] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	wanted := checklist.MetricKeys()
	for _, def := range checklist.Metrics() {
		if have[def.Key] {
			continue
		}
		if _, err := s.DB.Exec(`INSERT INTO metrics (id, rental_id, metric_key, label, value, unit, ideal, note) VALUES (?, ?, ?, ?, '', ?, ?, '')`,
			ids.New(), rentalID, def.Key, def.Label, def.Unit, def.Ideal); err != nil {
			return err
		}
	}
	for key := range have {
		if wanted[key] {
			continue
		}
		if _, err := s.DB.Exec(`DELETE FROM metrics WHERE rental_id=? AND metric_key=?`, rentalID, key); err != nil {
			return err
		}
	}
	return nil
}

type storedChecklistDef struct {
	section        string
	label          string
	essential      bool
	inspectionOnly bool
	sortOrder      int
}

func (s *Store) refreshChecklistForRental(rentalID string) (bool, error) {
	rows, err := s.DB.Query(`SELECT item_key, section, label, essential, inspection_only, sort_order FROM checklist_items WHERE rental_id = ?`, rentalID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	have := map[string]storedChecklistDef{}
	for rows.Next() {
		var key string
		var item storedChecklistDef
		var essential, inspection int
		if err := rows.Scan(&key, &item.section, &item.label, &essential, &inspection, &item.sortOrder); err != nil {
			return false, err
		}
		item.essential = essential == 1
		item.inspectionOnly = inspection == 1
		have[key] = item
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	added := false
	needsSync := false
	wanted := checklist.ItemKeys()
	for key := range have {
		if wanted[key] {
			continue
		}
		if _, err := s.DB.Exec(`DELETE FROM checklist_items WHERE rental_id=? AND item_key=?`, rentalID, key); err != nil {
			return false, err
		}
		added = true
	}
	for i, def := range checklist.Items() {
		current, ok := have[def.Key]
		if !ok {
			if _, err := s.DB.Exec(`INSERT INTO checklist_items (id, rental_id, section, item_key, label, essential, inspection_only, status, source, note, sort_order) VALUES (?, ?, ?, ?, ?, ?, ?, 'UNKNOWN', 'listing', '', ?)`,
				ids.New(), rentalID, def.Section, def.Key, def.Label, boolInt(def.Essential), boolInt(def.InspectionOnly), i); err != nil {
				return false, err
			}
			added = true
			continue
		}
		if current.section != def.Section || current.label != def.Label || current.essential != def.Essential || current.inspectionOnly != def.InspectionOnly || current.sortOrder != i {
			needsSync = true
		}
	}
	if needsSync {
		var b strings.Builder
		args := make([]any, 0, len(checklist.Items())*10+1)
		b.WriteString(`UPDATE checklist_items SET section = CASE item_key`)
		for _, def := range checklist.Items() {
			b.WriteString(` WHEN ? THEN ?`)
			args = append(args, def.Key, def.Section)
		}
		b.WriteString(` ELSE section END, label = CASE item_key`)
		for _, def := range checklist.Items() {
			b.WriteString(` WHEN ? THEN ?`)
			args = append(args, def.Key, def.Label)
		}
		b.WriteString(` ELSE label END, essential = CASE item_key`)
		for _, def := range checklist.Items() {
			b.WriteString(` WHEN ? THEN ?`)
			args = append(args, def.Key, boolInt(def.Essential))
		}
		b.WriteString(` ELSE essential END, inspection_only = CASE item_key`)
		for _, def := range checklist.Items() {
			b.WriteString(` WHEN ? THEN ?`)
			args = append(args, def.Key, boolInt(def.InspectionOnly))
		}
		b.WriteString(` ELSE inspection_only END, sort_order = CASE item_key`)
		for i, def := range checklist.Items() {
			b.WriteString(` WHEN ? THEN ?`)
			args = append(args, def.Key, i)
		}
		b.WriteString(` ELSE sort_order END WHERE rental_id = ?`)
		args = append(args, rentalID)
		if _, err := s.DB.Exec(b.String(), args...); err != nil {
			return false, err
		}
	}
	return added, nil
}

func (s *Store) Flags(rentalID string) ([]models.Flag, error) {
	rows, err := s.DB.Query(`SELECT id, rental_id, flag_type, item_key, label, reason, source FROM flags WHERE rental_id = ? ORDER BY flag_type, label`, rentalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Flag
	for rows.Next() {
		var f models.Flag
		if err := rows.Scan(&f.ID, &f.RentalID, &f.Type, &f.Key, &f.Label, &f.Reason, &f.Source); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	if out == nil {
		out = []models.Flag{}
	}
	return out, rows.Err()
}

func (s *Store) Score(rentalID string) (models.ScoreBreakdown, error) {
	var b models.ScoreBreakdown
	var provisional int
	err := s.DB.QueryRow(`SELECT rental_id, space_layout, location_commutes, value_for_money, light_outdoor, condition_comfort, building_amenities, total, provisional, notes, updated_at FROM score_breakdown WHERE rental_id = ?`, rentalID).
		Scan(&b.RentalID, &b.SpaceLayout, &b.LocationCommutes, &b.ValueForMoney, &b.LightOutdoor, &b.ConditionComfort, &b.BuildingAmenities, &b.Total, &provisional, &b.Notes, &b.UpdatedAt)
	b.Provisional = provisional == 1
	return b, err
}

func (s *Store) SaveChecklist(rentalID string, updates []models.ChecklistItem) error {
	if err := validateChecklistUpdates(updates); err != nil {
		return err
	}
	if err := s.updateChecklistRows(rentalID, updates); err != nil {
		return err
	}
	return s.RecomputeFlags(rentalID)
}

func (s *Store) SaveMetrics(rentalID string, updates []models.Metric) error {
	if err := validateMetricUpdates(updates); err != nil {
		return err
	}
	if err := s.updateMetricRows(rentalID, updates); err != nil {
		return err
	}
	return s.RecomputeFlags(rentalID)
}

func (s *Store) SaveDossier(rentalID string, metrics []models.Metric, items []models.ChecklistItem, notes, inspectionDate, inspectionStatus *string) error {
	if _, err := s.GetRental(rentalID); err != nil {
		return err
	}
	if err := validateMetricUpdates(metrics); err != nil {
		return err
	}
	if err := validateChecklistUpdates(items); err != nil {
		return err
	}
	if inspectionStatus != nil && !models.ValidInspectionStatus(*inspectionStatus) {
		return fmt.Errorf("inspection status must be no, contacted, booked, or complete")
	}
	if err := s.updateMetricRows(rentalID, metrics); err != nil {
		return err
	}
	if err := s.updateChecklistRows(rentalID, items); err != nil {
		return err
	}
	if notes != nil || inspectionDate != nil || inspectionStatus != nil {
		if err := s.saveInspectionFields(rentalID, notes, inspectionDate, inspectionStatus); err != nil {
			return err
		}
	}
	return s.RecomputeFlags(rentalID)
}

func (s *Store) ReplaceChecklist(items []models.ChecklistItem) error {
	byRental := map[string][]models.ChecklistItem{}
	order := []string{}
	for _, item := range items {
		if _, ok := byRental[item.RentalID]; !ok {
			order = append(order, item.RentalID)
		}
		byRental[item.RentalID] = append(byRental[item.RentalID], item)
	}
	for _, rentalID := range order {
		if err := s.updateChecklistRows(rentalID, byRental[rentalID]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ReplaceMetrics(metrics []models.Metric) error {
	byRental := map[string][]models.Metric{}
	order := []string{}
	for _, metric := range metrics {
		if _, ok := byRental[metric.RentalID]; !ok {
			order = append(order, metric.RentalID)
		}
		byRental[metric.RentalID] = append(byRental[metric.RentalID], metric)
	}
	for _, rentalID := range order {
		if err := s.updateMetricRows(rentalID, byRental[rentalID]); err != nil {
			return err
		}
	}
	return nil
}

func validateChecklistUpdates(updates []models.ChecklistItem) error {
	for _, item := range updates {
		status := strings.ToUpper(string(item.Status))
		if status != "PASS" && status != "FAIL" && status != "UNKNOWN" {
			return fmt.Errorf("invalid status %s", item.Status)
		}
	}
	return nil
}

func validateMetricUpdates(updates []models.Metric) error {
	for _, m := range updates {
		value := strings.TrimSpace(m.Value)
		if def, ok := checklist.MetricByKey(m.Key); ok && !checklist.ValidMetricValue(def, value) {
			return fmt.Errorf("invalid value for %s", m.Key)
		}
	}
	return nil
}

func (s *Store) updateChecklistRows(rentalID string, updates []models.ChecklistItem) error {
	if len(updates) == 0 {
		return nil
	}
	var b strings.Builder
	args := make([]any, 0, len(updates)*7+1)
	b.WriteString(`UPDATE checklist_items SET status = CASE item_key`)
	for _, item := range updates {
		status := strings.ToUpper(string(item.Status))
		b.WriteString(` WHEN ? THEN ?`)
		args = append(args, item.Key, status)
	}
	b.WriteString(` ELSE status END, source = CASE item_key`)
	for _, item := range updates {
		source := item.Source
		if source == "" {
			source = "inspection"
		}
		b.WriteString(` WHEN ? THEN ?`)
		args = append(args, item.Key, source)
	}
	b.WriteString(` ELSE source END, note = CASE item_key`)
	for _, item := range updates {
		b.WriteString(` WHEN ? THEN ?`)
		args = append(args, item.Key, item.Note)
	}
	b.WriteString(` ELSE note END WHERE rental_id = ? AND item_key IN (`)
	args = append(args, rentalID)
	for i, item := range updates {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("?")
		args = append(args, item.Key)
	}
	b.WriteString(`)`)
	_, err := s.DB.Exec(b.String(), args...)
	return err
}

func (s *Store) updateMetricRows(rentalID string, updates []models.Metric) error {
	if len(updates) == 0 {
		return nil
	}
	var b strings.Builder
	args := make([]any, 0, len(updates)*5+1)
	b.WriteString(`UPDATE metrics SET value = CASE metric_key`)
	for _, m := range updates {
		b.WriteString(` WHEN ? THEN ?`)
		args = append(args, m.Key, strings.TrimSpace(m.Value))
	}
	b.WriteString(` ELSE value END, note = CASE metric_key`)
	for _, m := range updates {
		b.WriteString(` WHEN ? THEN ?`)
		args = append(args, m.Key, m.Note)
	}
	b.WriteString(` ELSE note END WHERE rental_id = ? AND metric_key IN (`)
	args = append(args, rentalID)
	for i, m := range updates {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("?")
		args = append(args, m.Key)
	}
	b.WriteString(`)`)
	_, err := s.DB.Exec(b.String(), args...)
	return err
}

func (s *Store) saveInspectionFields(rentalID string, notes, inspectionDate, inspectionStatus *string) error {
	rental, err := s.GetRental(rentalID)
	if err != nil {
		return err
	}
	if notes != nil {
		rental.Notes = *notes
	}
	if inspectionDate != nil {
		rental.InspectionDate = *inspectionDate
	}
	if inspectionStatus != nil {
		rental.InspectionStatus = models.NormalizeInspectionStatus(*inspectionStatus)
	}
	status := models.NormalizeInspectionStatus(rental.InspectionStatus)
	_, err = s.DB.Exec(`UPDATE rentals SET notes=?, inspection_date=?, inspection_booked=?, inspection_status=?, updated_at=? WHERE id=?`,
		rental.Notes, rental.InspectionDate, boolInt(models.InspectionBookedFromStatus(status)), status, now(), rentalID)
	return err
}

func (s *Store) RecomputeFlags(rentalID string) error {
	rental, err := s.GetRental(rentalID)
	if err != nil {
		return err
	}
	items, err := s.Checklist(rentalID)
	if err != nil {
		return err
	}
	metrics, err := s.Metrics(rentalID)
	if err != nil {
		return err
	}
	computed := flags.Compute(rental, items, metrics)
	if _, err := s.DB.Exec(`DELETE FROM flags WHERE rental_id = ?`, rentalID); err != nil {
		return err
	}
	if err := s.insertFlags(rentalID, computed); err != nil {
		return err
	}
	unmet, missing := flags.Counts(computed)
	_, err = s.DB.Exec(`UPDATE rentals SET unmet_count=?, missing_count=?, updated_at=? WHERE id=?`, unmet, missing, now(), rentalID)
	return err
}

func (s *Store) insertFlags(rentalID string, computed []models.Flag) error {
	if len(computed) == 0 {
		return nil
	}
	var b strings.Builder
	args := make([]any, 0, len(computed)*7)
	b.WriteString(`INSERT INTO flags (id, rental_id, flag_type, item_key, label, reason, source) VALUES `)
	for i, f := range computed {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`(?, ?, ?, ?, ?, ?, ?)`)
		args = append(args, ids.New(), rentalID, f.Type, f.Key, f.Label, f.Reason, f.Source)
	}
	_, err := s.DB.Exec(b.String(), args...)
	return err
}

func (s *Store) SaveScore(rentalID string, result models.ScoreBreakdown, rec, strengths, concerns string) error {
	result.RentalID = rentalID
	result.UpdatedAt = now()
	_, err := s.DB.Exec(`INSERT INTO score_breakdown (rental_id, space_layout, location_commutes, value_for_money, light_outdoor, condition_comfort, building_amenities, total, provisional, notes, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(rental_id) DO UPDATE SET space_layout=excluded.space_layout, location_commutes=excluded.location_commutes, value_for_money=excluded.value_for_money, light_outdoor=excluded.light_outdoor, condition_comfort=excluded.condition_comfort, building_amenities=excluded.building_amenities, total=excluded.total, provisional=excluded.provisional, notes=excluded.notes, updated_at=excluded.updated_at`,
		rentalID, result.SpaceLayout, result.LocationCommutes, result.ValueForMoney, result.LightOutdoor, result.ConditionComfort, result.BuildingAmenities, result.Total, boolInt(result.Provisional), result.Notes, result.UpdatedAt)
	if err != nil {
		return err
	}
	rental, err := s.GetRental(rentalID)
	if err != nil {
		return err
	}
	rental.Score = result.Total
	rental.ScoreProvisional = result.Provisional
	rental.Recommendation = rec
	rental.Strengths = strengths
	rental.Concerns = concerns
	return s.SaveRental(rental)
}

func (s *Store) CreateThread(title string, rentalIDs []string) (models.ChatThread, error) {
	raw, _ := json.Marshal(rentalIDs)
	t := models.ChatThread{ID: ids.New(), Title: title, RentalIDs: rentalIDs, CreatedAt: now(), UpdatedAt: now()}
	_, err := s.DB.Exec(`INSERT INTO chat_threads (id, title, rental_ids, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, t.ID, t.Title, string(raw), t.CreatedAt, t.UpdatedAt)
	return t, err
}

func (s *Store) GetThread(id string) (models.ChatThread, error) {
	var t models.ChatThread
	var raw string
	err := s.DB.QueryRow(`SELECT id, title, rental_ids, created_at, updated_at FROM chat_threads WHERE id = ?`, id).Scan(&t.ID, &t.Title, &raw, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	_ = json.Unmarshal([]byte(raw), &t.RentalIDs)
	return t, nil
}

func (s *Store) LatestThread() (models.ChatThread, error) {
	var t models.ChatThread
	var raw string
	err := s.DB.QueryRow(`SELECT id, title, rental_ids, created_at, updated_at FROM chat_threads ORDER BY updated_at DESC LIMIT 1`).Scan(&t.ID, &t.Title, &raw, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	_ = json.Unmarshal([]byte(raw), &t.RentalIDs)
	return t, nil
}

func (s *Store) AddMessage(threadID, role, content string) (models.ChatMessage, error) {
	m := models.ChatMessage{ID: ids.New(), ThreadID: threadID, Role: role, Content: content, CreatedAt: now()}
	_, err := s.DB.Exec(`INSERT INTO chat_messages (id, thread_id, role, content, created_at) VALUES (?, ?, ?, ?, ?)`, m.ID, m.ThreadID, m.Role, m.Content, m.CreatedAt)
	if err != nil {
		return m, err
	}
	_, err = s.DB.Exec(`UPDATE chat_threads SET updated_at = ? WHERE id = ?`, now(), threadID)
	return m, err
}

func (s *Store) Messages(threadID string) ([]models.ChatMessage, error) {
	rows, err := s.DB.Query(`SELECT id, thread_id, role, content, created_at FROM chat_messages WHERE thread_id = ? ORDER BY created_at`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ChatMessage
	for rows.Next() {
		var m models.ChatMessage
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.Role, &m.Content, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []models.ChatMessage{}
	}
	return out, rows.Err()
}

func (s *Store) DeleteRental(id string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM floor_plan_images WHERE rental_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM rentals WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	if err := compactRanksTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetRank(id string, rank *int) error {
	if rank != nil && *rank < 1 {
		return ErrInvalidRank
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists string
	if err := tx.QueryRow(`SELECT id FROM rentals WHERE id = ?`, id).Scan(&exists); err != nil {
		return err
	}

	ts := now()
	if _, err := tx.Exec(`UPDATE rentals SET rank = NULL, updated_at = ? WHERE id = ?`, ts, id); err != nil {
		return err
	}
	if err := compactRanksTx(tx); err != nil {
		return err
	}
	if rank == nil {
		return tx.Commit()
	}

	var ranked int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM rentals WHERE rank IS NOT NULL`).Scan(&ranked); err != nil {
		return err
	}
	target := *rank
	if target > ranked+1 {
		target = ranked + 1
	}

	rows, err := tx.Query(`SELECT id, rank FROM rentals WHERE rank >= ? ORDER BY rank DESC`, target)
	if err != nil {
		return err
	}
	type rankedRow struct {
		id   string
		rank int
	}
	var toShift []rankedRow
	for rows.Next() {
		var item rankedRow
		if err := rows.Scan(&item.id, &item.rank); err != nil {
			rows.Close()
			return err
		}
		toShift = append(toShift, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range toShift {
		if _, err := tx.Exec(`UPDATE rentals SET rank = ? WHERE id = ?`, item.rank+1, item.id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE rentals SET rank = ?, updated_at = ? WHERE id = ?`, target, ts, id); err != nil {
		return err
	}
	if err := compactRanksTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func compactRanksTx(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id FROM rentals WHERE rank IS NOT NULL ORDER BY rank ASC, updated_at DESC`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for i, id := range ids {
		if _, err := tx.Exec(`UPDATE rentals SET rank = ? WHERE id = ?`, i+1, id); err != nil {
			return err
		}
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanRental(row scanner) (models.Rental, error) {
	var r models.Rental
	var hasStudy sql.NullInt64
	var provisional, inspectionBooked int
	var rank sql.NullInt64
	var address, suburb, furnished, availability, lease, title, desc, listingJSON, raw, scrapeErr, inspection, inspectionStatus, imageURL, inspectionTimes, floorPlanURL, floorPlanLayout, notes, rec, strengths, concerns sql.NullString
	err := row.Scan(&r.ID, &r.URL, &r.Source, &address, &suburb, &r.WeeklyRent, &r.Bedrooms, &r.Bathrooms, &r.Parking, &hasStudy, &furnished, &availability, &lease, &r.FloorArea, &title, &desc, &listingJSON, &raw, &r.ScrapeStatus, &scrapeErr, &inspection, &inspectionBooked, &inspectionStatus, &imageURL, &inspectionTimes, &floorPlanURL, &floorPlanLayout, &notes, &r.Score, &provisional, &r.UnmetCount, &r.MissingCount, &rec, &strengths, &concerns, &r.CreatedAt, &r.UpdatedAt, &rank)
	if err != nil {
		return r, err
	}
	if hasStudy.Valid {
		v := hasStudy.Int64 == 1
		r.HasStudy = &v
	}
	r.Address = address.String
	r.Suburb = suburb.String
	r.Furnished = furnished.String
	r.Availability = availability.String
	r.LeaseDuration = lease.String
	r.ListingTitle = title.String
	r.ListingDescription = desc.String
	r.ListingJSON = listingJSON.String
	r.RawExtract = raw.String
	r.ScrapeError = scrapeErr.String
	r.InspectionDate = inspection.String
	r.InspectionStatus = models.NormalizeInspectionStatus(inspectionStatus.String)
	if r.InspectionStatus == models.InspectionStatusNo && inspectionBooked == 1 {
		r.InspectionStatus = models.InspectionStatusBooked
	}
	r.ImageURL = imageURL.String
	r.InspectionTimes = decodeInspectionTimes(inspectionTimes.String)
	r.FloorPlanURL = floorPlanURL.String
	r.FloorPlanLayout = decodeFloorPlanLayout(floorPlanLayout.String)
	r.Notes = notes.String
	r.Recommendation = rec.String
	r.Strengths = strengths.String
	r.Concerns = concerns.String
	r.ScoreProvisional = provisional == 1
	if rank.Valid {
		v := int(rank.Int64)
		r.Rank = &v
	}
	return r, nil
}

func decodeInspectionTimes(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var times []string
	if err := json.Unmarshal([]byte(raw), &times); err != nil || times == nil {
		return []string{}
	}
	return times
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func boolPtrInt(v *bool) any {
	if v == nil {
		return nil
	}
	if *v {
		return 1
	}
	return 0
}
