package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"housereviwer/internal/ai"
	"housereviwer/internal/auth"
	"housereviwer/internal/db"
	"housereviwer/internal/listings"
	"housereviwer/internal/models"
	"housereviwer/internal/store"
)

const testIngestToken = "abcdefghijklmnopqrstuvwxyz123456"

func testServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	sqlDB, _, err := db.OpenLocalForTest(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	migration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "001_init.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(sqlDB, string(migration)); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureInspectionBookedColumn(sqlDB); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureListingMediaColumns(sqlDB); err != nil {
		t.Fatal(err)
	}
	originalFetch := listings.FetchPage
	listings.FetchPage = func(raw string) listings.FetchResult {
		source, parsed, _ := listings.AllowedURL(raw)
		url := raw
		if parsed != nil {
			url = parsed.String()
		}
		return listings.FetchResult{
			URL:     url,
			Source:  source,
			Blocked: true,
			Error:   "listing page could not be read automatically",
		}
	}
	t.Cleanup(func() { listings.FetchPage = originalFetch })
	st := store.New(sqlDB)
	if err := st.RefreshMetricDefs(); err != nil {
		t.Fatal(err)
	}
	if err := st.RefreshChecklistDefs(); err != nil {
		t.Fatal(err)
	}
	if err := st.SeedFurniture(); err != nil {
		t.Fatal(err)
	}
	return &Server{
		Store:       st,
		Auth:        auth.New("pw", "secret"),
		Ingest:      auth.NewIngestTokens(""),
		IngestLimit: newRateLimiter(),
		AI:          ai.New("", "gpt-5.4"),
		DBMode:      "test",
	}
}

func ingestServer(t *testing.T) *Server {
	t.Helper()
	srv := testServer(t)
	srv.Ingest = auth.NewIngestTokens(testIngestToken)
	return srv
}

func ingestRequest(method, path, body string) *http.Request {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+testIngestToken)
	req.RemoteAddr = "203.0.113.10:1234"
	return req
}

func TestUnauthorizedAPI(t *testing.T) {
	srv := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/rentals", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestLoginAndPasteIngestFlags(t *testing.T) {
	srv := testServer(t)
	login := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"pw"}`))
	login.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, login)
	if loginRec.Code != 200 {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	cookie := loginRec.Result().Cookies()[0]

	body := map[string]string{
		"url": "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"pastedText": `930/20 Gadigal Ave, Zetland, NSW 2017
$1,150 per week
Available now
2 bedder+Study
2 bathrooms
ensuite with bath
Air conditioning
Secure parking`,
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var detail struct {
		Rental struct {
			UnmetCount   int `json:"unmetCount"`
			MissingCount int `json:"missingCount"`
		} `json:"rental"`
		Flags []struct {
			Type string `json:"type"`
		} `json:"flags"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Rental.MissingCount == 0 {
		t.Fatal("expected missing information flags after listing ingest")
	}
}

func TestPatchInspectionStatus(t *testing.T) {
	srv := testServer(t)
	login := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"pw"}`))
	login.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, login)
	if loginRec.Code != 200 {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	cookie := loginRec.Result().Cookies()[0]

	createBody := map[string]string{
		"url":        "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"pastedText": "930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedrooms\n2 bathrooms",
	}
	raw, _ := json.Marshal(createBody)
	createReq := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	createRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Rental struct {
			ID               string `json:"id"`
			InspectionStatus string `json:"inspectionStatus"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Rental.InspectionStatus != "no" {
		t.Fatalf("expected new rental to start with inspectionStatus no, got %q", created.Rental.InspectionStatus)
	}

	contactedReq := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+created.Rental.ID, bytes.NewBufferString(`{"inspectionStatus":"contacted"}`))
	contactedReq.Header.Set("Content-Type", "application/json")
	contactedReq.AddCookie(cookie)
	contactedRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(contactedRec, contactedReq)
	if contactedRec.Code != http.StatusOK {
		t.Fatalf("contacted patch failed: %d %s", contactedRec.Code, contactedRec.Body.String())
	}
	var contacted struct {
		Rental struct {
			InspectionStatus string `json:"inspectionStatus"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(contactedRec.Body.Bytes(), &contacted); err != nil {
		t.Fatal(err)
	}
	if contacted.Rental.InspectionStatus != "contacted" {
		t.Fatalf("expected patched detail to have inspectionStatus contacted, got %q", contacted.Rental.InspectionStatus)
	}

	patchReq := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+created.Rental.ID, bytes.NewBufferString(`{"inspectionStatus":"complete"}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchReq.AddCookie(cookie)
	patchRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch failed: %d %s", patchRec.Code, patchRec.Body.String())
	}
	var patched struct {
		Rental struct {
			InspectionStatus string `json:"inspectionStatus"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(patchRec.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Rental.InspectionStatus != "complete" {
		t.Fatalf("expected patched detail to have inspectionStatus complete, got %q", patched.Rental.InspectionStatus)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/rentals", nil)
	listReq.AddCookie(cookie)
	listRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var listed []struct {
		ID               string `json:"id"`
		InspectionStatus string `json:"inspectionStatus"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].InspectionStatus != "complete" {
		t.Fatalf("expected listed rental to keep inspectionStatus complete, got %#v", listed)
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/rentals/"+created.Rental.ID, nil)
	detailReq.AddCookie(cookie)
	detailRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("detail failed: %d %s", detailRec.Code, detailRec.Body.String())
	}
	var detail struct {
		Rental struct {
			InspectionStatus string `json:"inspectionStatus"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(detailRec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Rental.InspectionStatus != "complete" {
		t.Fatalf("expected detail to keep inspectionStatus complete, got %q", detail.Rental.InspectionStatus)
	}
}

func TestIngestDisabledWithoutToken(t *testing.T) {
	srv := testServer(t)
	req := ingestRequest(http.MethodGet, "/api/ingest/health", "")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestIngestAuthRequired(t *testing.T) {
	srv := ingestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/ingest/health", nil)
	req.RemoteAddr = "203.0.113.10:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/ingest/health", nil)
	req.Header.Set("Authorization", "Bearer wrong-token-wrong-token-wrong-tok")
	req.RemoteAddr = "203.0.113.10:1234"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong token, got %d", rec.Code)
	}

	login := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"pw"}`))
	login.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, login)
	cookie := loginRec.Result().Cookies()[0]
	req = httptest.NewRequest(http.MethodGet, "/api/ingest/health", nil)
	req.AddCookie(cookie)
	req.RemoteAddr = "203.0.113.10:1234"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected cookie session to be rejected, got %d", rec.Code)
	}

	req = ingestRequest(http.MethodGet, "/api/ingest/health?token="+testIngestToken, "")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected query token to be rejected, got %d", rec.Code)
	}
}

func TestIngestFailedAuthRateLimit(t *testing.T) {
	srv := ingestServer(t)
	var last int
	for i := 0; i < 11; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/ingest/health", nil)
		req.Header.Set("Authorization", "Bearer wrong-token-wrong-token-wrong-tok")
		req.RemoteAddr = "203.0.113.44:9999"
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after repeated failed auth, got %d", last)
	}
}

func TestIngestAuthenticatedRequestsAreNotCapped(t *testing.T) {
	srv := ingestServer(t)
	for i := 0; i < 61; i++ {
		req := ingestRequest(http.MethodGet, "/api/ingest/health", "")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
}

func TestIngestStructuredFactsSkipListingFetch(t *testing.T) {
	srv := ingestServer(t)
	var fetches int
	listings.FetchPage = func(raw string) listings.FetchResult {
		fetches++
		source, parsed, _ := listings.AllowedURL(raw)
		url := raw
		if parsed != nil {
			url = parsed.String()
		}
		return listings.FetchResult{
			URL:     url,
			Source:  source,
			Blocked: true,
			Error:   "listing page could not be read automatically",
		}
	}
	payload := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"address":"930/20 Gadigal Ave, Zetland, NSW 2017",
		"weeklyRent":1150,
		"listingText":"930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week"
	}`
	req := ingestRequest(http.MethodPost, "/api/ingest/rentals", payload)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	if fetches != 0 {
		t.Fatalf("expected structured ingest to skip listing fetch, got %d fetches", fetches)
	}
}

func TestIngestURLOnlyStillFetchesListing(t *testing.T) {
	srv := ingestServer(t)
	var fetches int
	listings.FetchPage = func(raw string) listings.FetchResult {
		fetches++
		source, parsed, _ := listings.AllowedURL(raw)
		url := raw
		if parsed != nil {
			url = parsed.String()
		}
		return listings.FetchResult{
			URL:     url,
			Source:  source,
			Blocked: true,
			Error:   "listing page could not be read automatically",
		}
	}
	req := ingestRequest(http.MethodPost, "/api/ingest/rentals", `{"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962"}`)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("url-only create failed: %d %s", rec.Code, rec.Body.String())
	}
	if fetches == 0 {
		t.Fatal("expected URL-only ingest to fetch the listing")
	}
}

func TestIngestRejectsBadPayloads(t *testing.T) {
	srv := ingestServer(t)

	req := ingestRequest(http.MethodPost, "/api/ingest/rentals", `{"url":"https://www.realestate.com.au/property-1","unknown":true}`)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected unknown field 400, got %d %s", rec.Code, rec.Body.String())
	}

	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", `{"url":"https://example.com/listing","weeklyRent":900}`)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected disallowed url 400, got %d %s", rec.Code, rec.Body.String())
	}

	huge := `{"url":"https://www.realestate.com.au/property-1","listingText":"` + strings.Repeat("a", ingestMaxBody) + `"}`
	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", huge)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected oversized body 400, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestIngestCreateUpsertLookupAndPreserveInspection(t *testing.T) {
	srv := ingestServer(t)
	payload := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"address":"930/20 Gadigal Ave, Zetland, NSW 2017",
		"suburb":"Zetland",
		"weeklyRent":1150,
		"bedrooms":2,
		"bathrooms":2,
		"parking":1,
		"hasStudy":true,
		"furnished":false,
		"hasBathtub":true,
		"hasAirConditioning":true,
		"hasSecureParking":true,
		"listingText":"930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedder+Study\n2 bathrooms"
	}`
	req := ingestRequest(http.MethodPost, "/api/ingest/rentals", payload)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"rawExtract"`) {
		t.Fatal("ingest response should omit rawExtract")
	}
	var created struct {
		Created bool `json:"created"`
		Detail  struct {
			Rental struct {
				ID           string   `json:"id"`
				WeeklyRent   *float64 `json:"weeklyRent"`
				MissingCount int      `json:"missingCount"`
				RawExtract   string   `json:"rawExtract"`
			} `json:"rental"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.Created || created.Detail.Rental.ID == "" {
		t.Fatalf("expected created rental, got %#v", created)
	}
	if created.Detail.Rental.WeeklyRent == nil || *created.Detail.Rental.WeeklyRent != 1150 {
		t.Fatal("expected structured rent to be stored")
	}
	if created.Detail.Rental.RawExtract != "" {
		t.Fatal("expected raw extract to be omitted")
	}

	if err := srv.Store.SaveChecklist(created.Detail.Rental.ID, []models.ChecklistItem{{
		Key:    "bathtub",
		Status: models.StatusPass,
		Source: "inspection",
		Note:   "Confirmed at inspection",
	}}); err != nil {
		t.Fatal(err)
	}

	update := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"weeklyRent":1180,
		"hasBathtub":false
	}`
	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", update)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert failed: %d %s", rec.Code, rec.Body.String())
	}
	var updated struct {
		Created bool `json:"created"`
		Detail  struct {
			Rental struct {
				ID         string   `json:"id"`
				WeeklyRent *float64 `json:"weeklyRent"`
				Address    string   `json:"address"`
			} `json:"rental"`
			Checklist []struct {
				Key    string `json:"key"`
				Status string `json:"status"`
				Source string `json:"source"`
			} `json:"checklist"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Created {
		t.Fatal("expected upsert to update the existing rental")
	}
	if updated.Detail.Rental.ID != created.Detail.Rental.ID {
		t.Fatal("expected the same rental id after upsert")
	}
	if updated.Detail.Rental.WeeklyRent == nil || *updated.Detail.Rental.WeeklyRent != 1180 {
		t.Fatal("expected rent to update")
	}
	if updated.Detail.Rental.Address == "" {
		t.Fatal("expected omitted address to be preserved")
	}
	foundInspection := false
	for _, item := range updated.Detail.Checklist {
		if item.Key == "bathtub" {
			foundInspection = true
			if item.Status != "PASS" || item.Source != "inspection" {
				t.Fatalf("expected inspection bathtub result to survive upsert, got %#v", item)
			}
		}
	}
	if !foundInspection {
		t.Fatal("expected bathtub checklist item")
	}

	req = ingestRequest(http.MethodGet, "/api/ingest/rentals?url=https://www.realestate.com.au/property-apartment-nsw-zetland-433597962", "")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("lookup failed: %d %s", rec.Code, rec.Body.String())
	}
	var listed []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != created.Detail.Rental.ID {
		t.Fatalf("expected lookup to find stored rental, got %#v", listed)
	}

	req = ingestRequest(http.MethodGet, "/api/ingest/rentals/"+created.Detail.Rental.ID, "")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"rawExtract"`) {
		t.Fatal("detail response should omit rawExtract")
	}
	var detail struct {
		Metrics []struct {
			Key     string   `json:"key"`
			Kind    string   `json:"kind"`
			Options []string `json:"options"`
			Value   string   `json:"value"`
		} `json:"metrics"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	foundChoice := false
	for _, metric := range detail.Metrics {
		if metric.Key == "master_dims" {
			foundChoice = true
			if metric.Kind != "choice" || len(metric.Options) != 3 || metric.Options[0] != "Small" {
				t.Fatalf("expected closed master bedroom options, got %#v", metric)
			}
		}
	}
	if !foundChoice {
		t.Fatal("expected master_dims metric")
	}

	if err := srv.Store.SaveMetrics(created.Detail.Rental.ID, []models.Metric{{
		Key:   "master_dims",
		Value: "Large",
	}}); err != nil {
		t.Fatal(err)
	}
	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", update)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("second upsert failed: %d %s", rec.Code, rec.Body.String())
	}
	metrics, err := srv.Store.Metrics(created.Detail.Rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, metric := range metrics {
		if metric.Key == "master_dims" {
			kept = true
			if metric.Value != "Large" {
				t.Fatalf("expected inspection metric to survive upsert, got %q", metric.Value)
			}
		}
	}
	if !kept {
		t.Fatal("expected master_dims after upsert")
	}
}

func TestPatchDossierSavesInspectionFieldsTogether(t *testing.T) {
	srv := testServer(t)
	cookie := loginCookie(t, srv)

	createBody := map[string]string{
		"url":        "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"pastedText": "930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedrooms\n2 bathrooms",
	}
	raw, _ := json.Marshal(createBody)
	createReq := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	createRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Rental struct {
			ID string `json:"id"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	payload := `{
		"metrics":[{"key":"master_dims","value":"Large"},{"key":"floor_area","value":"102"}],
		"items":[{"key":"bathtub","status":"PASS","source":"inspection"}],
		"notes":"North facing balcony",
		"inspectionDate":"2027-01-04",
		"inspectionStatus":"booked"
	}`
	req := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+created.Rental.ID+"/dossier", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dossier save failed: %d %s", rec.Code, rec.Body.String())
	}
	var detail struct {
		Rental struct {
			Notes            string `json:"notes"`
			InspectionDate   string `json:"inspectionDate"`
			InspectionStatus string `json:"inspectionStatus"`
			MissingCount     int    `json:"missingCount"`
		} `json:"rental"`
		Metrics []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"metrics"`
		Checklist []struct {
			Key    string `json:"key"`
			Status string `json:"status"`
		} `json:"checklist"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Rental.Notes != "North facing balcony" || detail.Rental.InspectionDate != "2027-01-04" || detail.Rental.InspectionStatus != "booked" {
		t.Fatalf("expected inspection fields to save, got %#v", detail.Rental)
	}
	foundMetric := false
	for _, metric := range detail.Metrics {
		if metric.Key == "master_dims" {
			foundMetric = true
			if metric.Value != "Large" {
				t.Fatalf("expected master_dims Large, got %q", metric.Value)
			}
		}
	}
	if !foundMetric {
		t.Fatal("expected master_dims metric")
	}
	foundItem := false
	for _, item := range detail.Checklist {
		if item.Key == "bathtub" {
			foundItem = true
			if item.Status != "PASS" {
				t.Fatalf("expected bathtub PASS, got %q", item.Status)
			}
		}
	}
	if !foundItem {
		t.Fatal("expected bathtub checklist item")
	}

	bad := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+created.Rental.ID+"/dossier", bytes.NewBufferString(`{"metrics":[{"key":"master_dims","value":"3.4 x 3.5"}]}`))
	bad.Header.Set("Content-Type", "application/json")
	bad.AddCookie(cookie)
	badRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid closed metric 400, got %d %s", badRec.Code, badRec.Body.String())
	}
}

func TestPatchMetricsRejectsInvalidClosedValue(t *testing.T) {
	srv := testServer(t)
	login := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"pw"}`))
	login.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, login)
	cookie := loginRec.Result().Cookies()[0]

	createBody := map[string]string{
		"url":        "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"pastedText": "930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedrooms\n2 bathrooms",
	}
	raw, _ := json.Marshal(createBody)
	createReq := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	createRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Rental struct {
			ID string `json:"id"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	bad := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+created.Rental.ID+"/metrics", bytes.NewBufferString(`{"metrics":[{"key":"master_dims","value":"3.4 x 3.5"}]}`))
	bad.Header.Set("Content-Type", "application/json")
	bad.AddCookie(cookie)
	badRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid closed metric 400, got %d %s", badRec.Code, badRec.Body.String())
	}

	good := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+created.Rental.ID+"/metrics", bytes.NewBufferString(`{"metrics":[{"key":"master_dims","value":"Medium"}]}`))
	good.Header.Set("Content-Type", "application/json")
	good.AddCookie(cookie)
	goodRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(goodRec, good)
	if goodRec.Code != http.StatusOK {
		t.Fatalf("expected closed metric save, got %d %s", goodRec.Code, goodRec.Body.String())
	}
}

func TestIngestImageAndInspectionTimes(t *testing.T) {
	srv := ingestServer(t)
	payload := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"address":"930/20 Gadigal Ave, Zetland, NSW 2017",
		"imageUrl":"https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
		"inspectionTimes":["Sat 3 Jan 10:00 am - 10:15 am"],
		"listingText":"930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedrooms\n2 bathrooms"
	}`
	req := ingestRequest(http.MethodPost, "/api/ingest/rentals", payload)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Detail struct {
			Rental struct {
				ID              string   `json:"id"`
				ImageURL        string   `json:"imageUrl"`
				InspectionTimes []string `json:"inspectionTimes"`
			} `json:"rental"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Detail.Rental.ImageURL == "" {
		t.Fatal("expected imageUrl to be stored")
	}
	if len(created.Detail.Rental.InspectionTimes) != 1 {
		t.Fatalf("expected inspection times, got %#v", created.Detail.Rental.InspectionTimes)
	}

	req = ingestRequest(http.MethodGet, "/api/ingest/rentals", "")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list failed: %d %s", rec.Code, rec.Body.String())
	}
	var listed []struct {
		ImageURL        string   `json:"imageUrl"`
		InspectionTimes []string `json:"inspectionTimes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ImageURL == "" || len(listed[0].InspectionTimes) != 1 {
		t.Fatalf("expected listed photo and times, got %#v", listed)
	}

	update := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"weeklyRent":1180
	}`
	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", update)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert failed: %d %s", rec.Code, rec.Body.String())
	}
	var updated struct {
		Detail struct {
			Rental struct {
				ImageURL        string   `json:"imageUrl"`
				InspectionTimes []string `json:"inspectionTimes"`
			} `json:"rental"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Detail.Rental.ImageURL != created.Detail.Rental.ImageURL {
		t.Fatal("expected omitted imageUrl to be preserved")
	}
	if len(updated.Detail.Rental.InspectionTimes) != 1 {
		t.Fatal("expected omitted inspectionTimes to be preserved")
	}

	bad := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"imageUrl":"https://example.com/photo.jpg"
	}`
	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", bad)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid imageUrl 400, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPasteIngestWithoutMedia(t *testing.T) {
	srv := testServer(t)
	login := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"pw"}`))
	login.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, login)
	cookie := loginRec.Result().Cookies()[0]

	body := map[string]string{
		"url":        "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"pastedText": "930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedrooms\n2 bathrooms",
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var detail struct {
		Rental struct {
			ImageURL        string   `json:"imageUrl"`
			InspectionTimes []string `json:"inspectionTimes"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Rental.ImageURL != "" {
		t.Fatalf("expected no photo without listing media, got %q", detail.Rental.ImageURL)
	}
	if detail.Rental.InspectionTimes == nil {
		t.Fatal("expected inspectionTimes to be an empty array")
	}
}

func loginCookie(t *testing.T, srv *Server) *http.Cookie {
	t.Helper()
	login := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"password":"pw"}`))
	login.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, login)
	if loginRec.Code != 200 {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	return loginRec.Result().Cookies()[0]
}

func createSessionRental(t *testing.T, srv *Server, cookie *http.Cookie, url, address string) string {
	t.Helper()
	body := map[string]string{
		"url":        url,
		"pastedText": address + "\n$1,150 per week\n2 bedrooms\n2 bathrooms",
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Rental struct {
			ID   string `json:"id"`
			Rank *int   `json:"rank"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Rental.Rank != nil {
		t.Fatalf("expected new rental to start unranked, got %#v", created.Rental.Rank)
	}
	return created.Rental.ID
}

func patchSessionRank(t *testing.T, srv *Server, cookie *http.Cookie, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+id, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func listSessionRanks(t *testing.T, srv *Server, cookie *http.Cookie) []struct {
	ID   string `json:"id"`
	Rank *int   `json:"rank"`
} {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/rentals", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list failed: %d %s", rec.Code, rec.Body.String())
	}
	var listed []struct {
		ID   string `json:"id"`
		Rank *int   `json:"rank"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	return listed
}

func rankOf(listed []struct {
	ID   string `json:"id"`
	Rank *int   `json:"rank"`
}, id string) *int {
	for _, item := range listed {
		if item.ID == id {
			return item.Rank
		}
	}
	return nil
}

func TestRentalRankingShuffleClearAndOrder(t *testing.T) {
	srv := testServer(t)
	cookie := loginCookie(t, srv)
	a := createSessionRental(t, srv, cookie, "https://www.realestate.com.au/property-apartment-nsw-zetland-1001", "1 Rank St")
	b := createSessionRental(t, srv, cookie, "https://www.realestate.com.au/property-apartment-nsw-zetland-1002", "2 Rank St")
	c := createSessionRental(t, srv, cookie, "https://www.realestate.com.au/property-apartment-nsw-zetland-1003", "3 Rank St")
	d := createSessionRental(t, srv, cookie, "https://www.realestate.com.au/property-apartment-nsw-zetland-1004", "4 Rank St")

	if rec := patchSessionRank(t, srv, cookie, a, `{"rank":1}`); rec.Code != http.StatusOK {
		t.Fatalf("rank A failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := patchSessionRank(t, srv, cookie, b, `{"rank":2}`); rec.Code != http.StatusOK {
		t.Fatalf("rank B failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := patchSessionRank(t, srv, cookie, c, `{"rank":3}`); rec.Code != http.StatusOK {
		t.Fatalf("rank C failed: %d %s", rec.Code, rec.Body.String())
	}

	if rec := patchSessionRank(t, srv, cookie, d, `{"rank":2}`); rec.Code != http.StatusOK {
		t.Fatalf("insert D at rank 2 failed: %d %s", rec.Code, rec.Body.String())
	}
	listed := listSessionRanks(t, srv, cookie)
	if listed[0].ID != a || listed[1].ID != d || listed[2].ID != b || listed[3].ID != c {
		t.Fatalf("expected ranked order A, D, B, C, got %#v", listed)
	}
	assertRank(t, rankOf(listed, a), 1)
	assertRank(t, rankOf(listed, d), 2)
	assertRank(t, rankOf(listed, b), 3)
	assertRank(t, rankOf(listed, c), 4)

	if rec := patchSessionRank(t, srv, cookie, c, `{"rank":1}`); rec.Code != http.StatusOK {
		t.Fatalf("move C to rank 1 failed: %d %s", rec.Code, rec.Body.String())
	}
	listed = listSessionRanks(t, srv, cookie)
	assertRank(t, rankOf(listed, c), 1)
	assertRank(t, rankOf(listed, a), 2)
	assertRank(t, rankOf(listed, d), 3)
	assertRank(t, rankOf(listed, b), 4)

	if rec := patchSessionRank(t, srv, cookie, d, `{"rank":null}`); rec.Code != http.StatusOK {
		t.Fatalf("clear D rank failed: %d %s", rec.Code, rec.Body.String())
	}
	listed = listSessionRanks(t, srv, cookie)
	if rankOf(listed, d) != nil {
		t.Fatal("expected D to be unranked")
	}
	assertRank(t, rankOf(listed, c), 1)
	assertRank(t, rankOf(listed, a), 2)
	assertRank(t, rankOf(listed, b), 3)
	if listed[len(listed)-1].ID != d {
		t.Fatalf("expected unranked D last, got %#v", listed)
	}

	if rec := patchSessionRank(t, srv, cookie, a, `{"rank":0}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid rank 400, got %d %s", rec.Code, rec.Body.String())
	}

	del := httptest.NewRequest(http.MethodDelete, "/api/rentals/"+c, nil)
	del.AddCookie(cookie)
	delRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(delRec, del)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", delRec.Code, delRec.Body.String())
	}
	listed = listSessionRanks(t, srv, cookie)
	assertRank(t, rankOf(listed, a), 1)
	assertRank(t, rankOf(listed, b), 2)

	missing := httptest.NewRequest(http.MethodDelete, "/api/rentals/"+c, nil)
	missing.AddCookie(cookie)
	missingRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(missingRec, missing)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected missing delete 404, got %d %s", missingRec.Code, missingRec.Body.String())
	}

	notes := patchSessionRank(t, srv, cookie, a, `{"notes":"still first"}`)
	if notes.Code != http.StatusOK {
		t.Fatalf("notes patch failed: %d %s", notes.Code, notes.Body.String())
	}
	var patched struct {
		Rental struct {
			Rank  *int   `json:"rank"`
			Notes string `json:"notes"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(notes.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	assertRank(t, patched.Rental.Rank, 1)
	if patched.Rental.Notes != "still first" {
		t.Fatalf("expected notes to save without wiping rank, got %#v", patched.Rental)
	}
}

func TestIngestRankingAndMediaFields(t *testing.T) {
	srv := ingestServer(t)
	create := func(url, address string, extra string) string {
		t.Helper()
		payload := `{
			"url":"` + url + `",
			"address":"` + address + `",
			"imageUrl":"https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
			"inspectionTimes":["Sat 3 Jan 10:00 am - 10:15 am"]` + extra + `
		}`
		req := ingestRequest(http.MethodPost, "/api/ingest/rentals", payload)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("ingest create failed: %d %s", rec.Code, rec.Body.String())
		}
		var created struct {
			Detail struct {
				Rental struct {
					ID              string   `json:"id"`
					Rank            *int     `json:"rank"`
					ImageURL        string   `json:"imageUrl"`
					InspectionTimes []string `json:"inspectionTimes"`
				} `json:"rental"`
			} `json:"detail"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created.Detail.Rental.ImageURL == "" || len(created.Detail.Rental.InspectionTimes) != 1 {
			t.Fatalf("expected photo and inspection times on create, got %#v", created.Detail.Rental)
		}
		return created.Detail.Rental.ID
	}

	a := create("https://www.realestate.com.au/property-apartment-nsw-zetland-2001", "10 Rank St", `,"rank":1`)
	b := create("https://www.realestate.com.au/property-apartment-nsw-zetland-2002", "20 Rank St", `,"rank":2`)

	req := ingestRequest(http.MethodPatch, "/api/ingest/rentals/"+b, `{"rank":1}`)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest patch rank failed: %d %s", rec.Code, rec.Body.String())
	}
	var patched struct {
		Rental struct {
			ID              string   `json:"id"`
			Rank            *int     `json:"rank"`
			ImageURL        string   `json:"imageUrl"`
			InspectionTimes []string `json:"inspectionTimes"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	assertRank(t, patched.Rental.Rank, 1)
	if patched.Rental.ImageURL == "" || len(patched.Rental.InspectionTimes) != 1 {
		t.Fatalf("expected patch response to keep photo and times, got %#v", patched.Rental)
	}

	req = ingestRequest(http.MethodGet, "/api/ingest/rentals", "")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest list failed: %d %s", rec.Code, rec.Body.String())
	}
	var listed []struct {
		ID              string   `json:"id"`
		Rank            *int     `json:"rank"`
		ImageURL        string   `json:"imageUrl"`
		InspectionTimes []string `json:"inspectionTimes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != b || listed[1].ID != a {
		t.Fatalf("expected ranked ingest list B then A, got %#v", listed)
	}
	assertRank(t, listed[0].Rank, 1)
	assertRank(t, listed[1].Rank, 2)
	if listed[0].ImageURL == "" || len(listed[0].InspectionTimes) != 1 {
		t.Fatalf("expected list to include photo and times, got %#v", listed[0])
	}

	req = ingestRequest(http.MethodGet, "/api/ingest/rentals/"+a, "")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest detail failed: %d %s", rec.Code, rec.Body.String())
	}
	var detail struct {
		Rental struct {
			Rank            *int     `json:"rank"`
			ImageURL        string   `json:"imageUrl"`
			InspectionTimes []string `json:"inspectionTimes"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	assertRank(t, detail.Rental.Rank, 2)
	if detail.Rental.ImageURL == "" || len(detail.Rental.InspectionTimes) != 1 {
		t.Fatalf("expected detail to include photo and times, got %#v", detail.Rental)
	}

	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-2001",
		"weeklyRent":1180
	}`)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest upsert failed: %d %s", rec.Code, rec.Body.String())
	}
	var updated struct {
		Detail struct {
			Rental struct {
				Rank            *int     `json:"rank"`
				ImageURL        string   `json:"imageUrl"`
				InspectionTimes []string `json:"inspectionTimes"`
			} `json:"rental"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	assertRank(t, updated.Detail.Rental.Rank, 2)
	if updated.Detail.Rental.ImageURL == "" || len(updated.Detail.Rental.InspectionTimes) != 1 {
		t.Fatal("expected omitted media and rank to be preserved")
	}

	req = ingestRequest(http.MethodPatch, "/api/ingest/rentals/"+b, `{"rank":null}`)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest clear rank failed: %d %s", rec.Code, rec.Body.String())
	}
	req = ingestRequest(http.MethodGet, "/api/ingest/rentals/"+a, "")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	assertRank(t, detail.Rental.Rank, 1)
}

func assertRank(t *testing.T, got *int, want int) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("expected rank %d, got %#v", want, got)
	}
}

func TestMatrixRequiresSessionAndReturnsChecklist(t *testing.T) {
	srv := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/rentals/matrix", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	cookie := loginCookie(t, srv)
	createBody := map[string]string{
		"url":        "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"pastedText": "930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedrooms\n2 bathrooms\nDishwasher",
	}
	raw, _ := json.Marshal(createBody)
	createReq := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	createRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}

	matrixReq := httptest.NewRequest(http.MethodGet, "/api/rentals/matrix", nil)
	matrixReq.AddCookie(cookie)
	matrixRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(matrixRec, matrixReq)
	if matrixRec.Code != http.StatusOK {
		t.Fatalf("matrix failed: %d %s", matrixRec.Code, matrixRec.Body.String())
	}
	var rows []struct {
		Checklist []struct {
			Key    string `json:"key"`
			Status string `json:"status"`
		} `json:"checklist"`
	}
	if err := json.Unmarshal(matrixRec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 matrix row, got %d", len(rows))
	}
	found := false
	for _, item := range rows[0].Checklist {
		if item.Key == "dishwasher" {
			found = true
			if item.Status != "PASS" {
				t.Fatalf("expected dishwasher PASS, got %s", item.Status)
			}
		}
		if item.Key == "pool" && item.Status == "" {
			t.Fatal("expected pool checklist status")
		}
	}
	if !found {
		t.Fatal("matrix checklist missing dishwasher")
	}
}

func TestCreatePrefillsAmenitiesAndBackfillsChecklist(t *testing.T) {
	srv := testServer(t)
	cookie := loginCookie(t, srv)
	createBody := map[string]string{
		"url":        "https://www.realestate.com.au/property-apartment-nsw-zetland-111",
		"pastedText": "12/1 Example St, Zetland, NSW 2017\n$980 per week\n2 bedrooms\n2 bathrooms\nWashing machine, clothes dryer, dishwasher and swimming pool.",
	}
	raw, _ := json.Marshal(createBody)
	createReq := httptest.NewRequest(http.MethodPost, "/api/rentals", bytes.NewReader(raw))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	createRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Rental struct {
			ID string `json:"id"`
		} `json:"rental"`
		Checklist []struct {
			Key    string `json:"key"`
			Status string `json:"status"`
		} `json:"checklist"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, item := range created.Checklist {
		got[item.Key] = item.Status
	}
	for _, key := range []string{"washer", "dryer", "dishwasher", "pool"} {
		if got[key] != "PASS" {
			t.Fatalf("%s status = %s", key, got[key])
		}
	}
	if got["parcel_location"] != "UNKNOWN" {
		t.Fatalf("parcel location should stay unknown until inspection, got %s", got["parcel_location"])
	}

	if _, err := srv.Store.DB.Exec(`DELETE FROM checklist_items WHERE rental_id = ? AND item_key = 'washer'`, created.Rental.ID); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.RefreshChecklistDefs(); err != nil {
		t.Fatal(err)
	}
	items, err := srv.Store.Checklist(created.Rental.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundWasher := false
	for _, item := range items {
		if item.Key == "washer" {
			foundWasher = true
		}
	}
	if !foundWasher {
		t.Fatal("expected washer checklist row after backfill")
	}
}

func TestIngestAmenityFacts(t *testing.T) {
	srv := ingestServer(t)
	req := ingestRequest(http.MethodPost, "/api/ingest/rentals", `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-222",
		"hasWasher":true,
		"hasDryer":false,
		"hasDishwasher":true,
		"hasPool":true
	}`)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ingest failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Detail struct {
			Checklist []struct {
				Key    string `json:"key"`
				Status string `json:"status"`
			} `json:"checklist"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, item := range created.Detail.Checklist {
		got[item.Key] = item.Status
	}
	if got["washer"] != "PASS" || got["dryer"] != "FAIL" || got["dishwasher"] != "PASS" || got["pool"] != "PASS" {
		t.Fatalf("amenity checklist = %#v", got)
	}
}

func TestIngestFloorPlanURL(t *testing.T) {
	srv := ingestServer(t)
	payload := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"address":"930/20 Gadigal Ave, Zetland, NSW 2017",
		"floorPlanUrl":"https://i2.au.reastatic.net/800x600/floorplan-aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
		"listingText":"930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\n2 bedrooms\n2 bathrooms"
	}`
	req := ingestRequest(http.MethodPost, "/api/ingest/rentals", payload)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Detail struct {
			Rental struct {
				ID           string `json:"id"`
				FloorPlanURL string `json:"floorPlanUrl"`
			} `json:"rental"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Detail.Rental.FloorPlanURL == "" {
		t.Fatal("expected floorPlanUrl to be stored")
	}

	update := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"weeklyRent":1180
	}`
	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", update)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert failed: %d %s", rec.Code, rec.Body.String())
	}
	var updated struct {
		Detail struct {
			Rental struct {
				FloorPlanURL string `json:"floorPlanUrl"`
			} `json:"rental"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Detail.Rental.FloorPlanURL != created.Detail.Rental.FloorPlanURL {
		t.Fatal("expected omitted floorPlanUrl to be preserved")
	}

	bad := `{
		"url":"https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
		"floorPlanUrl":"https://example.com/floorplan.jpg"
	}`
	req = ingestRequest(http.MethodPost, "/api/ingest/rentals", bad)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid floorPlanUrl 400, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestSessionFloorPlanAndFurniture(t *testing.T) {
	srv := testServer(t)
	cookie := loginCookie(t, srv)
	id := createSessionRental(t, srv, cookie, "https://www.realestate.com.au/property-apartment-nsw-zetland-88", "Floor plan apartment")

	listReq := httptest.NewRequest(http.MethodGet, "/api/furniture", nil)
	listReq.AddCookie(cookie)
	listRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("furniture list failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var furniture []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &furniture); err != nil {
		t.Fatal(err)
	}
	if len(furniture) < 6 {
		t.Fatalf("expected seeded furniture, got %#v", furniture)
	}

	createFurniture := httptest.NewRequest(http.MethodPost, "/api/furniture", bytes.NewBufferString(`{"name":"Sofa","widthM":2.1,"depthM":0.9}`))
	createFurniture.Header.Set("Content-Type", "application/json")
	createFurniture.AddCookie(cookie)
	createFurnitureRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createFurnitureRec, createFurniture)
	if createFurnitureRec.Code != http.StatusCreated {
		t.Fatalf("create furniture failed: %d %s", createFurnitureRec.Code, createFurnitureRec.Body.String())
	}

	body := `{
		"floorPlanUrl":"https://i2.au.reastatic.net/800x600/floorplan-abc/image.jpg",
		"floorPlanLayout":{
			"calibration":{"x1":0.1,"y1":0.2,"x2":0.4,"y2":0.2,"metres":3.4},
			"placements":[{"id":"place-1","furnitureId":"queen-bed","x":0.33,"y":0.51,"rotation":90}]
		}
	}`
	req := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+id+"/floorplan", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save floor plan failed: %d %s", rec.Code, rec.Body.String())
	}
	var detail struct {
		Rental struct {
			FloorPlanURL    string `json:"floorPlanUrl"`
			FloorPlanLayout struct {
				Calibration *struct {
					Metres float64 `json:"metres"`
				} `json:"calibration"`
				Placements []struct {
					FurnitureID string `json:"furnitureId"`
				} `json:"placements"`
			} `json:"floorPlanLayout"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Rental.FloorPlanURL == "" || detail.Rental.FloorPlanLayout.Calibration == nil || detail.Rental.FloorPlanLayout.Calibration.Metres != 3.4 {
		t.Fatalf("expected saved floor plan, got %#v", detail.Rental)
	}
	if len(detail.Rental.FloorPlanLayout.Placements) != 1 || detail.Rental.FloorPlanLayout.Placements[0].FurnitureID != "queen-bed" {
		t.Fatalf("expected queen bed placement, got %#v", detail.Rental.FloorPlanLayout.Placements)
	}
}

func TestSessionFloorPlanImageUpload(t *testing.T) {
	srv := testServer(t)
	cookie := loginCookie(t, srv)
	id := createSessionRental(t, srv, cookie, "https://www.realestate.com.au/property-apartment-nsw-zetland-89", "Uploaded floor plan apartment")

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}

	unauth := httptest.NewRequest(http.MethodGet, "/api/rentals/"+id+"/floorplan-image", nil)
	unauthRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(unauthRec, unauth)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthenticated image read to fail, got %d", unauthRec.Code)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "plan.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(pngBuf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	upload := httptest.NewRequest(http.MethodPost, "/api/rentals/"+id+"/floorplan-image", &body)
	upload.Header.Set("Content-Type", writer.FormDataContentType())
	upload.AddCookie(cookie)
	uploadRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(uploadRec, upload)
	if uploadRec.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", uploadRec.Code, uploadRec.Body.String())
	}
	var uploaded struct {
		Rental struct {
			FloorPlanURL    string `json:"floorPlanUrl"`
			FloorPlanStored bool   `json:"floorPlanStored"`
			Notes           string `json:"notes"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(uploadRec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if !uploaded.Rental.FloorPlanStored || uploaded.Rental.FloorPlanURL != "" {
		t.Fatalf("expected stored image with empty url, got %#v", uploaded.Rental)
	}

	imageReq := httptest.NewRequest(http.MethodGet, "/api/rentals/"+id+"/floorplan-image", nil)
	imageReq.AddCookie(cookie)
	imageRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(imageRec, imageReq)
	if imageRec.Code != http.StatusOK {
		t.Fatalf("image read failed: %d %s", imageRec.Code, imageRec.Body.String())
	}
	if imageRec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected image/png, got %s", imageRec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(imageRec.Body.Bytes(), pngBuf.Bytes()) {
		t.Fatal("stored floor plan bytes did not match upload")
	}

	keep := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+id+"/floorplan", bytes.NewBufferString(`{"floorPlanUrl":"","floorPlanLayout":{"calibration":null,"placements":[]}}`))
	keep.Header.Set("Content-Type", "application/json")
	keep.AddCookie(cookie)
	keepRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(keepRec, keep)
	if keepRec.Code != http.StatusOK {
		t.Fatalf("layout save failed: %d %s", keepRec.Code, keepRec.Body.String())
	}
	var kept struct {
		Rental struct {
			FloorPlanStored bool `json:"floorPlanStored"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(keepRec.Body.Bytes(), &kept); err != nil {
		t.Fatal(err)
	}
	if !kept.Rental.FloorPlanStored {
		t.Fatal("expected empty floorPlanUrl to keep the stored image")
	}

	replace := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+id+"/floorplan", bytes.NewBufferString(`{"floorPlanUrl":"https://i2.au.reastatic.net/800x600/floorplan-abc/image.jpg"}`))
	replace.Header.Set("Content-Type", "application/json")
	replace.AddCookie(cookie)
	replaceRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(replaceRec, replace)
	if replaceRec.Code != http.StatusOK {
		t.Fatalf("url replace failed: %d %s", replaceRec.Code, replaceRec.Body.String())
	}
	var replaced struct {
		Rental struct {
			FloorPlanURL    string `json:"floorPlanUrl"`
			FloorPlanStored bool   `json:"floorPlanStored"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(replaceRec.Body.Bytes(), &replaced); err != nil {
		t.Fatal(err)
	}
	if replaced.Rental.FloorPlanURL == "" || replaced.Rental.FloorPlanStored {
		t.Fatalf("expected listing url to replace stored image, got %#v", replaced.Rental)
	}

	missing := httptest.NewRequest(http.MethodGet, "/api/rentals/"+id+"/floorplan-image", nil)
	missing.AddCookie(cookie)
	missingRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(missingRec, missing)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected stored image to be removed after url save, got %d", missingRec.Code)
	}
}
