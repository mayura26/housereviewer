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
	authOK     map[string]windowCounter
	authFail   map[string]windowCounter
	okLimit    int
	okWindow   time.Duration
	failLimit  int
	failWindow time.Duration
	now        func() time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		authOK:     map[string]windowCounter{},
		authFail:   map[string]windowCounter{},
		okLimit:    60,
		okWindow:   time.Minute,
		failLimit:  10,
		failWindow: 15 * time.Minute,
		now:        time.Now,
	}
}

func (l *rateLimiter) allowAuthenticated(ip string) bool {
	return l.allow(l.authOK, ip, l.okLimit, l.okWindow)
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

func (l *rateLimiter) allow(store map[string]windowCounter, ip string, limit int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	entry := store[ip]
	if now.After(entry.reset) {
		entry = windowCounter{reset: now.Add(window)}
	}
	if entry.count >= limit {
		store[ip] = entry
		return false
	}
	entry.count++
	store[ip] = entry
	return true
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
