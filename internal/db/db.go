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
	return EnsureInspectionBookedColumn(db)
}

func EnsureInspectionBookedColumn(db *sql.DB) error {
	_, err := db.Exec(`ALTER TABLE rentals ADD COLUMN inspection_booked INTEGER NOT NULL DEFAULT 0`)
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "duplicate column") || strings.Contains(msg, "already exists") {
		return nil
	}
	return fmt.Errorf("ensure inspection_booked: %w", err)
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
