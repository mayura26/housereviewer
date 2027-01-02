package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"housereviwer/internal/config"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"
	turso "turso.tech/database/tursogo-serverless"
)

func OpenLocalForTest(path string) (*sql.DB, string, error) {
	return openLocal(path)
}

func Open(cfg config.Config) (*sql.DB, string, error) {
	if cfg.UseTurso() {
		return openTurso(cfg)
	}
	return openLocal(cfg.LocalDBPath)
}

func openTurso(cfg config.Config) (*sql.DB, string, error) {
	url := strings.TrimSpace(cfg.TursoURL)
	token := strings.TrimSpace(cfg.TursoToken)
	if token == "" {
		return nil, "", fmt.Errorf("TURSO_AUTH_TOKEN is required when TURSO_DATABASE_URL is set")
	}

	var db *sql.DB
	mode := "turso"
	switch {
	case strings.HasPrefix(url, "turso://"):
		db = sql.OpenDB(turso.NewConnector(url, token))
		mode = "turso-serverless"
	default:
		dsn := url
		if strings.Contains(dsn, "?") {
			dsn += "&authToken=" + token
		} else {
			dsn += "?authToken=" + token
		}
		opened, err := sql.Open("libsql", dsn)
		if err != nil {
			return nil, "", err
		}
		db = opened
		mode = "libsql"
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, "", fmt.Errorf("turso ping: %w", err)
	}
	return db, mode, nil
}

func openLocal(path string) (*sql.DB, string, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, "", err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, "", err
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		_ = db.Close()
		return nil, "", err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, "", err
	}
	return db, "local-sqlite", nil
}

func Migrate(db *sql.DB, sqlText string) error {
	for _, stmt := range splitSQL(sqlText) {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w\nstatement: %s", err, stmt)
		}
	}
	if err := EnsureInspectionBookedColumn(db); err != nil {
		return err
	}
	if err := EnsureInspectionStatusColumn(db); err != nil {
		return err
	}
	if err := EnsureListingMediaColumns(db); err != nil {
		return err
	}
	if err := EnsureRankColumn(db); err != nil {
		return err
	}
	return EnsureFloorPlanSchema(db)
}

func EnsureInspectionBookedColumn(db *sql.DB) error {
	return ensureColumn(db, `ALTER TABLE rentals ADD COLUMN inspection_booked INTEGER NOT NULL DEFAULT 0`, "inspection_booked")
}

func EnsureInspectionStatusColumn(db *sql.DB) error {
	if err := ensureColumn(db, `ALTER TABLE rentals ADD COLUMN inspection_status TEXT NOT NULL DEFAULT 'no'`, "inspection_status"); err != nil {
		return err
	}
	_, err := db.Exec(`UPDATE rentals SET inspection_status = CASE WHEN inspection_booked = 1 THEN 'booked' ELSE 'no' END WHERE inspection_status IS NULL OR inspection_status = '' OR (inspection_status = 'no' AND inspection_booked = 1)`)
	return err
}

func EnsureListingMediaColumns(db *sql.DB) error {
	if err := ensureColumn(db, `ALTER TABLE rentals ADD COLUMN image_url TEXT`, "image_url"); err != nil {
		return err
	}
	return ensureColumn(db, `ALTER TABLE rentals ADD COLUMN inspection_times TEXT`, "inspection_times")
}

func EnsureRankColumn(db *sql.DB) error {
	return ensureColumn(db, `ALTER TABLE rentals ADD COLUMN rank INTEGER`, "rank")
}

func EnsureFloorPlanSchema(db *sql.DB) error {
	if err := ensureColumn(db, `ALTER TABLE rentals ADD COLUMN floor_plan_url TEXT`, "floor_plan_url"); err != nil {
		return err
	}
	if err := ensureColumn(db, `ALTER TABLE rentals ADD COLUMN floor_plan_layout TEXT`, "floor_plan_layout"); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS furniture_items (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  width_m REAL NOT NULL,
  depth_m REAL NOT NULL,
  builtin INTEGER NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
)`)
	if err != nil {
		return fmt.Errorf("ensure furniture_items: %w", err)
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS floor_plan_images (
  rental_id TEXT PRIMARY KEY,
  content_type TEXT NOT NULL,
  data BLOB NOT NULL,
  updated_at TEXT NOT NULL,
  FOREIGN KEY (rental_id) REFERENCES rentals(id) ON DELETE CASCADE
)`)
	if err != nil {
		return fmt.Errorf("ensure floor_plan_images: %w", err)
	}
	return nil
}

func ensureColumn(db *sql.DB, stmt, name string) error {
	_, err := db.Exec(stmt)
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "duplicate column") || strings.Contains(msg, "already exists") {
		return nil
	}
	return fmt.Errorf("ensure %s: %w", name, err)
}

func splitSQL(sqlText string) []string {
	parts := strings.Split(sqlText, ";")
	var out []string
	for _, part := range parts {
		stmt := strings.TrimSpace(part)
		if stmt == "" {
			continue
		}
		out = append(out, stmt)
	}
	return out
}
