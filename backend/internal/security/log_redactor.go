package security

import (
	"strings"
	"sync"
)

// LogRedactor keeps stdout/stderr lines separate so secrets split across transport chunks
// are redacted before any fragment reaches the database or browser.
type LogRedactor struct {
	mu       sync.Mutex
	pending  map[string]string
	dropping map[string]bool
	emit     func(string)
}

func NewLogRedactor(emit func(string)) *LogRedactor {
	return &LogRedactor{pending: map[string]string{}, dropping: map[string]bool{}, emit: emit}
}

func (r *LogRedactor) Write(stream, text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for len(text) > 0 {
		part, rest, newline := strings.Cut(text, "\n")
		if !r.dropping[stream] {
			if len(r.pending[stream])+len(part) > 20000 {
				r.pending[stream] = ""
				r.dropping[stream] = true
				r.emit("[oversized log line omitted]\n")
			} else {
				r.pending[stream] += part
			}
		}
		if !newline {
			return
		}
		if !r.dropping[stream] {
			r.emit(RedactSecretsInText(StripANSI(r.pending[stream])) + "\n")
		}
		delete(r.pending, stream)
		delete(r.dropping, stream)
		text = rest
	}
}

func (r *LogRedactor) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for stream, line := range r.pending {
		if line != "" {
			r.emit(RedactSecretsInText(StripANSI(line)))
		}
		delete(r.pending, stream)
	}
	clear(r.dropping)
}
