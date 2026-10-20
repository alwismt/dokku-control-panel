package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
)

type serviceLogTestHandle func()

func (h serviceLogTestHandle) Close() { h() }

func TestServiceLogSSEFramingAndCompletion(t *testing.T) {
	for _, reason := range []string{"exit", "timeout"} {
		t.Run(reason, func(t *testing.T) {
			w := httptest.NewRecorder()
			closed := false
			serveServiceLogStream(w, httptest.NewRequest("GET", "/logs", nil), "redis", "cache", func(h executor.StreamHandlers) (executor.StreamHandle, error) {
				h.OnData(executor.StreamChunk{Stream: "stdout", Data: "back"})
				h.OnData(executor.StreamChunk{Stream: "stderr", Data: "diagnostic"})
				h.OnData(executor.StreamChunk{Stream: "stdout", Data: "log\nnext\r\n\n\xe2"})
				h.OnData(executor.StreamChunk{Stream: "stdout", Data: "\x82\xac final"})
				code := 0
				h.OnEnd(executor.StreamEnd{Reason: reason, ExitCode: &code})
				h.OnEnd(executor.StreamEnd{Reason: reason}) // A duplicate completion cannot close done twice.
				return serviceLogTestHandle(func() { closed = true }), nil
			})
			body := w.Body.String()
			if !closed || w.Header().Get("X-Accel-Buffering") != "no" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") {
				t.Fatalf("headers or cleanup: %v %v", closed, w.Header())
			}
			for _, want := range []string{"event: ready", "\"text\":\"backlog\"", "\"text\":\"next\"", "\"text\":\"\"", "€ final", "diagnostic", "\"reason\":\"" + reason + "\""} {
				if !strings.Contains(body, want) {
					t.Fatalf("missing %q in %s", want, body)
				}
			}
			if strings.Count(body, "event: end") != 1 {
				t.Fatal(body)
			}
		})
	}
}

func TestServiceLogSSEFailures(t *testing.T) {
	for _, startup := range []bool{true, false} {
		t.Run(map[bool]string{true: "startup", false: "command"}[startup], func(t *testing.T) {
			w := httptest.NewRecorder()
			serveServiceLogStream(w, httptest.NewRequest("GET", "/logs", nil), "redis", "cache", func(h executor.StreamHandlers) (executor.StreamHandle, error) {
				if startup {
					return nil, errors.New("redis://admin:password@host unavailable")
				}
				code := 1
				h.OnData(executor.StreamChunk{Stream: "stderr", Data: "failed\n"})
				h.OnEnd(executor.StreamEnd{Reason: "exit", ExitCode: &code})
				return serviceLogTestHandle(func() {}), nil
			})
			if !strings.Contains(w.Body.String(), "event: error") || strings.Contains(w.Body.String(), "password") {
				t.Fatal(w.Body.String())
			}
		})
	}
}

func TestServiceLogSSECancellationClosesHandle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := httptest.NewRequest("GET", "/logs", nil).WithContext(ctx)
	closed := false
	serveServiceLogStream(httptest.NewRecorder(), r, "redis", "cache", func(h executor.StreamHandlers) (executor.StreamHandle, error) {
		cancel()
		return serviceLogTestHandle(func() { closed = true; h.OnEnd(executor.StreamEnd{Reason: "closed"}) }), nil
	})
	if !closed {
		t.Fatal("leaked stream handle")
	}
}

func TestServiceLogSSERejectsInvalidInputBeforeOpening(t *testing.T) {
	for _, query := range []string{"lines=bad", "lines=0", "lines=-1", "lines=1001", "lines=1.5"} {
		r := httptest.NewRequest("GET", "/logs?"+query, nil)
		r.SetPathValue("type", "redis")
		r.SetPathValue("name", "cache")
		w := httptest.NewRecorder()
		(&Server{}).serviceLogsSSE(w, r, nil)
		if w.Code != 400 || strings.Contains(w.Header().Get("Content-Type"), "event-stream") {
			t.Fatalf("%s: %d %s", query, w.Code, w.Body.String())
		}
	}
}
