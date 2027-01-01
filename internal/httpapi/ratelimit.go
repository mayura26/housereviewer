package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type windowCounter struct {
	count int
	reset time.Time
}

type rateLimiter struct {
	mu         sync.Mutex
	authFail   map[string]windowCounter
	failLimit  int
	failWindow time.Duration
	now        func() time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		authFail:   map[string]windowCounter{},
		failLimit:  10,
		failWindow: 15 * time.Minute,
		now:        time.Now,
	}
}

func (l *rateLimiter) blockedFailedAuth(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.authFail[ip]
	now := l.now()
	if !ok || now.After(entry.reset) {
		return false
	}
	return entry.count >= l.failLimit
}

func (l *rateLimiter) recordFailedAuth(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	entry := l.authFail[ip]
	if now.After(entry.reset) {
		entry = windowCounter{reset: now.Add(l.failWindow)}
	}
	entry.count++
	l.authFail[ip] = entry
}

func (l *rateLimiter) resetFailedAuth(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.authFail, ip)
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		if ip := net.ParseIP(strings.TrimSpace(r.RemoteAddr)); ip != nil {
			return ip.String()
		}
		if strings.TrimSpace(r.RemoteAddr) != "" {
			return r.RemoteAddr
		}
		return "unknown"
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return host
}
