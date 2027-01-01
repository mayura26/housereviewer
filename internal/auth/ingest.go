package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

type IngestTokens struct {
	tokenHash [32]byte
	enabled   bool
}

func NewIngestTokens(token string) *IngestTokens {
	token = strings.TrimSpace(token)
	if token == "" {
		return &IngestTokens{}
	}
	return &IngestTokens{
		tokenHash: sha256.Sum256([]byte(token)),
		enabled:   true,
	}
}

func (t *IngestTokens) Enabled() bool {
	return t != nil && t.enabled
}

func (t *IngestTokens) ValidBearer(r *http.Request) bool {
	if t == nil || !t.enabled {
		return false
	}
	if hasQueryToken(r) {
		return false
	}
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	scheme, value, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	got := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return subtle.ConstantTimeCompare(got[:], t.tokenHash[:]) == 1
}

func hasQueryToken(r *http.Request) bool {
	query := r.URL.Query()
	for _, key := range []string{"token", "access_token", "ingest_token", "api_key", "authorization"} {
		if strings.TrimSpace(query.Get(key)) != "" {
			return true
		}
	}
	return false
}
