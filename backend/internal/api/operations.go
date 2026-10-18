package api

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

func (s *Server) getJob(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	job, err := s.Jobs.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			httpx.WriteJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	if job.ServerID != serverctx.ServerID(r.Context()) {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}
