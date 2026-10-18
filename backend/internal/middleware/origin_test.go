package middleware

import "testing"

func TestOriginsEquivalentLocalhost(t *testing.T) {
	if !originsEquivalent("http://localhost:8080", "http://127.0.0.1:8080") {
		t.Fatal("localhost and 127.0.0.1 should match")
	}
	if originsEquivalent("http://localhost:8080", "http://localhost:5173") {
		t.Fatal("different ports must not match")
	}
}

func TestRequestOriginAllowedSameHostSPA(t *testing.T) {
	// Configured for Vite, but user opened the Go-served SPA on :8080.
	if !requestOriginAllowed("http://localhost:8080", "http://localhost:5173", "localhost:8080", false) {
		t.Fatal("same-host SPA origin should be allowed")
	}
	if !requestOriginAllowed("http://127.0.0.1:8080", "http://localhost:5173", "127.0.0.1:8080", false) {
		t.Fatal("127.0.0.1 same-host should be allowed")
	}
	if requestOriginAllowed("https://evil.example", "http://localhost:5173", "localhost:8080", false) {
		t.Fatal("foreign origin must be blocked")
	}
	if !requestOriginAllowed("http://localhost:5173", "http://localhost:5173", "127.0.0.1:8080", false) {
		t.Fatal("configured ORIGIN should be allowed")
	}
	if !requestOriginAllowed("", "http://localhost:5173", "localhost:8080", false) {
		t.Fatal("empty Origin (non-browser) should be allowed")
	}
}
