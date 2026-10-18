package api

import (
	"unicode/utf8"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
)

func (s *Server) actor(sess *model.Session) *model.Actor {
	return &model.Actor{ID: sess.User.ID, Email: sess.User.Email}
}

func publicUser(u model.User) map[string]any {
	return map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "role": u.Role}
}

func truncateRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}
