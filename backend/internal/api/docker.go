package api

import (
	"net/http"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

func (s *Server) docker(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	meta := dokku.RequestMeta{Actor: sess.User.Email, ServerID: serverctx.ServerID(r.Context())}
	discovery := s.Docker.Discover(r.Context(), meta)
	containers, warnings, dockerAvailable, dockerErr := discovery.Containers, discovery.Warnings, discovery.Available, discovery.Error
	snapshot := map[string]any{
		"serverId":        serverctx.ServerID(r.Context()),
		"discoveredAt":    time.Now().UTC().Format(time.RFC3339),
		"dockerAvailable": dockerAvailable,
		"dockerVersion":   nil,
		"dockerError":     dockerErr,
		"ssAvailable":     false,
		"ssError":         nil,
		"containers":      containers,
		"listening":       []any{},
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"snapshot":        snapshot,
		"composeProjects": []any{},
		"ungrouped":       containers,
		"warnings":        warnings,
		// Legacy key kept for older clients / loaders.
		"infrastructure":  map[string]any{"containers": containers, "networks": []any{}, "volumes": []any{}},
		"dockerAvailable": dockerAvailable,
	})
}

func (s *Server) dockerRefresh(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Infrastructure refreshed"})
}
