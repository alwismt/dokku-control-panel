package middleware

import (
	"log"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
)

func Security(cfg config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secure := cfg.SecureCookies()
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if secure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
			w.Header().Set("Cache-Control", "private, no-store")
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
				origin := r.Header.Get("Origin")
				if !requestOriginAllowed(origin, cfg.Origin, r.Host, secure) {
					log.Printf("http error method=%s path=%s status=%d ip=%s reason=cross_origin_request_blocked",
						r.Method, r.URL.Path, http.StatusForbidden, auth.ClientIP(r))
					httpx.WriteJSON(w, http.StatusForbidden, map[string]any{"error": "cross_origin_request_blocked"})
					return
				}
			}
		}

		rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic method=%s path=%s ip=%s err=%v\n%s",
					r.Method, r.URL.Path, auth.ClientIP(r), rec, debug.Stack())
				if !rw.wroteHeader {
					if strings.HasPrefix(r.URL.Path, "/api/") {
						httpx.WriteJSON(rw, http.StatusInternalServerError, map[string]any{
							"success": false, "message": "Internal server error", "error": "internal_error",
						})
					} else {
						http.Error(rw, "Internal server error", http.StatusInternalServerError)
					}
				}
			}
			status := rw.status
			apiPath := strings.HasPrefix(r.URL.Path, "/api/")
			if status >= 500 || (apiPath && status >= 400 && r.URL.Path != "/api/client-errors") {
				log.Printf("http error method=%s path=%s status=%d ip=%s",
					r.Method, r.URL.Path, status, auth.ClientIP(r))
			}
		}()
		next.ServeHTTP(rw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
