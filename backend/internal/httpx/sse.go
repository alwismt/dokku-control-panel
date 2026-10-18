package httpx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// SSEWriter serializes command output and heartbeat writes to the HTTP stream.
// Headers, retry timing and event payloads remain the handler's responsibility.
type SSEWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
	mu      sync.Mutex
}

func NewSSEWriter(w http.ResponseWriter, flusher http.Flusher) *SSEWriter {
	return &SSEWriter{w: w, flusher: flusher}
}
func (s *SSEWriter) Event(event string, data any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := json.Marshal(data)
	fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, b)
	s.flusher.Flush()
}
func (s *SSEWriter) Ping() {
	s.mu.Lock()
	defer s.mu.Unlock()
	fmt.Fprint(s.w, ": ping\n\n")
	s.flusher.Flush()
}
