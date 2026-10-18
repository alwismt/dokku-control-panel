package api

import (
	"net/http"

	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
)

func (s *Server) users(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	users, err := s.Users.ListUsers(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"users": users, "currentUserId": sess.User.ID})
}
