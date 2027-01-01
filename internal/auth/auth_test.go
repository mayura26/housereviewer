package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPasswordAndSession(t *testing.T) {
	m := New("secret-pass", "session-secret")
	if m.CheckPassword("wrong") {
		t.Fatal("expected wrong password to fail")
	}
	if !m.CheckPassword("secret-pass") {
		t.Fatal("expected correct password to pass")
	}

	rec := httptest.NewRecorder()
	if err := m.IssueCookie(rec, false); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/rentals", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	if !m.ValidRequest(req) {
		t.Fatal("expected issued cookie to be valid")
	}
}
