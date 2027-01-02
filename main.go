package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"housereviwer/internal/ai"
	"housereviwer/internal/auth"
	"housereviwer/internal/config"
	"housereviwer/internal/db"
	"housereviwer/internal/httpapi"
	"housereviwer/internal/store"
)

//go:embed all:frontend
var embedded embed.FS

func main() {
	loadDotEnv(".env")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	var live atomic.Value
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if next, ok := live.Load().(http.Handler); ok && next != nil {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/health" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{\"ok\":true,\"starting\":true}\n"))
			return
		}
		http.Error(w, "starting", http.StatusServiceUnavailable)
	})

	addr := "0.0.0.0:" + cfg.Port
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("house reviewer listening on %s", addr)
		errCh <- httpServer.ListenAndServe()
	}()

	sqlDB, mode, err := db.Open(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()

	migration, err := os.ReadFile(findMigration())
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Migrate(sqlDB, string(migration)); err != nil {
		log.Fatal(err)
	}
	st := store.New(sqlDB)
	if err := st.RefreshMetricDefs(); err != nil {
		log.Fatal(err)
	}
	if err := st.RefreshChecklistDefs(); err != nil {
		log.Fatal(err)
	}
	if err := st.SeedFurniture(); err != nil {
		log.Fatal(err)
	}
	log.Printf("checklist definitions ready")

	static, err := fs.Sub(embedded, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	srv := &httpapi.Server{
		Store:  st,
		Auth:   auth.New(cfg.AppPassword, cfg.SessionSecret),
		Ingest: auth.NewIngestTokens(cfg.IngestToken),
		AI:     ai.New(cfg.OpenAIKey, cfg.OpenAIModel),
		Static: static,
		DBMode: mode,
	}
	live.Store(srv.Handler())
	log.Printf("house reviewer ready on %s (%s)", addr, mode)
	if err := <-errCh; err != nil {
		log.Fatal(err)
	}
}

func findMigration() string {
	candidates := []string{"migrations/001_init.sql"}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "migrations", "001_init.sql"))
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return "migrations/001_init.sql"
}

func loadDotEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	start := 0
	text := string(b)
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\n' {
			continue
		}
		line := text[start:i]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		start = i + 1
		if line == "" || line[0] == '#' {
			continue
		}
		for j := 0; j < len(line); j++ {
			if line[j] == '=' {
				key := line[:j]
				val := line[j+1:]
				if os.Getenv(key) == "" {
					_ = os.Setenv(key, val)
				}
				break
			}
		}
	}
}
