package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const CookieName = "hr_session"

type Manager struct {
	password []byte
	secret   []byte
	ttl      time.Duration
}

func New(password, secret string) *Manager {
	return &Manager{
		password: []byte(password),
		secret:   []byte(secret),
		ttl:      30 * 24 * time.Hour,
	}
}

func (m *Manager) CheckPassword(password string) bool {
	got := []byte(password)
	if len(got) != len(m.password) {
		subtle.ConstantTimeCompare(m.password, m.password)
		return false
	}
	return subtle.ConstantTimeCompare(got, m.password) == 1
}

func (m *Manager) IssueCookie(w http.ResponseWriter, secure bool) error {
	exp := time.Now().Add(m.ttl).Unix()
	nonce, err := randomHex(16)
	if err != nil {
		return err
	}
	payload := fmt.Sprintf("%d.%s", exp, nonce)
	sig := m.sign(payload)
	value := base64.RawURLEncoding.EncodeToString([]byte(payload + "." + sig))
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		Expires:  time.Unix(exp, 0),
		MaxAge:   int(m.ttl.Seconds()),
	})
	return nil
}

func (m *Manager) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (m *Manager) ValidRequest(r *http.Request) bool {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return false
	}
	parts := strings.Split(string(raw), ".")
	if len(parts) != 3 {
		return false
	}
	payload := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(parts[2]), []byte(m.sign(payload))) {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return true
}

func (m *Manager) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.ValidRequest(r) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
