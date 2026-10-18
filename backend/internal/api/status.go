package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().UTC().Format(time.RFC3339)})
}

func (s *Server) clientError(w http.ResponseWriter, r *http.Request) {
	ip := auth.ClientIP(r)
	if st := s.clientErrors.Check(ip); !st.Allowed {
		httpx.WriteJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "too_many_attempts"})
		return
	}
	s.clientErrors.RecordFailure(ip)

	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var body struct {
		Message string `json:"message"`
		Stack   string `json:"stack"`
		Path    string `json:"path"`
		Status  int    `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false})
		return
	}
	msg := truncateRunes(strings.TrimSpace(body.Message), 500)
	if msg == "" {
		msg = "(no message)"
	}
	path := truncateRunes(strings.TrimSpace(body.Path), 200)
	stack := truncateRunes(strings.TrimSpace(body.Stack), 2000)
	if stack != "" {
		log.Printf("client error path=%s status=%d ip=%s message=%s stack=%s", path, body.Status, ip, msg, stack)
	} else {
		log.Printf("client error path=%s status=%d ip=%s message=%s", path, body.Status, ip, msg)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
