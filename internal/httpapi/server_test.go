package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"housereviwer/internal/ai"
	"housereviwer/internal/auth"
	"housereviwer/internal/db"
	"housereviwer/internal/store"
)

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
	return &Server{
		Store:  store.New(sqlDB),
		Auth:   auth.New("pw", "secret"),
		AI:     ai.New("", "gpt-5.4"),
		DBMode: "test",
	}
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

func TestPatchInspectionBooked(t *testing.T) {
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
			InspectionBooked bool   `json:"inspectionBooked"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Rental.InspectionBooked {
		t.Fatal("expected new rental to start with inspectionBooked false")
	}

	patchReq := httptest.NewRequest(http.MethodPatch, "/api/rentals/"+created.Rental.ID, bytes.NewBufferString(`{"inspectionBooked":true}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchReq.AddCookie(cookie)
	patchRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch failed: %d %s", patchRec.Code, patchRec.Body.String())
	}
	var patched struct {
		Rental struct {
			InspectionBooked bool `json:"inspectionBooked"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(patchRec.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if !patched.Rental.InspectionBooked {
		t.Fatal("expected patched detail to have inspectionBooked true")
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
		InspectionBooked bool   `json:"inspectionBooked"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || !listed[0].InspectionBooked {
		t.Fatalf("expected listed rental to keep inspectionBooked true, got %#v", listed)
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
			InspectionBooked bool `json:"inspectionBooked"`
		} `json:"rental"`
	}
	if err := json.Unmarshal(detailRec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if !detail.Rental.InspectionBooked {
		t.Fatal("expected detail to keep inspectionBooked true")
	}
}
