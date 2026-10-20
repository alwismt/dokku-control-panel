package api

import (
	"net/http"

	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

func (s *Server) installLetsEncrypt(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	if err := s.Executor.RequireShell(r.Context(), serverctx.ServerID(r.Context())); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	id, err := s.Jobs.Start(r.Context(), "plugin.install", "letsencrypt", "letsencrypt", "", s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "jobId": id})
}
