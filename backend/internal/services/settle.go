package services

import (
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

type Settled[T any] struct {
	OK           bool   `json:"ok"`
	// Data must not use omitempty: empty slices would be omitted and the SPA
	// crashes on res.data.length / .filter when ok is true.
	Data         T      `json:"data"`
	Error        string `json:"error,omitempty"`
	Code         string `json:"code,omitempty"`
	Disconnected bool   `json:"disconnected,omitempty"`
}

func Settle[T any](fn func() (T, error)) Settled[T] {
	data, err := fn()
	if err != nil {
		code := "ERROR"
		msg := security.SafeErrorMessage(err, "Could not load data")
		disconnected := false
		if de, ok := err.(*dokku.Error); ok {
			code = de.Code
			msg = de.Message
			disconnected = dokku.IsDisconnected(err)
		}
		var zero T
		return Settled[T]{OK: false, Data: zero, Error: msg, Code: code, Disconnected: disconnected}
	}
	return Settled[T]{OK: true, Data: data}
}
