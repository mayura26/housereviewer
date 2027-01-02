package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"sync"

	"housereviwer/internal/ai"
	"housereviwer/internal/apply"
	"housereviwer/internal/auth"
	"housereviwer/internal/listings"
	"housereviwer/internal/models"
	"housereviwer/internal/scoring"
	"housereviwer/internal/store"
)

type Server struct {
	Store       *store.Store
	Auth        *auth.Manager
	Ingest      *auth.IngestTokens
	IngestLimit *rateLimiter
	AI          *ai.Client
	Static      fs.FS
	DBMode      string
	SecureCK    bool
	limitOnce   sync.Once
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/session", s.session)

	ingest := http.NewServeMux()
	ingest.HandleFunc("GET /api/ingest/health", s.ingestHealth)
	ingest.HandleFunc("GET /api/ingest/rentals", s.ingestListRentals)
	ingest.HandleFunc("GET /api/ingest/rentals/{id}", s.ingestGetRental)
	ingest.HandleFunc("POST /api/ingest/rentals", s.ingestUpsertRental)
	ingest.HandleFunc("PATCH /api/ingest/rentals/{id}", s.ingestPatchRental)
	mux.Handle("/api/ingest/", s.ingestGuard(ingest))

	api := http.NewServeMux()
	api.HandleFunc("GET /api/rentals", s.listRentals)
	api.HandleFunc("POST /api/rentals", s.createRental)
	api.HandleFunc("GET /api/rentals/matrix", s.listMatrix)
	api.HandleFunc("GET /api/rentals/{id}", s.getRental)
	api.HandleFunc("PATCH /api/rentals/{id}", s.patchRental)
	api.HandleFunc("DELETE /api/rentals/{id}", s.deleteRental)
	api.HandleFunc("POST /api/rentals/{id}/paste", s.pasteListing)
	api.HandleFunc("PATCH /api/rentals/{id}/checklist", s.patchChecklist)
	api.HandleFunc("PATCH /api/rentals/{id}/metrics", s.patchMetrics)
	api.HandleFunc("PATCH /api/rentals/{id}/dossier", s.patchDossier)
	api.HandleFunc("PATCH /api/rentals/{id}/floorplan", s.patchFloorPlan)
	api.HandleFunc("GET /api/rentals/{id}/floorplan-image", s.getFloorPlanImage)
	api.HandleFunc("POST /api/rentals/{id}/floorplan-image", s.putFloorPlanImage)
	api.HandleFunc("DELETE /api/rentals/{id}/floorplan-image", s.deleteFloorPlanImage)
	api.HandleFunc("GET /api/furniture", s.listFurniture)
	api.HandleFunc("POST /api/furniture", s.createFurniture)
	api.HandleFunc("PATCH /api/furniture/{id}", s.patchFurniture)
	api.HandleFunc("DELETE /api/furniture/{id}", s.deleteFurniture)
	api.HandleFunc("GET /api/rentals/{id}/flags", s.getFlags)
	api.HandleFunc("POST /api/rentals/{id}/process", s.processOne)
	api.HandleFunc("POST /api/rentals/process", s.processAll)
	api.HandleFunc("GET /api/chat", s.getChat)
	api.HandleFunc("POST /api/chat", s.postChat)
	mux.Handle("/api/", s.Auth.Middleware(api))

	if s.Static != nil {
		fileServer := http.FileServer(http.FS(s.Static))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			path := strings.TrimPrefix(r.URL.Path, "/")
			if path == "" {
				path = "index.html"
			}
			if _, err := fs.Stat(s.Static, path); err != nil {
				r.URL.Path = "/"
				fileServer.ServeHTTP(w, r)
				return
			}
			if strings.HasSuffix(path, ".webmanifest") {
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			fileServer.ServeHTTP(w, r)
		})
	}
	return withJSON(mux)
}

func withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"db":     s.DBMode,
		"openai": s.AI.Enabled(),
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !s.Auth.CheckPassword(body.Password) {
		writeError(w, http.StatusUnauthorized, "incorrect password")
		return
	}
	if err := s.Auth.IssueCookie(w, s.SecureCK); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.Auth.ClearCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": s.Auth.ValidRequest(r)})
}

func (s *Server) listRentals(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListRentals()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type matrixRow struct {
	Rental    models.Rental          `json:"rental"`
	Checklist []models.ChecklistItem `json:"checklist"`
	Metrics   []models.Metric        `json:"metrics"`
}

func (s *Server) listMatrix(w http.ResponseWriter, r *http.Request) {
	rentals, err := s.Store.ListRentals()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]matrixRow, 0, len(rentals))
	for _, rental := range rentals {
		if err := s.Store.EnsureChecklist(rental.ID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := s.Store.EnsureMetrics(rental.ID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		items, err := s.Store.Checklist(rental.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		metrics, err := s.Store.Metrics(rental.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, matrixRow{Rental: rental, Checklist: items, Metrics: metrics})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createRental(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL        string `json:"url"`
		PastedText string `json:"pastedText"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	source, _, err := listings.AllowedURL(body.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rental, err := s.Store.CreateRentalShell(body.URL, source)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail, err := s.ingest(r, rental, body.PastedText)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, detail)
}

func (s *Server) pasteListing(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		PastedText string `json:"pastedText"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.PastedText) == "" {
		writeError(w, http.StatusBadRequest, "pastedText is required")
		return
	}
	rental, err := s.Store.GetRental(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	detail, err := s.ingest(r, rental, body.PastedText)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) ingest(r *http.Request, rental models.Rental, pasted string) (models.RentalDetail, error) {
	return s.extractListing(r, rental, pasted, false)
}

func (s *Server) extractListing(r *http.Request, rental models.Rental, pasted string, preserveHousehold bool) (models.RentalDetail, error) {
	text := strings.TrimSpace(pasted)
	html := ""
	status := "extracted"
	scrapeErr := ""
	keptImage := rental.ImageURL
	keptTimes := append([]string{}, rental.InspectionTimes...)
	keptFloorPlan := rental.FloorPlanURL
	if text == "" {
		fetched := listings.FetchPage(rental.URL)
		rental.Source = fetched.Source
		if fetched.Blocked || fetched.Error != "" && fetched.Text == "" {
			rental.ScrapeStatus = "blocked"
			rental.ScrapeError = fetched.Error
			rental.RawExtract = fetched.Text
			if err := s.Store.SaveRental(rental); err != nil {
				return models.RentalDetail{}, err
			}
			_ = s.Store.RecomputeFlags(rental.ID)
			return s.Store.GetDetail(rental.ID)
		}
		text = fetched.Text
		html = fetched.HTML
		if fetched.Error != "" {
			scrapeErr = fetched.Error
		}
	} else {
		status = "pasted"
	}

	facts := listings.HeuristicExtract(text)
	if s.AI.Enabled() {
		aiFacts, err := s.AI.ExtractListing(r.Context(), rental.Source, rental.URL, text)
		if err != nil {
			scrapeErr = err.Error()
		} else {
			facts = listings.MergeFacts(facts, aiFacts)
			status = status + "+gpt"
		}
	}
	facts = fillListingMedia(rental.URL, facts, html, text, preserveHousehold)

	apply.FactsToRental(&rental, facts)
	if preserveHousehold {
		if keptImage != "" {
			rental.ImageURL = keptImage
		}
		if len(keptTimes) > 0 {
			rental.InspectionTimes = keptTimes
		}
		if keptFloorPlan != "" {
			rental.FloorPlanURL = keptFloorPlan
		}
	} else if rental.FloorPlanURL == "" {
		rental.FloorPlanURL = keptFloorPlan
	}
	raw, _ := json.Marshal(facts)
	rental.ListingJSON = string(raw)
	rental.RawExtract = text
	rental.ScrapeStatus = status
	rental.ScrapeError = scrapeErr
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
	if preserveHousehold {
		metrics = apply.PrefillEmptyMetrics(metrics, rental, facts)
	} else {
		metrics = apply.PrefillMetrics(metrics, rental, facts)
	}
	if err := s.Store.ReplaceMetrics(metrics); err != nil {
		return models.RentalDetail{}, err
	}
	if err := s.Store.RecomputeFlags(rental.ID); err != nil {
		return models.RentalDetail{}, err
	}
	return s.Store.GetDetail(rental.ID)
}

func (s *Server) getRental(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Store.GetRental(id); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Store.EnsureChecklist(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Store.EnsureMetrics(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail, err := s.Store.GetDetail(id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) patchRental(w http.ResponseWriter, r *http.Request) {
	rental, err := s.Store.GetRental(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	var body struct {
		InspectionDate   *string         `json:"inspectionDate"`
		InspectionStatus *string         `json:"inspectionStatus"`
		InspectionBooked *bool           `json:"inspectionBooked"`
		Notes            *string         `json:"notes"`
		Address          *string         `json:"address"`
		Rank             json.RawMessage `json:"rank"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	rankPresent, rank, err := parseRankJSON(body.Rank)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	status, err := inspectionStatusFromBody(body.InspectionStatus, body.InspectionBooked)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.InspectionDate != nil {
		rental.InspectionDate = *body.InspectionDate
	}
	if status != nil {
		rental.InspectionStatus = *status
	}
	if body.Notes != nil {
		rental.Notes = *body.Notes
	}
	if body.Address != nil {
		rental.Address = *body.Address
	}
	if body.InspectionDate != nil || status != nil || body.Notes != nil || body.Address != nil {
		if err := s.Store.SaveRental(rental); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if rankPresent {
		if err := s.Store.SetRank(rental.ID, rank); err != nil {
			if errors.Is(err, store.ErrInvalidRank) {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else if body.InspectionDate == nil && status == nil && body.Notes == nil && body.Address == nil {
		if err := s.Store.SaveRental(rental); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	detail, _ := s.Store.GetDetail(rental.ID)
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) deleteRental(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteRental(r.PathValue("id")); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) patchChecklist(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []models.ChecklistItem `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	id := r.PathValue("id")
	if err := s.Store.SaveChecklist(id, body.Items); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	detail, err := s.Store.GetDetail(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) patchMetrics(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Metrics []models.Metric `json:"metrics"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	id := r.PathValue("id")
	if err := s.Store.SaveMetrics(id, body.Metrics); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	detail, _ := s.Store.GetDetail(id)
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) patchDossier(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Metrics          []models.Metric        `json:"metrics"`
		Items            []models.ChecklistItem `json:"items"`
		Checklist        []models.ChecklistItem `json:"checklist"`
		Notes            *string                `json:"notes"`
		InspectionDate   *string                `json:"inspectionDate"`
		InspectionStatus *string                `json:"inspectionStatus"`
		InspectionBooked *bool                  `json:"inspectionBooked"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	id := r.PathValue("id")
	if _, err := s.Store.GetRental(id); err != nil {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	items := body.Items
	if len(items) == 0 {
		items = body.Checklist
	}
	status, err := inspectionStatusFromBody(body.InspectionStatus, body.InspectionBooked)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Store.SaveDossier(id, body.Metrics, items, body.Notes, body.InspectionDate, status); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "rental not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	detail, err := s.Store.GetDetail(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) patchFloorPlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rental, err := s.Store.GetRental(id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var body struct {
		FloorPlanURL    *string                 `json:"floorPlanUrl"`
		FloorPlanLayout *models.FloorPlanLayout `json:"floorPlanLayout"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	floorPlanURL := rental.FloorPlanURL
	replaceStoredImage := false
	if body.FloorPlanURL != nil {
		raw := strings.TrimSpace(*body.FloorPlanURL)
		if raw == "" {
			floorPlanURL = ""
		} else if allowed, ok := listings.AllowedImageURL(raw); ok {
			floorPlanURL = allowed
			replaceStoredImage = true
		} else {
			writeError(w, http.StatusBadRequest, "floorPlanUrl is invalid")
			return
		}
	}
	layout := rental.FloorPlanLayout
	if body.FloorPlanLayout != nil {
		layout = *body.FloorPlanLayout
	}
	if err := s.Store.SaveFloorPlan(id, floorPlanURL, layout); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if replaceStoredImage {
		if err := s.Store.DeleteFloorPlanImage(id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	detail, err := s.Store.GetDetail(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

const maxFloorPlanImageBytes = 8 << 20

func floorPlanImageType(data []byte) (string, bool) {
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return http.DetectContentType(data), true
	default:
		return "", false
	}
}

func (s *Server) getFloorPlanImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Store.GetRental(id); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	contentType, data, err := s.Store.GetFloorPlanImage(id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "floor plan image not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) putFloorPlanImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Store.GetRental(id); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFloorPlanImageBytes+1024)
	if err := r.ParseMultipartForm(maxFloorPlanImageBytes); err != nil {
		writeError(w, http.StatusBadRequest, "floor plan image is too large or invalid")
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "image file is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFloorPlanImageBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read floor plan image")
		return
	}
	if len(data) == 0 || len(data) > maxFloorPlanImageBytes {
		writeError(w, http.StatusBadRequest, "floor plan image is too large or invalid")
		return
	}
	contentType, ok := floorPlanImageType(data)
	if !ok {
		writeError(w, http.StatusBadRequest, "floor plan image must be a JPEG, PNG, WebP, or GIF")
		return
	}
	if err := s.Store.SaveFloorPlanImage(id, contentType, data); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail, err := s.Store.GetDetail(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) deleteFloorPlanImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rental, err := s.Store.GetRental(id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Store.DeleteFloorPlanImage(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Store.SaveFloorPlan(id, "", rental.FloorPlanLayout); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	detail, err := s.Store.GetDetail(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) listFurniture(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListFurniture()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createFurniture(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string  `json:"name"`
		WidthM float64 `json:"widthM"`
		DepthM float64 `json:"depthM"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	item, err := s.Store.CreateFurniture(body.Name, body.WidthM, body.DepthM)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) patchFurniture(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	current, err := s.Store.GetFurniture(id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "furniture not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var body struct {
		Name   *string  `json:"name"`
		WidthM *float64 `json:"widthM"`
		DepthM *float64 `json:"depthM"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	name := current.Name
	width := current.WidthM
	depth := current.DepthM
	if body.Name != nil {
		name = *body.Name
	}
	if body.WidthM != nil {
		width = *body.WidthM
	}
	if body.DepthM != nil {
		depth = *body.DepthM
	}
	item, err := s.Store.UpdateFurniture(id, name, width, depth)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteFurniture(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.Store.DeleteFurniture(id); err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "furniture not found")
		return
	} else if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) getFlags(w http.ResponseWriter, r *http.Request) {
	flags, err := s.Store.Flags(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, flags)
}

func (s *Server) processOne(w http.ResponseWriter, r *http.Request) {
	detail, err := s.processRental(r, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) processAll(w http.ResponseWriter, r *http.Request) {
	rentals, err := s.Store.ListRentals()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var out []models.RentalDetail
	for _, rental := range rentals {
		detail, err := s.processRental(r, rental.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, detail)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) processRental(r *http.Request, id string) (models.RentalDetail, error) {
	if err := s.Store.RecomputeFlags(id); err != nil {
		return models.RentalDetail{}, err
	}
	detail, err := s.Store.GetDetail(id)
	if err != nil {
		return detail, err
	}
	result := scoring.Deterministic(detail.Checklist, detail.Rental, detail.Rental.MissingCount)
	if s.AI.Enabled() {
		payload, _ := json.MarshalIndent(detail, "", "  ")
		aiScore, err := s.AI.ScoreRental(r.Context(), string(payload))
		if err == nil {
			result = scoring.ApplyAI(result, aiScore)
		} else {
			result.Breakdown.Notes = strings.TrimSpace(result.Breakdown.Notes + " GPT scoring unavailable: " + err.Error())
		}
	}
	result.Breakdown = scoring.ClampBreakdown(result.Breakdown)
	if detail.Rental.UnmetCount > 0 && result.Recommendation == "" {
		result.Recommendation = "Hard requirements are unmet. Review those flags before treating the score as a recommendation."
	}
	if result.Recommendation == "" {
		result.Recommendation = "Provisional assessment based on currently known checklist evidence."
	}
	if err := s.Store.SaveScore(id, result.Breakdown, result.Recommendation, result.Strengths, result.Concerns); err != nil {
		return detail, err
	}
	return s.Store.GetDetail(id)
}

func (s *Server) getChat(w http.ResponseWriter, r *http.Request) {
	thread, err := s.Store.LatestThread()
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusOK, map[string]any{"thread": nil, "messages": []models.ChatMessage{}})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	messages, err := s.Store.Messages(thread.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"thread": thread, "messages": messages})
}

func (s *Server) postChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Message   string   `json:"message"`
		RentalIDs []string `json:"rentalIds"`
		ThreadID  string   `json:"threadId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Message) == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}

	threadID := body.ThreadID
	if threadID == "" {
		thread, err := s.Store.CreateThread("Apartment comparison", body.RentalIDs)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		threadID = thread.ID
	}
	if _, err := s.Store.AddMessage(threadID, "user", body.Message); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	contextText, err := s.chatContext(body.RentalIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	summaryText, err := s.chatSummary(body.RentalIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	system := `You are helping compare rental apartments for a household inspection.
Always mention unmet requirements and missing information when comparing or recommending.
Do not treat unknown checklist items as confirmed.
Hard requirements: max $1,200/week, unfurnished, 3 bedrooms or 2 bedrooms plus 1 study, 2 bathrooms, bathtub, air conditioning. Parking is recorded as none, 1, or 2 slots.
Scores are out of 100 and never override unmet hard requirements.
Household rank is a preference order where 1 is the top choice. Unranked apartments have no household rank. Rank is separate from the inspection score.

CURRENT APARTMENTS:
` + contextText

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, _ := w.(http.Flusher)
	fmt.Fprintf(w, "event: thread\ndata: %s\n\n", threadID)
	if flusher != nil {
		flusher.Flush()
	}

	var reply string
	if s.AI.Enabled() {
		reply, err = s.AI.ChatStream(r.Context(), system, body.Message, func(delta string) error {
			payload, _ := json.Marshal(map[string]string{"delta": delta})
			fmt.Fprintf(w, "data: %s\n\n", payload)
			if flusher != nil {
				flusher.Flush()
			}
			return nil
		})
		if err != nil {
			reply = fallbackChat(body.Message, summaryText) + "\n\n(GPT chat unavailable: " + err.Error() + ")"
			payload, _ := json.Marshal(map[string]string{"delta": reply})
			fmt.Fprintf(w, "data: %s\n\n", payload)
		}
	} else {
		reply = fallbackChat(body.Message, summaryText)
		payload, _ := json.Marshal(map[string]string{"delta": reply})
		fmt.Fprintf(w, "data: %s\n\n", payload)
	}
	_, _ = s.Store.AddMessage(threadID, "assistant", reply)
	fmt.Fprintf(w, "event: done\ndata: {}\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func (s *Server) chatContext(ids []string) (string, error) {
	rentals, err := s.Store.ListRentals()
	if err != nil {
		return "", err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var b strings.Builder
	for _, rental := range rentals {
		if len(want) > 0 && !want[rental.ID] {
			continue
		}
		detail, err := s.Store.GetDetail(rental.ID)
		if err != nil {
			return "", err
		}
		raw, _ := json.Marshal(detail)
		b.Write(raw)
		b.WriteString("\n\n")
	}
	if b.Len() == 0 {
		return "No apartments saved yet.", nil
	}
	return b.String(), nil
}

func fallbackChat(message, summaryText string) string {
	return "GPT is not configured, so this is a local comparison from stored scores and flags.\n\nQuestion: " + message + "\n\n" + summaryText
}

func (s *Server) chatSummary(ids []string) (string, error) {
	rentals, err := s.Store.ListRentals()
	if err != nil {
		return "", err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var b strings.Builder
	count := 0
	for _, rental := range rentals {
		if len(want) > 0 && !want[rental.ID] {
			continue
		}
		detail, err := s.Store.GetDetail(rental.ID)
		if err != nil {
			return "", err
		}
		count++
		score := "unscored"
		if rental.Score != nil {
			score = fmt.Sprintf("%.0f/100", *rental.Score)
			if rental.ScoreProvisional {
				score += " provisional"
			}
		}
		rank := "unranked"
		if rental.Rank != nil {
			rank = fmt.Sprintf("rank %d", *rental.Rank)
		}
		fmt.Fprintf(&b, "%s — %s, %s, %d unmet, %d missing.\n", rental.Address, rank, score, rental.UnmetCount, rental.MissingCount)
		for _, f := range detail.Flags {
			if f.Type == "unmet" {
				fmt.Fprintf(&b, "  Unmet: %s — %s\n", f.Label, f.Reason)
			}
		}
		missingShown := 0
		for _, f := range detail.Flags {
			if f.Type == "missing" && missingShown < 8 {
				fmt.Fprintf(&b, "  Missing: %s\n", f.Label)
				missingShown++
			}
		}
		b.WriteByte('\n')
	}
	if count == 0 {
		return "No apartments saved yet.", nil
	}
	return b.String(), nil
}

func inspectionStatusFromBody(status *string, booked *bool) (*string, error) {
	if status != nil {
		value := strings.ToLower(strings.TrimSpace(*status))
		if !models.ValidInspectionStatus(value) {
			return nil, fmt.Errorf("inspection status must be no, contacted, booked, or complete")
		}
		return &value, nil
	}
	if booked != nil {
		value := models.InspectionStatusFromBooked(*booked)
		return &value, nil
	}
	return nil, nil
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func ReadAll(r io.Reader) string {
	b, _ := io.ReadAll(r)
	return string(b)
}
