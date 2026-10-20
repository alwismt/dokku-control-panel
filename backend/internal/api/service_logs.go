package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
)

func (s *Server) serviceLogsSSE(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	lines := 100
	if raw := r.URL.Query().Get("lines"); raw != "" {
		var err error
		lines, err = strconv.Atoi(raw)
		if err != nil {
			httpx.WriteError(w, r, &dokku.Error{Code: "VALIDATION", Message: "lines must be an integer from 1 to 1000"})
			return
		}
	}
	plugin, name := r.PathValue("type"), r.PathValue("name")
	if err := service.ValidateServiceLogs(plugin, name, lines); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	serveServiceLogStream(w, r, plugin, name, func(h executor.StreamHandlers) (executor.StreamHandle, error) {
		return s.Stores.OpenLogs(r.Context(), plugin, name, lines, s.actor(sess), h)
	})
}

// serveServiceLogStream owns the stream handle for the lifetime of the HTTP request.
func serveServiceLogStream(w http.ResponseWriter, r *http.Request, plugin, name string, open func(executor.StreamHandlers) (executor.StreamHandle, error)) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	fmt.Fprint(w, "retry: 10000\n\n")
	flusher.Flush()
	stream := httpx.NewSSEWriter(w, flusher)
	stream.Event("ready", map[string]any{"plugin": plugin, "name": name})
	done := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	pending := map[string]string{}
	ended := false
	emit := func(channel, text string) {
		stream.Event("log", map[string]string{"stream": channel, "text": strings.TrimSuffix(text, "\r")})
	}
	handle, err := open(executor.StreamHandlers{
		OnData: func(c executor.StreamChunk) {
			mu.Lock()
			defer mu.Unlock()
			if ended {
				return
			}
			text := pending[c.Stream] + c.Data
			for {
				i := strings.IndexByte(text, '\n')
				if i < 0 {
					break
				}
				emit(c.Stream, text[:i])
				text = text[i+1:]
			}
			// Bound unterminated output while preserving normal lines across chunks.
			if len(text) > 1024*1024 {
				emit(c.Stream, text)
				text = ""
			}
			pending[c.Stream] = text
		},
		OnEnd: func(end executor.StreamEnd) {
			once.Do(func() {
				mu.Lock()
				defer mu.Unlock()
				ended = true
				for _, channel := range []string{"stdout", "stderr"} {
					if text := pending[channel]; text != "" {
						emit(channel, text)
					}
				}
				if end.Error != "" || end.Reason == "error" || (end.ExitCode != nil && *end.ExitCode != 0) {
					message := "Service log command failed"
					if end.Error != "" {
						message = security.SafeErrorMessage(fmt.Errorf("%s", end.Error), message)
					}
					stream.Event("error", map[string]string{"message": message})
				}
				stream.Event("end", map[string]any{"reason": end.Reason, "exitCode": end.ExitCode})
				close(done)
			})
		},
	})
	if err != nil {
		if handle != nil {
			handle.Close()
		}
		stream.Event("error", map[string]string{"message": security.SafeErrorMessage(err, "Could not open service logs")})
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
