package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
)

func (s *Server) activity(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	// SPA sends limit = pageSize+1 so it can detect a next page.
	limit := 31
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	pageSize := limit - 1
	if pageSize < 1 {
		pageSize = limit
	}
	entries, err := s.Activity.List(r.Context(), repo.ListActivityOptions{
		Limit: limit, Offset: (page - 1) * pageSize, ResourceType: r.URL.Query().Get("type"),
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if entries == nil {
		entries = []model.ActivityEntry{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"activity": entries, "page": page, "limit": limit})
}
