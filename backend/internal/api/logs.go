package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

func (s *Server) appLogsSSE(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	name := r.PathValue("name")
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 100
	}
	process := r.URL.Query().Get("process")
	args := map[string]any{"app": name, "lines": lines}
	if process != "" {
		args["process"] = process
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	fmt.Fprintf(w, "retry: 10000\n\n")
	flusher.Flush()
	stream := httpx.NewSSEWriter(w, flusher)
	send := stream.Event
	send("ready", map[string]any{"app": name})
	done := make(chan struct{})
	handle, err := s.Executor.OpenStream("logs.follow", args, executor.StreamHandlers{
		OnData: func(c executor.StreamChunk) {
			text := strings.TrimRight(c.Data, "\n")
			for _, line := range strings.Split(text, "\n") {
				send("log", map[string]any{"stream": c.Stream, "text": line})
			}
		},
		OnEnd: func(end executor.StreamEnd) {
			send("end", map[string]any{"reason": end.Reason})
			close(done)
		},
	}, executor.RequestMeta{Actor: sess.User.Email, RequestID: security.NewID(), ServerID: serverctx.ServerID(r.Context())})
	if err != nil {
		send("error", map[string]any{"message": err.Error()})
		return
	}
	defer handle.Close()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case <-ticker.C:
			stream.Ping()
		}
	}
}

func (s *Server) containerLogsSSE(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	serverID := serverctx.ServerID(r.Context())
	if err := s.Executor.RequireShell(r.Context(), serverID); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	id := r.PathValue("id")
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 100
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	fmt.Fprintf(w, "retry: 10000\n\n")
	flusher.Flush()
	stream := httpx.NewSSEWriter(w, flusher)
	send := stream.Event
	send("ready", map[string]any{"container": id, "source": "docker", "app": r.URL.Query().Get("app")})
	done := make(chan struct{})
	handle, err := s.Executor.OpenStream("docker.logs.follow", map[string]any{"container": id, "lines": lines}, executor.StreamHandlers{
		OnData: func(c executor.StreamChunk) {
			for _, line := range strings.Split(strings.TrimRight(c.Data, "\n"), "\n") {
				send("log", map[string]any{"stream": c.Stream, "text": line})
			}
		},
		OnEnd: func(end executor.StreamEnd) { send("end", map[string]any{"reason": end.Reason}); close(done) },
	}, executor.RequestMeta{Actor: sess.User.Email, ServerID: serverID})
	if err != nil {
		send("error", map[string]any{"message": err.Error()})
		return
	}
	defer handle.Close()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case <-ticker.C:
			stream.Ping()
		}
	}
}
