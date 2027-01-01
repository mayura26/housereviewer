package config

import (
	"fmt"
	"os"
	"strings"
)

const MinIngestTokenLength = 32

type Config struct {
	Port          string
	AppPassword   string
	SessionSecret string
	OpenAIKey     string
	OpenAIModel   string
	TursoURL      string
	TursoToken    string
	LocalDBPath   string
	IngestToken   string
}

func Load() (Config, error) {
	cfg := Config{
		Port:          getenv("PORT", "8080"),
		AppPassword:   os.Getenv("APP_PASSWORD"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		OpenAIKey:     os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:   getenv("OPENAI_MODEL", "gpt-5.4"),
		TursoURL:      os.Getenv("TURSO_DATABASE_URL"),
		TursoToken:    os.Getenv("TURSO_AUTH_TOKEN"),
		LocalDBPath:   getenv("LOCAL_DB_PATH", "data/housereviwer.db"),
		IngestToken:   strings.TrimSpace(os.Getenv("INGEST_TOKEN")),
	}
	if strings.TrimSpace(cfg.AppPassword) == "" {
		return cfg, fmt.Errorf("APP_PASSWORD is required")
	}
	if strings.TrimSpace(cfg.SessionSecret) == "" {
		cfg.SessionSecret = cfg.AppPassword + "-session"
	}
	if cfg.IngestToken != "" && len(cfg.IngestToken) < MinIngestTokenLength {
		return cfg, fmt.Errorf("INGEST_TOKEN must be at least %d characters", MinIngestTokenLength)
	}
	return cfg, nil
}

func (c Config) UseTurso() bool {
	return strings.TrimSpace(c.TursoURL) != ""
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
