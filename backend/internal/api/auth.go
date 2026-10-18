package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
)

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	has, err := s.Auth.HasUsers(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"required": !has})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email, Password string }
	if !httpx.Decode(w, r, &body) {
		return
	}
	sess, err := s.Auth.Login(r.Context(), w, r, body.Email, body.Password)
	if err != nil {
		if strings.Contains(err.Error(), "rate limited") {
			httpx.WriteJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "too_many_attempts", "message": "Too many attempts"})
			return
		}
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "Invalid email or password."})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "user": publicUser(sess.User)})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.Auth.Logout(r.Context(), w, r)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) logoutRedirect(w http.ResponseWriter, r *http.Request) {
	s.Auth.Logout(r.Context(), w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	sess, err := s.Auth.GetSession(r.Context(), r)
	if err != nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": nil})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": publicUser(sess.User), "expiresAt": sess.ExpiresAt.UTC().Format(time.RFC3339)})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var body struct{ Token, Email, Password, Name string }
	if !httpx.Decode(w, r, &body) {
		return
	}
	id, err := s.Auth.CreateFirstAdmin(r.Context(), body.Token, body.Email, body.Password, body.Name, auth.ClientIP(r))
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "userId": id})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct{ CurrentPassword, NewPassword string }
	if !httpx.Decode(w, r, &body) {
		return
	}
	if len(body.NewPassword) < 12 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Password must be at least 12 characters"})
		return
	}
	if err := s.Auth.ChangePassword(r.Context(), sess.User.ID, body.CurrentPassword, body.NewPassword); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Current password is incorrect"})
		return
	}
	service.LogActivity(r.Context(), s.Activity, service.ActivityInput{Action: "auth.password.change", ResourceType: "user", ResourceName: sess.User.Email, Actor: s.actor(sess), Result: "success"})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Password changed"})
}
