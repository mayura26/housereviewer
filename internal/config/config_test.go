package config

import (
	"testing"
)

func TestLoadRejectsShortIngestToken(t *testing.T) {
	t.Setenv("APP_PASSWORD", "pw")
	t.Setenv("SESSION_SECRET", "session")
	t.Setenv("INGEST_TOKEN", "too-short")
	if _, err := Load(); err == nil {
		t.Fatal("expected short INGEST_TOKEN to be rejected")
	}
}

func TestLoadAllowsEmptyIngestToken(t *testing.T) {
	t.Setenv("APP_PASSWORD", "pw")
	t.Setenv("SESSION_SECRET", "session")
	t.Setenv("INGEST_TOKEN", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IngestToken != "" {
		t.Fatalf("expected empty ingest token, got %q", cfg.IngestToken)
	}
}

func TestLoadAcceptsLongIngestToken(t *testing.T) {
	t.Setenv("APP_PASSWORD", "pw")
	t.Setenv("SESSION_SECRET", "session")
	token := "abcdefghijklmnopqrstuvwxyz123456"
	t.Setenv("INGEST_TOKEN", token)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IngestToken != token {
		t.Fatalf("got %q", cfg.IngestToken)
	}
}
