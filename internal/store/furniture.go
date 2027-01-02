package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"housereviwer/internal/ids"
	"housereviwer/internal/models"
)

const (
	maxFurnitureName = 80
	maxFurnitureSide = 20
	maxPlacements    = 40
)

type furnitureSeed struct {
	ID    string
	Name  string
	Width float64
	Depth float64
	Order int
}

func defaultFurniture() []furnitureSeed {
	return []furnitureSeed{
		{ID: "king-bed-tables", Name: "King bed with two bedside tables", Width: 3.2, Depth: 2.3, Order: 0},
		{ID: "king-bed", Name: "King bed alone", Width: 2.1, Depth: 2.3, Order: 1},
		{ID: "queen-bed", Name: "Queen bed", Width: 1.6, Depth: 2.2, Order: 2},
		{ID: "desk-yours", Name: "Your desk", Width: 1.4, Depth: 0.6, Order: 3},
		{ID: "desk-husband", Name: "Husband's desk", Width: 1.4, Depth: 0.6, Order: 4},
		{ID: "bookcase", Name: "Bookcase", Width: 1.1, Depth: 0.3, Order: 5},
	}
}

func (s *Store) SeedFurniture() error {
	ts := now()
	for _, item := range defaultFurniture() {
		_, err := s.DB.Exec(`INSERT INTO furniture_items (id, name, width_m, depth_m, builtin, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?, ?)
			ON CONFLICT(id) DO NOTHING`, item.ID, item.Name, item.Width, item.Depth, item.Order, ts, ts)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListFurniture() ([]models.FurnitureItem, error) {
	rows, err := s.DB.Query(`SELECT id, name, width_m, depth_m, builtin, sort_order, created_at, updated_at FROM furniture_items ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.FurnitureItem
	for rows.Next() {
		item, err := scanFurniture(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if out == nil {
		out = []models.FurnitureItem{}
	}
	return out, rows.Err()
}

func (s *Store) GetFurniture(id string) (models.FurnitureItem, error) {
	row := s.DB.QueryRow(`SELECT id, name, width_m, depth_m, builtin, sort_order, created_at, updated_at FROM furniture_items WHERE id = ?`, id)
	return scanFurniture(row)
}

func (s *Store) CreateFurniture(name string, widthM, depthM float64) (models.FurnitureItem, error) {
	name, widthM, depthM, err := normalizeFurniture(name, widthM, depthM)
	if err != nil {
		return models.FurnitureItem{}, err
	}
	var maxOrder sql.NullInt64
	if err := s.DB.QueryRow(`SELECT MAX(sort_order) FROM furniture_items`).Scan(&maxOrder); err != nil {
		return models.FurnitureItem{}, err
	}
	order := 0
	if maxOrder.Valid {
		order = int(maxOrder.Int64) + 1
	}
	ts := now()
	item := models.FurnitureItem{
		ID:        ids.New(),
		Name:      name,
		WidthM:    widthM,
		DepthM:    depthM,
		SortOrder: order,
		CreatedAt: ts,
		UpdatedAt: ts,
	}
	_, err = s.DB.Exec(`INSERT INTO furniture_items (id, name, width_m, depth_m, builtin, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?, ?)`,
		item.ID, item.Name, item.WidthM, item.DepthM, item.SortOrder, item.CreatedAt, item.UpdatedAt)
	return item, err
}

func (s *Store) UpdateFurniture(id, name string, widthM, depthM float64) (models.FurnitureItem, error) {
	item, err := s.GetFurniture(id)
	if err != nil {
		return models.FurnitureItem{}, err
	}
	name, widthM, depthM, err = normalizeFurniture(name, widthM, depthM)
	if err != nil {
		return models.FurnitureItem{}, err
	}
	item.Name = name
	item.WidthM = widthM
	item.DepthM = depthM
	item.UpdatedAt = now()
	_, err = s.DB.Exec(`UPDATE furniture_items SET name=?, width_m=?, depth_m=?, updated_at=? WHERE id=?`, item.Name, item.WidthM, item.DepthM, item.UpdatedAt, item.ID)
	return item, err
}

func (s *Store) DeleteFurniture(id string) error {
	item, err := s.GetFurniture(id)
	if err != nil {
		return err
	}
	if item.Builtin {
		return fmt.Errorf("built-in furniture cannot be deleted")
	}
	if _, err := s.DB.Exec(`DELETE FROM furniture_items WHERE id = ?`, id); err != nil {
		return err
	}
	return s.dropFurniturePlacements(id)
}

func (s *Store) markFloorPlanStored(rental *models.Rental) error {
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(1) FROM floor_plan_images WHERE rental_id = ?`, rental.ID).Scan(&n); err != nil {
		return err
	}
	rental.FloorPlanStored = n > 0
	return nil
}

func (s *Store) markFloorPlanStoredList(rentals []models.Rental) error {
	if len(rentals) == 0 {
		return nil
	}
	rows, err := s.DB.Query(`SELECT rental_id FROM floor_plan_images`)
	if err != nil {
		return err
	}
	defer rows.Close()
	stored := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		stored[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range rentals {
		rentals[i].FloorPlanStored = stored[rentals[i].ID]
	}
	return nil
}

func (s *Store) SaveFloorPlanImage(rentalID, contentType string, data []byte) error {
	if _, err := s.GetRental(rentalID); err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("floor plan image is empty")
	}
	ts := now()
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO floor_plan_images (rental_id, content_type, data, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(rental_id) DO UPDATE SET content_type=excluded.content_type, data=excluded.data, updated_at=excluded.updated_at`,
		rentalID, contentType, data, ts); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE rentals SET floor_plan_url='', updated_at=? WHERE id=?`, ts, rentalID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetFloorPlanImage(rentalID string) (string, []byte, error) {
	var contentType string
	var data []byte
	err := s.DB.QueryRow(`SELECT content_type, data FROM floor_plan_images WHERE rental_id = ?`, rentalID).Scan(&contentType, &data)
	return contentType, data, err
}

func (s *Store) DeleteFloorPlanImage(rentalID string) error {
	_, err := s.DB.Exec(`DELETE FROM floor_plan_images WHERE rental_id = ?`, rentalID)
	return err
}

func (s *Store) SaveFloorPlan(rentalID, floorPlanURL string, layout models.FloorPlanLayout) error {
	if _, err := s.GetRental(rentalID); err != nil {
		return err
	}
	normalized, err := s.normalizeFloorPlanLayout(layout)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE rentals SET floor_plan_url=?, floor_plan_layout=?, updated_at=? WHERE id=?`, strings.TrimSpace(floorPlanURL), string(raw), now(), rentalID)
	return err
}

func (s *Store) dropFurniturePlacements(furnitureID string) error {
	rentals, err := s.ListRentals()
	if err != nil {
		return err
	}
	for _, rental := range rentals {
		kept := make([]models.FloorPlanPlacement, 0, len(rental.FloorPlanLayout.Placements))
		changed := false
		for _, placement := range rental.FloorPlanLayout.Placements {
			if placement.FurnitureID == furnitureID {
				changed = true
				continue
			}
			kept = append(kept, placement)
		}
		if !changed {
			continue
		}
		layout := rental.FloorPlanLayout
		layout.Placements = kept
		if err := s.SaveFloorPlan(rental.ID, rental.FloorPlanURL, layout); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) normalizeFloorPlanLayout(layout models.FloorPlanLayout) (models.FloorPlanLayout, error) {
	out := models.EmptyFloorPlanLayout()
	if layout.Calibration != nil {
		cal := *layout.Calibration
		if !unitCoord(cal.X1) || !unitCoord(cal.Y1) || !unitCoord(cal.X2) || !unitCoord(cal.Y2) {
			return out, fmt.Errorf("calibration points must be between 0 and 1")
		}
		if cal.Metres <= 0 || cal.Metres > 100 || math.IsNaN(cal.Metres) || math.IsInf(cal.Metres, 0) {
			return out, fmt.Errorf("calibration metres must be between 0 and 100")
		}
		if cal.X1 == cal.X2 && cal.Y1 == cal.Y2 {
			return out, fmt.Errorf("calibration line is too short")
		}
		out.Calibration = &cal
	}
	if len(layout.Placements) > maxPlacements {
		return out, fmt.Errorf("too many furniture placements")
	}
	known := map[string]bool{}
	items, err := s.ListFurniture()
	if err != nil {
		return out, err
	}
	for _, item := range items {
		known[item.ID] = true
	}
	seen := map[string]bool{}
	for _, placement := range layout.Placements {
		id := strings.TrimSpace(placement.ID)
		if id == "" {
			id = ids.New()
		}
		if seen[id] {
			return out, fmt.Errorf("duplicate placement id")
		}
		seen[id] = true
		furnitureID := strings.TrimSpace(placement.FurnitureID)
		if !known[furnitureID] {
			return out, fmt.Errorf("unknown furniture item")
		}
		if !unitCoord(placement.X) || !unitCoord(placement.Y) {
			return out, fmt.Errorf("placement coordinates must be between 0 and 1")
		}
		rotation := placement.Rotation % 360
		if rotation < 0 {
			rotation += 360
		}
		if rotation != 0 && rotation != 90 && rotation != 180 && rotation != 270 {
			return out, fmt.Errorf("rotation must be 0, 90, 180, or 270")
		}
		out.Placements = append(out.Placements, models.FloorPlanPlacement{
			ID:          id,
			FurnitureID: furnitureID,
			X:           placement.X,
			Y:           placement.Y,
			Rotation:    rotation,
		})
	}
	return out, nil
}

func normalizeFurniture(name string, widthM, depthM float64) (string, float64, float64, error) {
	name = strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
	if name == "" {
		return "", 0, 0, fmt.Errorf("furniture name is required")
	}
	if utf8.RuneCountInString(name) > maxFurnitureName {
		return "", 0, 0, fmt.Errorf("furniture name is too long")
	}
	if !validFurnitureSide(widthM) || !validFurnitureSide(depthM) {
		return "", 0, 0, fmt.Errorf("furniture size must be between 0 and 20 metres")
	}
	return name, widthM, depthM, nil
}

func validFurnitureSide(v float64) bool {
	return v > 0 && v <= maxFurnitureSide && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func unitCoord(v float64) bool {
	return v >= 0 && v <= 1 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func scanFurniture(row scanner) (models.FurnitureItem, error) {
	var item models.FurnitureItem
	var builtin int
	err := row.Scan(&item.ID, &item.Name, &item.WidthM, &item.DepthM, &builtin, &item.SortOrder, &item.CreatedAt, &item.UpdatedAt)
	item.Builtin = builtin == 1
	return item, err
}

func decodeFloorPlanLayout(raw string) models.FloorPlanLayout {
	out := models.EmptyFloorPlanLayout()
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return models.EmptyFloorPlanLayout()
	}
	if out.Placements == nil {
		out.Placements = []models.FloorPlanPlacement{}
	}
	return out
}
