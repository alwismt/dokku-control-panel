package middleware

import (
	"net/url"
	"strings"
)

// originsEquivalent reports whether a and b are the same origin after trimming
// trailing slashes and treating localhost and 127.0.0.1 as the same host.
func originsEquivalent(a, b string) bool {
	na, okA := normalizeOrigin(a)
	nb, okB := normalizeOrigin(b)
	return okA && okB && na == nb
}

func normalizeOrigin(raw string) (string, bool) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "127.0.0.1" {
		host = "localhost"
	}
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	return strings.ToLower(u.Scheme) + "://" + host + ":" + port, true
}

// requestOriginAllowed allows a browser Origin when it matches the configured
// ORIGIN (with localhost/127.0.0.1 equivalence) or the same host the request
// was sent to (embedded SPA served by this process).
func requestOriginAllowed(origin, configured, host string, https bool) bool {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return true
	}
	if originsEquivalent(origin, configured) {
		return true
	}
	scheme := "http"
	if https {
		scheme = "https"
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	return originsEquivalent(origin, scheme+"://"+host)
}
