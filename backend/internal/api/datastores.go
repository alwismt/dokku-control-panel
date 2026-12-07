package api

import (
	"net/http"
	"strconv"

	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

func (s *Server) listServices(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	list, err := s.Stores.List(r.Context(), s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	jobs, err := s.Jobs.ListActive(r.Context(), serverctx.ServerID(r.Context()))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"services": list, "jobs": jobs})
}

func (s *Server) listServicesProgress(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	stream := httpx.NewSSEWriter(w, flusher)
	stream.Event("stage", map[string]string{"id": "services", "message": "Fetching services…"})
	list, err := s.Stores.ListWithProgress(r.Context(), s.actor(sess), func(services []model.ServiceInfo) {
		stream.Event("partial", map[string]any{"services": services, "jobs": []any{}})
	})
	if err != nil {
		if r.Context().Err() == nil {
			stream.Event("error", safeProgressError(err, "Could not load services"))
		}
		return
	}
	jobs, err := s.Jobs.ListActive(r.Context(), serverctx.ServerID(r.Context()))
	if err != nil {
		if r.Context().Err() == nil {
			stream.Event("error", safeProgressError(err, "Could not load services"))
		}
		return
	}
	if r.Context().Err() == nil {
		stream.Event("result", map[string]any{"services": list, "jobs": jobs})
	}
}

func (s *Server) provisionService(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct{ Plugin, Name string }
	if !httpx.Decode(w, r, &body) {
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "service.provision", body.Plugin, body.Name, "/services/"+body.Plugin+"/"+body.Name, s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Provisioning service…", "jobId": jobID})
}

func (s *Server) getService(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	info, err := s.Stores.Get(r.Context(), r.PathValue("type"), r.PathValue("name"), s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"plugin": info.Plugin, "name": info.Name, "isHost": false, "service": info, "host": nil, "loadError": nil, "pluginMissing": false,
	})
}

func (s *Server) destroyService(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	plugin, name := r.PathValue("type"), r.PathValue("name")
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if body.Confirm != name {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Type the service name to confirm"})
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "service.destroy", plugin, name, "/services", s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Destroying service…", "jobId": jobID})
}

func (s *Server) serviceLink(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		App string `json:"app"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if err := s.Stores.Link(r.Context(), r.PathValue("type"), r.PathValue("name"), body.App, s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Service linked"})
}

func (s *Server) serviceUnlink(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		App string `json:"app"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if err := s.Stores.Unlink(r.Context(), r.PathValue("type"), r.PathValue("name"), body.App, s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Service unlinked"})
}

func (s *Server) serviceAction(action string) adminHandler {
	return func(w http.ResponseWriter, r *http.Request, sess *model.Session) {
		plugin, name := r.PathValue("type"), r.PathValue("name")
		actor := s.actor(sess)
		var err error
		switch action {
		case "start":
			err = s.Stores.Start(r.Context(), plugin, name, actor)
		case "stop":
			err = s.Stores.Stop(r.Context(), plugin, name, actor)
		case "restart":
			err = s.Stores.Restart(r.Context(), plugin, name, actor)
		}
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Service " + action + " requested"})
	}
}

func (s *Server) serviceLogs(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	logs, err := s.Stores.Logs(r.Context(), r.PathValue("type"), r.PathValue("name"), lines, s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) serviceActivity(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	entries, err := s.Activity.List(r.Context(), repo.ListActivityOptions{
		ResourceType: "service", ResourceName: r.PathValue("name"), Limit: 50,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"activity": entries})
}
